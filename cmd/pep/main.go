package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	"open5gs-zero-trust/internal/pep"
	"open5gs-zero-trust/internal/policy"
)

type config struct {
	listen, serverCert, serverKey, clientCA string
	pdpURL, pdpToken, backendURL, backendCA string
	backendCert, backendKey                 string
	backendProtocol                         string
	targetType, targetInstance, service     string
}

func required(name string) string {
	v := os.Getenv(name)
	if v == "" {
		log.Fatalf("%s is required", name)
	}
	return v
}

func parseConfig() config {
	listen := os.Getenv("PEP_LISTEN")
	if listen == "" {
		listen = "127.0.0.30:7777"
	}
	return config{
		listen: listen, serverCert: required("PEP_SERVER_CERT"), serverKey: required("PEP_SERVER_KEY"),
		clientCA: required("PEP_CLIENT_CA"), pdpURL: required("PEP_PDP_URL"),
		pdpToken: required("PEP_PDP_TOKEN"), backendURL: required("PEP_BACKEND_URL"),
		backendCA: os.Getenv("PEP_BACKEND_CA"), backendCert: os.Getenv("PEP_BACKEND_CERT"),
		backendKey: os.Getenv("PEP_BACKEND_KEY"), backendProtocol: os.Getenv("PEP_BACKEND_PROTOCOL"),
		targetType:     required("PEP_TARGET_NF_TYPE"),
		targetInstance: os.Getenv("PEP_TARGET_NF_INSTANCE"), service: required("PEP_SERVICE"),
	}
}

func loadCA(file string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no certificates in %s", file)
	}
	return pool, nil
}

func authorize(ctx context.Context, client *http.Client, endpoint, token string, req policy.Request) (policy.Decision, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return policy.Decision{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return policy.Decision{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(httpReq)
	if err != nil {
		return policy.Decision{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return policy.Decision{}, fmt.Errorf("PDP status %d", res.StatusCode)
	}
	var out policy.Decision
	decoder := json.NewDecoder(io.LimitReader(res.Body, 64*1024))
	if err := decoder.Decode(&out); err != nil {
		return policy.Decision{}, err
	}
	if out.Reason == "" {
		return policy.Decision{}, errors.New("PDP omitted reason")
	}
	return out, nil
}

// Open5GS v2.4.9 parses SM context failures as JSON with a nested ProblemDetails.
// The text variant exists only to reproduce the original lab comparison.
func decisionFailure(w http.ResponseWriter, code int, detail string) {
	if os.Getenv("ZT_LAB_TEXT_ERRORS") == "1" {
		http.Error(w, detail, code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"status": code, "title": http.StatusText(code), "detail": detail}})
}

func buildHandler(c config) (http.Handler, error) {
	backend, err := url.Parse(c.backendURL)
	if err != nil || backend.Host == "" || (backend.Scheme != "http" && backend.Scheme != "https") || backend.Path != "" {
		return nil, errors.New("PEP_BACKEND_URL must be an http(s) origin without a path")
	}
	pdp, err := url.Parse(c.pdpURL)
	if err != nil || pdp.Host == "" || (pdp.Scheme != "http" && pdp.Scheme != "https") {
		return nil, errors.New("invalid PEP_PDP_URL")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.Protocols = new(http.Protocols)
	protocol := c.backendProtocol
	if protocol == "" {
		if backend.Scheme == "http" {
			protocol = "h2c"
		} else {
			protocol = "tls"
		}
	}
	switch protocol {
	case "h2c":
		if backend.Scheme != "http" {
			return nil, errors.New("h2c backend requires http URL")
		}
		transport.Protocols.SetUnencryptedHTTP2(true)
	case "h1":
		if backend.Scheme != "http" {
			return nil, errors.New("h1 backend requires http URL")
		}
		transport.Protocols.SetHTTP1(true)
	case "tls":
		if backend.Scheme != "https" {
			return nil, errors.New("tls backend requires https URL")
		}
		transport.Protocols.SetHTTP1(true)
		transport.Protocols.SetHTTP2(true)
	default:
		return nil, errors.New("PEP_BACKEND_PROTOCOL must be h2c, h1, or tls")
	}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if backend.Scheme == "https" {
		if c.backendCA == "" {
			return nil, errors.New("PEP_BACKEND_CA required for HTTPS backend")
		}
		pool, err := loadCA(c.backendCA)
		if err != nil {
			return nil, err
		}
		transport.TLSClientConfig.RootCAs = pool
		if c.backendCert != "" || c.backendKey != "" {
			if c.backendCert == "" || c.backendKey == "" {
				return nil, errors.New("backend cert/key pair incomplete")
			}
			cert, err := tls.LoadX509KeyPair(c.backendCert, c.backendKey)
			if err != nil {
				return nil, err
			}
			transport.TLSClientConfig.Certificates = []tls.Certificate{cert}
		}
	}
	pdpTransport := http.DefaultTransport.(*http.Transport).Clone()
	pdpTransport.Proxy = nil
	pdpClient := &http.Client{Transport: pdpTransport, Timeout: 2 * time.Second}
	proxy := httputil.NewSingleHostReverseProxy(backend)
	proxy.Transport = transport
	originalDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		originalDirector(r)
		r.Host = backend.Host
		if os.Getenv("PEP_SCP_SMF") == "1" {
			for name := range r.Header {
				if strings.HasPrefix(strings.ToLower(name), "3gpp-sbi-") {
					r.Header.Del(name)
				}
			}
			r.Header.Set("3gpp-Sbi-Target-apiRoot", "http://127.0.0.4:7777")
		}
		for name := range r.Header {
			if strings.HasPrefix(strings.ToLower(name), "x-zt-") {
				r.Header.Del(name)
			}
		}
		r.Header.Del("Forwarded")
		r.Header.Del("X-Forwarded-For")
		r.Header.Del("X-Forwarded-Host")
		r.Header.Del("X-Forwarded-Proto")
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("backend error: %v", err)
		http.Error(w, "backend unavailable", http.StatusBadGateway)
	}
	experiment := os.Getenv("ZT_LAB_STRATEGY")
	var lease pep.Lease
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) < 1 {
			http.Error(w, "verified client certificate required", http.StatusUnauthorized)
			return
		}
		sourceType, sourceInstance, err := pep.NFIdentity(r.TLS.PeerCertificates[0])
		if err != nil {
			http.Error(w, "invalid NF identity", http.StatusUnauthorized)
			return
		}
		if !pep.SafePath(r.URL.Path, r.URL.EscapedPath()) {
			http.Error(w, "ambiguous path", http.StatusBadRequest)
			return
		}
		request := policy.Request{SourceType: sourceType, SourceInstance: sourceInstance,
			TargetType: c.targetType, TargetInstance: c.targetInstance, Service: c.service,
			Method: r.Method, Path: r.URL.Path}
		started := time.Now()
		via := "primary"
		var result policy.Decision
		var hit bool
		if experiment == "lease" {
			result, hit = lease.Lookup(request, started)
		}
		if hit {
			via = "lease"
		} else {
			result, err = authorize(r.Context(), pdpClient, c.pdpURL, c.pdpToken, request)
			if err != nil && experiment == "standby" && r.Context().Err() == nil {
				via = "standby"
				result, err = authorize(r.Context(), pdpClient, "http://127.0.0.1:8089/v1/authorize", c.pdpToken, request)
			}
			if err == nil && experiment == "lease" {
				lease.Remember(request, result, started)
			}
		}
		log.Printf("metric via=%s us=%d ok=%t allow=%t reason=%s", via, time.Since(started).Microseconds(), err == nil, result.Allow, result.Reason)
		if err != nil {
			log.Printf("PDP unavailable: %v", err)
			decisionFailure(w, http.StatusServiceUnavailable, "authorization unavailable")
			return
		}
		log.Printf("decision source=%s/%s target=%s service=%s method=%s path=%s allow=%t policy=%s version=%d",
			sourceType, sourceInstance, c.targetType, c.service, r.Method, r.URL.Path,
			result.Allow, result.MatchedID(), result.PolicyVersion)
		if !result.Allow {
			decisionFailure(w, http.StatusForbidden, "access denied")
			return
		}
		proxy.ServeHTTP(w, r)
	}), nil
}

func main() {
	c := parseConfig()
	pool, err := loadCA(c.clientCA)
	if err != nil {
		log.Fatal(err)
	}
	handler, err := buildHandler(c)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr: c.listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes: 1 << 20,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12,
			ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool,
			NextProtos: []string{"h2", "http/1.1"}},
	}
	log.Printf("PEP listening at %s for %s", c.listen, c.targetType)
	log.Fatal(server.ListenAndServeTLS(c.serverCert, c.serverKey))
}

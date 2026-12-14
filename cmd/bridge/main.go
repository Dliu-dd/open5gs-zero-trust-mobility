// AMF-only h2c listener inside the isolated lab. Access is restricted by UID.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"
)

func main() {
	cert, err := tls.LoadX509KeyPair("pki/amf-001.crt", "pki/amf-001.key")
	if err != nil {
		log.Fatal(err)
	}
	pem, err := os.ReadFile("pki/ca.crt")
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		log.Fatal("invalid CA")
	}
	dst, _ := url.Parse("https://127.0.0.30:7777")
	out := new(http.Protocols)
	out.SetHTTP2(true)
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(dst) }, Transport: &http.Transport{Protocols: out, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, Certificates: []tls.Certificate{cert}}}}
	in := new(http.Protocols)
	in.SetUnencryptedHTTP2(true)
	server := http.Server{Addr: "127.0.0.31:7777", Protocols: in, Handler: proxy, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}

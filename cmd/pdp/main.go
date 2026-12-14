package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"open5gs-zero-trust/internal/pdp"
	"open5gs-zero-trust/internal/pdp/sqlite"
)

func run() error {
	path := os.Getenv("ZT_DB")
	if path == "" {
		path = "pdp.sqlite3"
	}
	s, err := sqlite.Open(path)
	if err != nil {
		return err
	}
	defer s.Close()
	if len(os.Args) > 1 {
		if len(os.Args) != 3 || os.Args[1] != "seed" {
			return errors.New("usage: pdp [seed FILE]")
		}
		data, err := os.ReadFile(os.Args[2])
		if err != nil {
			return err
		}
		return s.Seed(data)
	}
	admin, pep := os.Getenv("ZT_ADMIN_TOKEN"), os.Getenv("ZT_PEP_TOKEN")
	if len(admin) < 32 || len(pep) < 32 || admin == pep {
		return errors.New("set distinct ZT_ADMIN_TOKEN and ZT_PEP_TOKEN of at least 32 bytes")
	}
	addr := "127.0.0.1:8088"
	if os.Getenv("ZT_LAB_STANDBY") == "1" {
		addr = "127.0.0.1:8089"
	}
	handler := pdp.Handler(s, admin, pep)
	if os.Getenv("ZT_LAB_DELAY") == "1" {
		next := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/authorize" {
				time.Sleep(50 * time.Millisecond)
			}
			next.ServeHTTP(w, r)
		})
	}
	server := http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServe()
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

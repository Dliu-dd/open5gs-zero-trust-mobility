// Minimal HTTP backend for the smoke test.
package main

import (
	"log"
	"net/http"
)

func main() {
	http.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	http.HandleFunc("POST /nsmf-pdusession/v1/sm-contexts", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("mock SM context accepted"))
	})
	log.Fatal(http.ListenAndServe("127.0.0.1:7778", nil))
}

// The api component of Loja: a service that waits for requests.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

// handler answers every request of the service. /healthz is what the
// automation and the cloud ask to know that the service is up: it does
// not depend on the database.
func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "api of Loja")
		fmt.Fprintln(w, database(r.Context()))
	})
	return mux
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("listening on %s", port)
	log.Fatal(http.ListenAndServe(":"+port, handler()))
}

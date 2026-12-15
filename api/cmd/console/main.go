// Command console runs the one service of the console: the API and the
// built screen, on one address.
package main

import (
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/aleogr/aleogr/api/internal/server"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dir := os.Getenv("WEB_DIR")
	if dir == "" {
		dir = "../web/dist"
	}

	var web fs.FS
	if _, err := os.Stat(dir + "/index.html"); err == nil {
		web = os.DirFS(dir)
	} else if errors.Is(err, fs.ErrNotExist) {
		log.Printf("no built screen in %s: only the API answers", dir)
	} else {
		log.Fatalf("reading %s: %v", dir, err)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.New(web),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}

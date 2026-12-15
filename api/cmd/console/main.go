// Command console runs the one service of the console: the API and the
// built screen, on one address.
package main

import (
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/auth"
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

	// The sign-in comes from the service configuration. The secret and the
	// identifiers never live in the repository.
	signIn := auth.New(auth.Config{
		Issuer:       os.Getenv("OIDC_ISSUER"),
		ClientID:     os.Getenv("OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		RedirectURL:  strings.TrimRight(os.Getenv("PUBLIC_URL"), "/") + auth.CallbackPath,

		AllowedSubject: os.Getenv("OIDC_ALLOWED_SUBJECT"),
		SessionKey:     []byte(os.Getenv("SESSION_KEY")),
	})
	if os.Getenv("PUBLIC_URL") == "" || !signIn.Configured() {
		log.Printf("sign-in is not configured (OIDC_ISSUER, OIDC_CLIENT_ID, OIDC_CLIENT_SECRET, PUBLIC_URL): nobody can sign in")
		signIn = auth.New(auth.Config{})
	}

	if os.Getenv("OIDC_ALLOWED_SUBJECT") == "" {
		log.Printf("no allowed identity (OIDC_ALLOWED_SUBJECT): every sign-in is refused")
	}

	if os.Getenv("SESSION_KEY") == "" {
		log.Printf("no session key (SESSION_KEY): sessions end when the service restarts")
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.New(web, signIn),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}

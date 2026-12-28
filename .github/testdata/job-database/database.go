package main

// How this program enters the database of its environment.
//
// The console tells it where the database is, in three variables:
// DATABASE_HOST, DATABASE_NAME and DATABASE_USER. No password exists. The
// program signs in as the identity it runs as, with a pass the cloud gives
// it, which lasts one hour: ask for a new one for each connection.

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

// passURL is where a program in the cloud asks for the pass of the
// identity it runs as.
const passURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"

// pass asks the cloud for the pass.
func pass(ctx context.Context, from string) (string, error) {
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return "", err
	}
	ask.Header.Set("Metadata-Flavor", "Google")
	answer, err := http.DefaultClient.Do(ask)
	if err != nil {
		return "", err
	}
	defer answer.Body.Close()
	var said struct {
		Pass string `json:"access_token"`
	}
	if answer.StatusCode != http.StatusOK || json.NewDecoder(answer.Body).Decode(&said) != nil || said.Pass == "" {
		return "", errors.New("the cloud gave no pass: " + answer.Status)
	}
	return said.Pass, nil
}

// connect opens a connection to the database, signed in as this program.
// Close it when done.
func connect(ctx context.Context, host, name, user, passFrom string) (*pgx.Conn, error) {
	token, err := pass(ctx, passFrom)
	if err != nil {
		return nil, err
	}
	// "require": the connection is always encrypted, and never falls back
	// to an open one.
	config, err := pgx.ParseConfig("sslmode=require")
	if err != nil {
		return nil, err
	}
	config.Host, config.Port = host, 5432
	config.Database, config.User, config.Password = name, user, token
	// The certificate of the instance is signed by the instance itself and
	// names no address, so it is not checked here. The address is private:
	// only the network of the platform reaches it.
	config.TLSConfig = &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}
	return pgx.ConnectConfig(ctx, config)
}

// database says, in one sentence, whether the database answers. The
// reason of a failure goes to the log, not to who asked.
func database(ctx context.Context) string {
	host, name, user := os.Getenv("DATABASE_HOST"), os.Getenv("DATABASE_NAME"), os.Getenv("DATABASE_USER")
	if host == "" || name == "" || user == "" {
		return "database: this program was not told where it is"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := connect(ctx, host, name, user, passURL)
	if err != nil {
		log.Printf("database: %v", err)
		return "database " + name + ": did not answer"
	}
	defer conn.Close(ctx)
	var as string
	if err := conn.QueryRow(ctx, "select current_user").Scan(&as); err != nil {
		log.Printf("database: %v", err)
		return "database " + name + ": let this program in and did not answer its question"
	}
	return "database " + name + ": answered, signed in as " + as
}

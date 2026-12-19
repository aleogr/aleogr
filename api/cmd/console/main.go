// Command console runs the one service of the console: the API and the
// built screen, on one address.
package main

import (
	"crypto/rand"
	"errors"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/auth"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare"
	"github.com/aleogr/aleogr/api/internal/own"
	"github.com/aleogr/aleogr/api/internal/repository/github"
	"github.com/aleogr/aleogr/api/internal/seal"
	"github.com/aleogr/aleogr/api/internal/server"
	"github.com/aleogr/aleogr/api/internal/task/cloudtasks"
	"github.com/aleogr/aleogr/api/internal/task/firestore"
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

	public := strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")

	// One key signs the sessions and, derived, seals what the browser keeps
	// of the connections. Without it, a key made at start: every restart
	// of the service ends the sessions and the connections.
	key := []byte(os.Getenv("SESSION_KEY"))
	if len(key) == 0 {
		log.Printf("no session key (SESSION_KEY): sessions end when the service restarts")
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			log.Fatal(err)
		}
	}

	// The sign-in comes from the service configuration. The secret and the
	// identifiers never live in the repository.
	signIn := auth.New(auth.Config{
		Issuer:       os.Getenv("OIDC_ISSUER"),
		ClientID:     os.Getenv("OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		RedirectURL:  public + auth.CallbackPath,

		AllowedSubject: os.Getenv("OIDC_ALLOWED_SUBJECT"),
		SessionKey:     key,
	})
	if public == "" || !signIn.Configured() {
		log.Printf("sign-in is not configured (OIDC_ISSUER, OIDC_CLIENT_ID, OIDC_CLIENT_SECRET, PUBLIC_URL): nobody can sign in")
		signIn = auth.New(auth.Config{})
	}

	if os.Getenv("OIDC_ALLOWED_SUBJECT") == "" {
		log.Printf("no allowed identity (OIDC_ALLOWED_SUBJECT): every sign-in is refused")
	}

	// The connection with GitHub: a GitHub App that only reads.
	vendors := server.Vendors{Sealer: seal.New(key), Secure: strings.HasPrefix(public, "https://")}
	if id, secret := os.Getenv("GITHUB_APP_CLIENT_ID"), os.Getenv("GITHUB_APP_CLIENT_SECRET"); public != "" && id != "" && secret != "" {
		vendors.GitHub = github.New(github.Config{ClientID: id, ClientSecret: secret, RedirectURL: public + server.GitHubCallbackPath})
	} else {
		log.Printf("the connection with GitHub is not configured (GITHUB_APP_CLIENT_ID, GITHUB_APP_CLIENT_SECRET, PUBLIC_URL)")
	}
	// The second GitHub App, the one that can write (decision 59). Without
	// it the access to GitHub cannot be raised. It returns to the same
	// address as the first.
	if id, secret := os.Getenv("GITHUB_WRITE_APP_CLIENT_ID"), os.Getenv("GITHUB_WRITE_APP_CLIENT_SECRET"); public != "" && id != "" && secret != "" {
		vendors.GitHubWrite = github.New(github.Config{ClientID: id, ClientSecret: secret, RedirectURL: public + server.GitHubCallbackPath})
	} else {
		log.Printf("the access to GitHub cannot be raised to write (GITHUB_WRITE_APP_CLIENT_ID, GITHUB_WRITE_APP_CLIENT_SECRET)")
	}
	// The connection with Google Cloud: an OAuth client that asks only for
	// what each service accepts for reading. It may be the client of the
	// sign-in.
	if id, secret := os.Getenv("GCP_OAUTH_CLIENT_ID"), os.Getenv("GCP_OAUTH_CLIENT_SECRET"); public != "" && id != "" && secret != "" {
		// Where the billing export is, when the operator turned it on. The
		// table's name carries the billing account: it is a setting, never
		// a value in the repository.
		vendors.GCP = gcp.New(gcp.Config{ClientID: id, ClientSecret: secret, RedirectURL: public + server.GCPCallbackPath,
			BillingTable: os.Getenv("GCP_BILLING_EXPORT_TABLE")})
		if !vendors.GCP.CanReadCosts() {
			log.Printf("costs cannot be read (GCP_BILLING_EXPORT_TABLE is not set, or is not project.dataset.table)")
		}
	} else {
		log.Printf("the connection with Google Cloud is not configured (GCP_OAUTH_CLIENT_ID, GCP_OAUTH_CLIENT_SECRET, PUBLIC_URL)")
	}
	// The connection with Cloudflare: a token the operator made, read from
	// the secret store when the service starts, and the domain it reads.
	if token, zone := os.Getenv("CLOUDFLARE_API_TOKEN"), os.Getenv("CLOUDFLARE_ZONE_ID"); token != "" && zone != "" {
		vendors.Cloudflare = cloudflare.New(cloudflare.Config{Token: token, ZoneID: zone})
		if !vendors.Cloudflare.Configured() {
			log.Printf("the connection with Cloudflare is not configured: CLOUDFLARE_ZONE_ID is not a zone identifier")
		}
		// A second token, one that can write, when the operator put it in
		// the secret store.
		if write := os.Getenv("CLOUDFLARE_WRITE_TOKEN"); write != "" {
			vendors.CloudflareWrite = cloudflare.New(cloudflare.Config{Token: write, ZoneID: zone})
			// With it the console makes the doors of the environments.
			vendors.Door = doorcf.New(doorcf.Config{Token: write, ReadToken: token, ZoneID: zone})
		}
	} else {
		log.Printf("the connection with Cloudflare is not configured (CLOUDFLARE_API_TOKEN, CLOUDFLARE_ZONE_ID)")
	}

	// The notebook and the queue of the tasks (decision 60), in the
	// console's own box, reached as the service itself. Without them the
	// tasks live in the service's memory and stop when it sleeps.
	identity := &own.Identity{}
	// Only where the service runs in the cloud does it know its own box.
	if os.Getenv("K_SERVICE") != "" {
		vendors.OwnBox = identity.Project
	}
	if os.Getenv("NOTEBOOK") == "firestore" {
		vendors.Notebook = firestore.New(identity, "")
	} else {
		log.Printf("no notebook (NOTEBOOK=firestore): tasks are kept in memory and lost when the service restarts")
	}
	if name := os.Getenv("TASKS_QUEUE"); name != "" {
		target := os.Getenv("TASKS_WAKE_URL")
		if target == "" {
			target = public + server.WakePath
		}
		queue := cloudtasks.New(cloudtasks.Config{Identity: identity, Sealer: vendors.Sealer, Queue: name, Target: target})
		if queue.Configured() && strings.HasPrefix(target, "https://") {
			vendors.Queue = queue
		} else {
			log.Printf("the queue of the tasks is not configured: TASKS_QUEUE is not projects/…/locations/…/queues/…, or the address it calls is not https")
		}
	} else {
		log.Printf("no queue (TASKS_QUEUE): a task goes on only while the service is awake")
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.New(web, signIn, vendors),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}

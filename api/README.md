# api

The one service behind the console (Go). It answers the API under `/api/` and
serves the built screen from `web/dist` for every other path.

```
go test ./...
go run ./cmd/console
```

`PORT` sets the port (default `8080`). `WEB_DIR` sets where the built screen is
(default `../web/dist`); without it only the API answers.

## Sign-in

The sign-in uses OpenID Connect (authorization code flow with PKCE). Only the
`openid` scope is asked: the service learns the account's subject number, no
name and no e-mail address.

| Variable | What it is |
|---|---|
| `OIDC_ISSUER` | The doorkeeper's address, for example `https://accounts.example` |
| `OIDC_CLIENT_ID` | The identifier the doorkeeper gave to the console |
| `OIDC_CLIENT_SECRET` | The secret that goes with it |
| `PUBLIC_URL` | The console's own public address, for example `https://console.example` |
| `OIDC_ALLOWED_SUBJECT` | The one account that may enter: its subject number at the doorkeeper |

The doorkeeper must allow the return address `PUBLIC_URL` + `/api/auth/callback`.
These values live in the service configuration, never in the repository.
Without them the service runs and nobody can sign in.

A sign-in that does not work sends the browser to `/?signin=failed`; the
reason goes to the service log only.

Only the account whose subject number equals `OIDC_ALLOWED_SUBJECT` enters. It
is compared by that number, never by e-mail address. Any other account lands on
`/?signin=refused`, and the service log names the refused subject number: that
is how the operator finds the number of their own account the first time.
Without the variable every sign-in is refused.

## Session

After the allowed identity signs in, the service gives the browser a session
cookie signed with `SESSION_KEY` (a long random value from the service
configuration). Nothing is stored at the service. A session lasts 12 hours.
Without `SESSION_KEY` the service makes a key at start, and every restart ends
the sessions.

| Without a valid session | What happens |
|---|---|
| A page under `/console` | The browser is sent to `/?next=<page>`; after a session that ended, to `/?signin=ended&next=<page>`. Signing in leads back to that page. |
| A path under `/api/`, except `/api/health` and `/api/auth/` | `401` |

`GET /api/session` tells the screen whether it is signed in, through which
doorkeeper and since when. It never says who: no number, name or address.
`POST /api/auth/logout` ends the session. Changing `OIDC_ALLOWED_SUBJECT` ends
the sessions of the previous identity.

## Connections

A connection is an access a vendor lends to the console in the operator's
name (decision 6); Cloudflare is the exception, described below. The service keeps it in the browser, in a cookie sealed
with a key derived from `SESSION_KEY`: the browser cannot read or change it,
and nothing is stored at the service. It counts only inside the session it was
borrowed in; signing out erases it and takes it back at the vendor.

### GitHub

The access comes from a GitHub App with "Contents: read" and "Metadata: read",
whose return address is `PUBLIC_URL` + `/api/connections/github/callback`.
Only the repositories the app is installed on are seen. The access lasts eight
hours and is renewed while the session lasts.

| Variable | What it is |
|---|---|
| `GITHUB_APP_CLIENT_ID` | The client identifier of the GitHub App |
| `GITHUB_APP_CLIENT_SECRET` | The secret that goes with it |

Without them the service runs and the connection shows as not configured.

| Path | What it does |
|---|---|
| `GET /api/connections` | Each connection: status (`connected`, `expired`, `not connected`, `not configured`), account, since when, what it reaches, last error |
| `GET /api/connections/github/connect` | Sends the browser to GitHub; it comes back to `/console/connections?github=connected`, `cancelled` or `failed` |
| `POST /api/connections/github/disconnect` | Erases the access and takes it back at GitHub; the app stays installed |
| `GET /api/repositories` | Every repository seen; `managed` says whether it has a project file |
| `GET /api/repositories/{owner}/{name}/project` | The project file, the point in history it was read from, whether it is valid and, if not, each problem: where and what |
| `GET /api/projects` | Every project: each repository with a project file, and the file with what is wrong in it; then the repositories whose file could not be read, and how many repositories have no file |

Errors come in the common words of [families.md](../docs/families.md):
`not connected` and `expired` (`409`), `refused` (`403`), `not found` (`404`),
`too many calls` (`429`), `vendor unavailable` (`502`). The last error is
remembered only while the service is awake.

The service never asks GitHub to change anything, except taking back its own
access; the tests fail if it does.

### Google Cloud

The access comes from an OAuth client (it may be the sign-in's), whose return
address is `PUBLIC_URL` + `/api/connections/gcp/callback`. It asks for the
smallest scope each service accepts ([facts.md](../docs/facts.md)), never the
full access to the cloud. The access lasts one hour and is renewed while the
session lasts. The connection has no account name.

| Variable | What it is |
|---|---|
| `GCP_OAUTH_CLIENT_ID` | The client identifier |
| `GCP_OAUTH_CLIENT_SECRET` | The secret that goes with it |
| `GCP_BILLING_EXPORT_TABLE` | Optional: where the billing export is, as `project.dataset.table`. Without it costs are not read |

| Path | What it does |
|---|---|
| `GET /api/connections/gcp/connect` | Sends the browser to Google; it comes back to `/console/connections?gcp=connected`, `cancelled` or `failed` |
| `POST /api/connections/gcp/disconnect` | Erases the access and takes it back at Google |
| `GET /api/cloud` | Everything read live, grouped: projects, their environments (each with its box), components and their resources, with what is dedicated to a tenant apart; then what is mislabelled and what is not managed |
| `GET /api/cloud/costs` | What was spent in the current month, or in `?month=2026-01`: per project and environment, the shared platform apart, then mislabelled boxes, boxes made outside and what belongs to no box; the total, up to when the vendor had counted, and the delay stated. Amounts are in millionths, each currency apart. `able: false` and the reason when the export is not set |
| `GET /api/cloud/boxes` | Every box (project at the vendor) the access sees |
| `GET /api/cloud/boxes/{box}/resources` | The resources of one box, the regions read and what could not be read, with the reason |

Read today: Cloud Run services and jobs, Cloud Scheduler jobs, Cloud SQL
instances, Cloud Storage buckets and Artifact Registry repositories. Values
of variables and of secrets never come, nor what a scheduled job sends: only
names. A region that cannot be read is named and does not hide the others.

The service only reads at Google, except taking back its own access; the
tests fail if it does anything else. Reading costs asks one question of the
billing export, with a ceiling of 100 MiB on what the vendor may charge for
it; an error about costs never repeats the vendor's words, because they name
the table.

### Cloudflare

Not borrowed: a token the operator made at Cloudflare with "DNS Read" for the
one domain, kept in the secret store and read when the service starts. The
console cannot connect or disconnect it.

| Variable | What it is |
|---|---|
| `CLOUDFLARE_API_TOKEN` | The token, from the secret store |
| `CLOUDFLARE_ZONE_ID` | The vendor's identifier of the domain |

| Path | What it does |
|---|---|
| `GET /api/dns` | Every record of the domain, in four groups (domain proofs, e-mail, project addresses, other); each record says why it was put there and whether the console manages it |

The connection's status is `connected`, `expired` (the vendor says the token
ended or does not accept it), `unknown` (the vendor did not answer) or
`not configured`.

## The project file

`internal/project` validates `.aleogr/project.json`: first with the schema,
then with the rules the schema cannot express
([project-config.md](../docs/project-config.md)). The schema is a copy of
`docs/project.schema.json`, because the image is built from this folder alone;
a test fails when the two differ. The checker knows only the rules that schema
uses and refuses a schema with any other, so that no rule is skipped in
silence.

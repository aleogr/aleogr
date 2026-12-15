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

# Where the console itself runs

The console's own environment was assembled by hand, with guidance
(decision 13), in roadmap step 1.23. This page says what exists, so that it
can be understood or rebuilt. It holds no identifier: the examples are
fictitious (`example-console-ab12`, project number `123456789012`).

Everything here was made outside the console and carries no `aleogr-*` label,
so the dashboard shows it as Not managed and never touches it.

## What exists

| Piece | Name | Notes |
|---|---|---|
| Cloud project | `example-console-ab12` | Directly under the organization; linked to the billing account |
| Region | `us-central1` | Cheapest price tier; the service and the image store share it |
| Image store (Artifact Registry) | `console` | Docker format |
| Service (Cloud Run) | `console` | At most one instance, none when unused, 512 MiB; open to the public |
| Identity the service runs as | `console-run` | May only read the console's secrets |
| Identity that publishes | `console-deploy` | May only send images to `console`, update services and run them as `console-run` |
| Secret (Secret Manager) | `console-session-key` | Signs the sessions and seals what the browser keeps of the connections; drawn at random, never seen by anyone |
| Trust in GitHub (Workload Identity Federation) | pool `github`, provider `aleogr` | Accepts only this repository, only on `main` |
| Door at the domain (Cloudflare Worker) | `console` | At Cloudflare, not in the cloud project: receives every visit to `aleogr.dev` and hands it to the service. See "The door at the domain" |

Services turned on in the project: Cloud Run, Artifact Registry, Secret
Manager, IAM Credentials, Security Token Service, Firestore, Cloud Tasks.

The notebook and the queue of the tasks were added in roadmap step 2.3: see
"The notebook and the queue".

## How a version is published

A merge into `main` runs `.github/workflows/publish.yml`: the tests, then the
image, then the service. No key is stored anywhere. GitHub issues an identity
for the run; Google accepts it only if it comes from this repository on
`main`, and lends `console-deploy` for a few minutes.

The repository is public, so the project's identifier and number are two
repository secrets (`GCP_PROJECT_ID`, `GCP_PROJECT_NUMBER`), not text in a file.

The publication sets only what it owns: the image, the size and the session
key. The sign-in settings (see `api/README.md`) are put on the service by the
operator and are kept from one publication to the next.

The publication cannot open or close the service to the public:
`console-deploy` may not change who has access. The operator opened it once.

## The commands, in order

Run by the operator in the vendor's browser terminal, one at a time.

```bash
P=example-console-ab12

gcloud projects create "$P" --name="aleogr-console" --organization=ORGANIZATION
gcloud billing projects link "$P" --billing-account=BILLING_ACCOUNT
gcloud services enable run.googleapis.com artifactregistry.googleapis.com \
  secretmanager.googleapis.com iamcredentials.googleapis.com sts.googleapis.com --project="$P"

gcloud artifacts repositories create console --repository-format=docker \
  --location=us-central1 --project="$P"

gcloud iam service-accounts create console-run --project="$P"
gcloud iam service-accounts create console-deploy --project="$P"

head -c 48 /dev/urandom | base64 | tr -d '\n' | gcloud secrets create console-session-key \
  --data-file=- --replication-policy=automatic --project="$P"
gcloud secrets add-iam-policy-binding console-session-key --project="$P" \
  --member="serviceAccount:console-run@$P.iam.gserviceaccount.com" \
  --role="roles/secretmanager.secretAccessor"

gcloud iam workload-identity-pools create github --location=global --project="$P"
gcloud iam workload-identity-pools providers create-oidc aleogr --location=global \
  --workload-identity-pool=github --project="$P" \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.ref=assertion.ref" \
  --attribute-condition="assertion.repository == 'example-org/example-repo' && assertion.ref == 'refs/heads/main'"
gcloud iam service-accounts add-iam-policy-binding "console-deploy@$P.iam.gserviceaccount.com" --project="$P" \
  --role="roles/iam.workloadIdentityUser" \
  --member="principalSet://iam.googleapis.com/projects/123456789012/locations/global/workloadIdentityPools/github/attribute.repository/example-org/example-repo"

gcloud artifacts repositories add-iam-policy-binding console --location=us-central1 --project="$P" \
  --member="serviceAccount:console-deploy@$P.iam.gserviceaccount.com" --role="roles/artifactregistry.writer"
gcloud projects add-iam-policy-binding "$P" --condition=None \
  --member="serviceAccount:console-deploy@$P.iam.gserviceaccount.com" --role="roles/run.developer"
gcloud iam service-accounts add-iam-policy-binding "console-run@$P.iam.gserviceaccount.com" --project="$P" \
  --member="serviceAccount:console-deploy@$P.iam.gserviceaccount.com" --role="roles/iam.serviceAccountUser"

# After the first publication created the service:
gcloud run services add-iam-policy-binding console --region=us-central1 --project="$P" \
  --member="allUsers" --role="roles/run.invoker"
```

## The sign-in

Done by the operator once (roadmap step 1.31). It costs nothing.

1. In the vendor's screen "Google Auth Platform", create the application
   (external audience) and a client of type "Web application" whose only
   redirect address is the service's address followed by `/api/auth/callback`.
2. Keep the client's secret in the vault without showing it, and let the
   service read it:

   ```bash
   read -r -s -p "Secret: " X && printf '%s' "$X" | gcloud secrets create console-oidc-secret \
     --data-file=- --replication-policy=automatic --project="$P"; unset X
   gcloud secrets add-iam-policy-binding console-oidc-secret --project="$P" \
     --member="serviceAccount:console-run@$P.iam.gserviceaccount.com" \
     --role="roles/secretmanager.secretAccessor"
   ```

3. Put the settings on the service:

   ```bash
   gcloud run services update console --region=us-central1 --project="$P" \
     --update-env-vars="OIDC_ISSUER=https://accounts.google.com,OIDC_CLIENT_ID=CLIENT_ID,PUBLIC_URL=https://console.example.com" \
     --update-secrets="OIDC_CLIENT_SECRET=console-oidc-secret:latest"
   ```

4. Sign in once. The console refuses, because no identity is allowed yet, and
   writes the refused subject in the service's log. Take it from there and
   allow it, only when the last hour holds exactly one refused subject (the
   address is public, so somebody else may have tried):

   ```bash
   S=$(gcloud logging read 'resource.type="cloud_run_revision" AND resource.labels.service_name="console" AND textPayload:"sign-in refused"' \
     --project="$P" --freshness=1h --format='value(textPayload)' \
     | grep -o 'subject "[0-9]\+"' | grep -o '[0-9]\+' | sort -u)
   [ "$(echo "$S" | grep -c .)" = 1 ] && gcloud run services update console \
     --region=us-central1 --project="$P" --update-env-vars="OIDC_ALLOWED_SUBJECT=$S"
   ```

5. Sign in again: the console opens.

When the console's address changes, the new redirect address is added to the
client and `PUBLIC_URL` is changed. This was done in roadmap step 1.25: see
"The door at the domain".

## The connection with GitHub

Done by the operator once (roadmap step 1.12), on 15 December 2026. No
amount was shown on any of the vendor's screens.

1. At GitHub, in the operator's own account: Settings, Developer settings,
   GitHub Apps, New GitHub App.

   | Field | Value |
   |---|---|
   | Redirect URI (the documentation calls it "Callback URL") | The service's address followed by `/api/connections/github/callback` |
   | Expire user authorization tokens | On |
   | Request user authorization (OAuth) during installation | Off |
   | Webhook, Active | Off |
   | Repository permissions | "Contents: Read-only" and "Metadata: Read-only"; nothing else |
   | Where can this GitHub App be installed? | Only on this account |

   The app's page then says a private key must be generated before
   installing. It is not needed: the console uses no private key.

2. On the app's "Credentials" page, under "Client secrets", press "New
   secret". Keep it in the vault without showing it, as with the sign-in
   secret, under the name `console-github-secret`, and let the service's
   account read it:

   ```bash
   read -r -s -p "Client secret: " S && echo && \
     printf '%s' "$S" | gcloud secrets create console-github-secret \
       --data-file=- --replication-policy=automatic --project="$P"; unset S

   gcloud secrets add-iam-policy-binding console-github-secret --project="$P" \
     --member="serviceAccount:console-run@$P.iam.gserviceaccount.com" \
     --role=roles/secretmanager.secretAccessor
   ```

3. Put the settings on the service. The client identifier is on the app's
   "General" page:

   ```bash
   read -r -p "Client ID: " C && \
     gcloud run services update console --region=us-central1 --project="$P" \
       --update-env-vars="GITHUB_APP_CLIENT_ID=$C" \
       --update-secrets="GITHUB_APP_CLIENT_SECRET=console-github-secret:latest"
   ```

4. Install the app ("Install App" on the app's page). The operator chose
   "All repositories", so a new repository shows without another step; with
   "Only select repositories", only the chosen ones show.

When the console's address changes, the new return address is added to the
app. This was done in roadmap step 1.25: see "The door at the domain".

### What the live check saw

| Check | Result |
|---|---|
| Connecting | The browser came back to the connections page as connected |
| The connection | Connected, the operator's account, "Contents: read" and "Metadata: read", until the end of the session; no access shown |
| The repositories | The operator's repositories, none marked as managed |
| A repository without the project file | No file |
| A repository with nothing in it | No file |
| A valid project file | Read, with the point in history it was read at, and valid |
| A file with five mistakes made on purpose | Not valid, with the five reasons and where each one is |

The files were read from a private test repository of the operator, which
holds one test project.

Signing out on the hosted console was checked the same day: the browser
went back to the public page and `/api/connections` answered "not signed in".
Not checked on the hosted console: the "Disconnect" action, which has no
button until the Connections screen exists (step 1.21).

### The second app, which writes

Done by the operator once (roadmap step 2.14, decision 59), on 17 December
2026. No amount was shown on any of the vendor's screens.

1. A second GitHub App is registered the same way as the first, with the
   same return address and the same answers, and these repository
   permissions: "Contents", "Pull requests", "Repository creation",
   "Secrets", "Variables" and "Workflows", each "Read and write", plus
   "Metadata: Read-only". No "Administration".

2. Its client secret goes to the vault under the name
   `console-github-write-secret`, with the two commands of step 2 above and
   that name.

3. The settings on the service:

   ```bash
   read -r -p "Client ID: " C && \
     gcloud run services update console --region=us-central1 --project="$P" \
       --update-env-vars="GITHUB_WRITE_APP_CLIENT_ID=$C" \
       --update-secrets="GITHUB_WRITE_APP_CLIENT_SECRET=console-github-write-secret:latest"
   ```

4. The app is installed on its own. The operator chose "All repositories".

The two apps were given names that say which is which. Renaming the first
one did not end its connection.

Without these settings the console still reads: the GitHub block says the
access cannot be raised.

## The connection with Google Cloud

Done by the operator once (roadmap step 1.13), on 15 December 2026. No amount
was shown on any of the vendor's screens. It reuses the sign-in's OAuth client
and its secret, already in the vault, so nothing new is stored.

1. In the Google Cloud console, in the console's own project: "Google Auth
   Platform", "Clients", the sign-in's client. Add to "Authorized redirect
   URIs" the service's address followed by
   `/api/connections/gcp/callback`.

2. In "Google Auth Platform", "Data access", "Add or remove scopes", add the
   scopes the connection asks for (the one of Compute Engine came with step
   2.5; the operator connects again once for it to be asked):

   | Scope | Why |
   |---|---|
   | `https://www.googleapis.com/auth/cloud-platform.read-only` | Projects, storage, image registries |
   | `https://www.googleapis.com/auth/compute.readonly` | Private networks |
   | `https://www.googleapis.com/auth/run.readonly` | Cloud Run services and jobs |
   | `https://www.googleapis.com/auth/sqlservice.admin` | Cloud SQL; the vendor has no read-only one |
   | `https://www.googleapis.com/auth/cloud-scheduler` | Cloud Scheduler; the vendor has no read-only one |

3. In "Google Auth Platform", "Audience", "Test users", add the operator's
   own account. The application stays in "Testing"; it is not published.

4. Turn on, in the console's own project, the APIs it reads with. The
   readings are counted there:

   ```bash
   gcloud services enable cloudresourcemanager.googleapis.com \
     sqladmin.googleapis.com cloudscheduler.googleapis.com \
     storage.googleapis.com --project="$P"
   ```

   The calls that write are counted there too, whichever box they change:
   a task stops with the vendor's words when the API it calls is off in the
   console's own project (seen live in step 2.5). The shared platform asks
   for these, at no cost:

   ```bash
   gcloud services enable cloudbilling.googleapis.com \
     serviceusage.googleapis.com compute.googleapis.com \
     servicenetworking.googleapis.com iam.googleapis.com --project="$P"
   ```

5. Put the settings on the service, pointing at the same client and secret:

   ```bash
   read -r -p "Client ID: " C && \
     gcloud run services update console --region=us-central1 --project="$P" \
       --update-env-vars="GCP_OAUTH_CLIENT_ID=$C" \
       --update-secrets="GCP_OAUTH_CLIENT_SECRET=console-oidc-secret:latest"
   ```

### What the live check saw

| Asked | Seen |
|---|---|
| Connect | The vendor's warning for an application in testing, the consent with the four accesses and nothing else, then back at the console as connected |
| The connections | Google Cloud connected, until "with the session", the four permissions in plain words; no access shown |
| The boxes | Every project the operator's account sees, with labels and state |
| Everything together | Services, image registries, database instances, scheduled jobs and a storage bucket, each under its box; variables and secrets by name only; what could not be read said beside, with the reason |

Nothing in the cloud carries the console's mark yet, so everything came as
"not managed", which is right. Grouping by project, environment and component
was therefore checked only by the automatic tests; it shows live when the
console first makes something (delivery 2).

Two defects showed and were fixed after the check: one region that refused a
reading hid the other regions of that kind, and what a scheduled job sends
(body and header values) came among its other properties. Both fixes are
covered by tests; they were not seen again on the hosted console.

When the console's address changes, the new return address is added to the
client. This was done in roadmap step 1.25: see "The door at the domain".

## The billing export

Done by the operator once (roadmap step 1.15), on 15 December 2026. No amount
was shown on any of the vendor's screens. Loading the export is free; keeping
and reading it is BigQuery usage, far inside what is free each month
([facts.md](facts.md)).

1. Turn the BigQuery API on in the console's own project and make the dataset
   that receives the export, in the `US` multi-region:

   ```bash
   gcloud services enable bigquery.googleapis.com --project="$P"
   bq --location=US mk --dataset "$P:billing_export"
   ```

2. In the Google Cloud console, "Billing", "Billing export", "Standard usage
   cost", "Edit settings": choose the console's project and the dataset
   `billing_export`, and save. The other exports stay off.

3. When the vendor has made the table (some hours later), tell the service
   where it is. The table's name carries the billing account, so it is typed,
   never written here:

   ```bash
   bq ls "$P:billing_export"
   read -r -p "Table (project.dataset.table): " T &&      gcloud run services update console --region=us-central1 --project="$P"        --update-env-vars="GCP_BILLING_EXPORT_TABLE=$T"
   ```

The account that connects to Google Cloud has to be able to read that dataset
and to ask questions in that project; the operator, who owns both, is.

### What the live check saw

Checked on the hosted console on 15 December 2026 (roadmap step 1.15):

- Before the table existed, and before the service was told where it is,
  the console answered that it cannot read costs, and why.
- With the table set and Google Cloud connected, the current month answered
  with no amount: the vendor had not counted it yet.
- October and November answered amounts in the currency of the account, each
  project under "not managed", a project the account no longer sees and a
  cost tied to no project under "other". Each total was the sum of its lines,
  and the two months together matched the sum asked directly of the vendor.
- No new consent was asked for: the connection reads costs with the access
  it already had.

One slip was seen there and fixed: with nothing counted, the lists and the
total were left out of the answer instead of coming empty.

Not seen there: a cost under a project and environment of the console, and
the shared platform's, since nothing has the console's mark yet; the current
month with amounts.

After the fix was published the current month, still with nothing counted,
answered every list and the total, empty.

Left for later: the question reads the whole table. It is small and the
console sets a ceiling on each reading, so nothing is charged; reading only
the days of the month asked for waits until the table is large enough to
matter.

## The connection with Cloudflare

Done by the operator once (roadmap step 1.14), on 15 December 2026. No amount
was shown on any of the vendor's screens. Unlike the two borrowed
connections, this one is a token kept in the secret store
([decision 6](decisions.md)): the console only reads it.

1. At Cloudflare, in the operator's profile: "API tokens", "Create token".
   Give it a name, choose "Start from scratch", "Start with a Zone policy".
   In the policy: "Include", "Specific zone", the one domain; under
   "DNS & Zones", on the line "DNS", tick "Read" and nothing else. No end
   date, no address filter. The summary must read one domain and
   "DNS: Read". The value shows once: it is never put in a screenshot, a
   conversation or a file.

2. Store it, typed into a prompt that does not show it, and let the
   service's own account read that one secret:

   ```bash
   read -r -s -p "Token: " CF && echo && printf '%s' "$CF" | \
     gcloud secrets create console-cloudflare-token --project="$P" \
       --replication-policy=automatic --data-file=- ; unset CF
   gcloud secrets add-iam-policy-binding console-cloudflare-token \
     --project="$P" --role="roles/secretmanager.secretAccessor" \
     --member="serviceAccount:console-run@$P.iam.gserviceaccount.com"
   ```

3. Put the settings on the service. The zone identifier is on the domain's
   "Overview" page at the vendor, under "API"; it is not a secret, and it
   does not go into the repository:

   ```bash
   read -r -p "Zone ID: " ZID && \
     gcloud run services update console --region=us-central1 --project="$P" \
       --update-env-vars="CLOUDFLARE_ZONE_ID=$ZID" \
       --update-secrets="CLOUDFLARE_API_TOKEN=console-cloudflare-token:latest" ; unset ZID
   ```

To change the token: make a new one at the vendor, add it as a new version of
the secret, publish a revision, then delete the old token at the vendor and
disable the old version. To end the connection: delete the token at the
vendor.

Since 2 January 2027 (roadmap step 3.3) the same token reaches every domain
of the account, still only to read, so that a project can be launched on any
of them: "Edit" on the token; in the policy "Include", "All zones from an
account", the account; under "DNS & Zones", "Read" on the lines "DNS" and
"Zone", and nothing else. The summary must read all zones, "DNS: Read" and
"Zone: Read". The value stayed the same and the console listed the domains
with no new revision. Never "Roll", which changes the value.

### The second token, the one that writes

The console makes the address of an environment (its door and its guest
list, [decisions 56 and 65](decisions.md)) with a second token, kept apart
from the first so that reading never carries the power to write.

1. At Cloudflare, "API tokens", "Create token", "Start from scratch", a
   policy of the account. Tick five permissions and nothing else: "Workers
   Scripts: Edit", "Access: Apps and Policies: Edit", "Access:
   Organizations, Identity Providers, and Groups: Read", and, to take a
   guest off a list (roadmap step 2.9), "Access: Users: Edit" (the last
   sign-ins and the seats) and "Access: Organizations, Identity Providers,
   and Groups: Revoke" (signing one guest out). No end date. A token that
   exists can be edited to take more permissions and keeps its value (seen on 30
   December 2026); "Roll" is what changes the value.

2. Store it as a second secret, under a name of the operator's choice (`S`
   below), typed into a prompt that does not show it, and let the service's
   own account read that one secret, as with the first token:

   ```bash
   read -r -s -p "Token: " CF && echo && printf '%s' "$CF" | \
     gcloud secrets create "$S" --project="$P" \
       --replication-policy=automatic --data-file=- ; unset CF
   ```

3. Put it on the service. It is read when the service starts:

   ```bash
   gcloud run services update console --region=us-central1 --project="$P" \
     --update-secrets="CLOUDFLARE_WRITE_TOKEN=$S:latest"
   ```

With it in place, Connections shows Cloudflare with write access, and
"Initialize" shows the address among what it makes. Without it, an
environment is initialized with no address. Done by the operator on 19
December 2026; the first six active secret versions of an account are free.

### What the live check saw

| Asked | Seen |
|---|---|
| The connections | Cloudflare connected, the domain, until "no end", "DNS: read the records of one domain", where it is changed; no token shown |
| The records | Every record of the domain, in four groups: domain proof, e-mail, project address, other; each with the sentence that says why. The groups add up to the total |

No record carries the console's mark yet, so every one came as "not managed",
which is right. A managed record, a domain with more than a hundred records
and a real token that ended were checked only by the automatic tests.

Two defects showed and were fixed after the check; both fixes are covered by
tests. The first was seen again on the hosted console, fixed; the second was
not, because it needs a token that is not valid. Addresses two levels
under the domain, made by the previous platform, came as "other": an address
is now an address at any level, and a deeper one says so. And the vendor
answers a token that is not valid differently on each route; one of the three
was read as a refusal instead of an ended connection.

## The door at the domain

The console answers at `aleogr.dev` through a Cloudflare Worker placed in
front of the service (decision 55; the code is in [`edge/`](../edge/README.md)).
It was assembled by hand in roadmap step 1.25, on the Free plan, at no cost.
The address the cloud gave the service stays open: the Worker needs it.

At Cloudflare, in the account (not inside the zone), under Workers & Pages:

1. Create a Worker named `console` from the "Hello World" start.
2. In its settings, add a variable of type Text named `ORIGIN`, holding the
   host of the service with no `https://` and no path
   (`console-123456789012.us-central1.run.app` in the example).
3. Open the editor on the latest version (adding the variable makes a new
   one; an older version opens read-only), replace the code with
   `edge/worker.js` and deploy.
4. Under Domains, add a domain with the subdomain left empty, so that it is
   the domain itself. Cloudflare creates the DNS record and the certificate.
   The domain had no address record of its own before; had there been one, it
   would have to be removed first, with the operator's yes.

Then the new address is told to whoever sends the browser back:

5. At the Google client (one client serves the sign-in and the connection
   with Google Cloud), add the redirect addresses
   `https://aleogr.dev/api/auth/callback` and
   `https://aleogr.dev/api/connections/gcp/callback`.
6. At the GitHub App, add the return address
   `https://aleogr.dev/api/connections/github/callback`.
7. Change the service's own address:

   ```sh
   gcloud run services update console --region=us-central1 --project="$P" \
     --update-env-vars="PUBLIC_URL=https://aleogr.dev"
   ```

8. Sign in at the new address and connect GitHub and Google Cloud again:
   those two connections live in cookies of the browser, which belong to one
   address. The connection with Cloudflare is a secret of the service and
   needs nothing.

The old return addresses were kept at both vendors. Signing in at the address
the cloud gave is expected to fail, since the service now sends the browser
back to `aleogr.dev`; this was not tried.

### What the live check saw

Checked on 15 December 2026 (roadmap step 1.25):

- The Worker's own preview address showed the public presentation, so the
  service accepts visits that come from a Worker.
- Adding the domain itself as a custom domain was offered on the Free plan.
- `aleogr.dev` opened the public presentation in the browser with no
  certificate warning; `/api/health` answered 200 and `/api/session` 401
  without a session.
- The sign-in at `aleogr.dev` worked and landed on the Overview.
- GitHub and Google Cloud were connected again at the new address; the
  Connections screen showed 3 of 3 connected.
- The Overview showed the same real state as before, read through the door.

Not seen: the speed compared with the direct address, the daily limit being
reached, and the sign-in failing at the old address. Plain `http://` is
answered without a redirect to `https://`; browsers force HTTPS on `.dev`.

## The Connections screen

Checked on the hosted console on 15 December 2026 (roadmap step 1.29):

- The three blocks showed, in order, with the count matching them.
- GitHub and Google Cloud were each connected from the screen, through the
  vendor's own pages, and each ended from it; ending asked first.
- Cloudflare showed its state, how the token is kept and where it is
  changed, with no button. No token showed.
- "Signed in as" showed the doorkeeper and since when, and no name, number
  or address.

Two slips were seen there and fixed: the sentence said after coming back
from a vendor stayed on screen after a disconnect, and the hint to start
with GitHub never showed, because the token in the secret store always
counts as connected. Both fixes are covered by tests and were seen on the
hosted console after they were published: the hint and the prominent button
with nothing borrowed, and the address cleaned after coming back from GitHub.
The sentence going away with the next action was seen only in tests.

Not seen there: a connection that expired, and a last error.

### Raising and lowering

Checked on the hosted console on 17 December 2026 (roadmap step 2.14). It
cost nothing.

| Check | Result |
|---|---|
| GitHub, before the second app's settings | "The access cannot be raised", no button |
| GitHub, raise | The vendor asked to authorize the second app; back as raised, the access line in the warning color with the hour, seven entries under "Can write", the reading untouched |
| GitHub, lower | At once, without asking: back to reading, "Nothing now", still connected with the same start |
| Google Cloud, raise | The vendor asked for full access to Google Cloud; back as raised, with the full-access sentence under "Can write" |
| Google Cloud, lower | The screen asked first, saying the whole access ends; then the vendor asked for the four reading accesses again; back connected at reading, with a new start |
| Cloudflare | "Add write token" opened the three steps and changed nothing |
| The count at the top | 0, then 1, then 0 again, each time matching the blocks |

Not seen there: a write token of Cloudflare in the secret store, a
disconnect or a sign-out with a raised access, a raised access that
expired, an action refused for lack of write access (no action writes yet),
and, at the vendors, that the access given back had really ended. The first
four are covered by tests.

## The Costs screen

Checked on the hosted console on 15 December 2026 (roadmap step 1.28):

- November beside October showed the amounts the service answers: the
  summary with usage, credits and what is paid, and under "Not managed" the
  boxes made outside, a box the account no longer sees and what is tied to
  no box. The total row of the part matched the summary.
- With no shared platform and no project, each of those parts said so.
- Without the connection with Google Cloud the screen said so and led to
  Connections.

Amounts are rounded to cents on screen and added before rounding, so the
lines of a part, added by hand, can differ from its total by a cent; one
did.

One slip was seen there and fixed: the screen said "not connected" also for
a connection that expired. It now tells the two apart, and says when the
account may not read the export.

Not seen there: the current month with amounts, a cost under a project and
the shared platform's, the links to the earlier and the later month, a
narrow window, and the fix above after it was published.

A second slip was seen on 15 December 2026, at the acceptance (roadmap step
1.26), and fixed: the export had been turned on the day before and the vendor
had filled it in only up to 8 November, yet the screen called November a
"whole month" and showed less than the vendor's own billing report. The
check of step 1.15 had compared the screen with the same export, not with
that report, so it could not see this. The screen now asks the export up to
when it goes: a past month is called whole only when the export reaches its
end, otherwise the column says up to which day it was counted and a warning
says the amounts are lower than the real ones.

The fix was seen on the hosted console on 16 December 2026: November said
"counted up to Nov 9, 2026" and the warning showed, in both themes, with the
same amounts the export answered when asked directly. Not seen yet: the
amounts matching the vendor's billing report once the export has caught up. The export also held
amounts for 1 to 7 November that the report did not show; not explained.

## The Shared platform screen

Checked on the hosted console on 15 December 2026 (roadmap step 1.22):

- The console has created no shared platform, and the screen said so: "Not
  created yet", that it is created with the first project that uses it,
  what it will hold, and that a database instance the console does not
  manage is not the shared platform.
- The link led to Not managed. A box named "shared", made before the
  console and without its labels, was there with its four resources: the
  screen did not take it for the platform, as it should not.

Not seen there, because nothing of it exists yet: the instance on or
stopped, the cost of the month, who uses it, the rest of the platform, a
resource of the platform on its own screen, and a narrow window. These are
covered by the automated tests, and are to be checked on the hosted console
when the console creates the platform (delivery 2, step 2.5).

## The Domain screen

Checked on the hosted console on 15 December 2026 (roadmap step 1.21):

- The header showed the domain, the DNS provider, twenty-three records,
  none managed by the console and twenty-three not managed, and the link to
  the provider.
- The records showed in separate groups: three domain proofs, fourteen
  e-mail records and six project addresses, twenty-three in all. Each one
  was in the right group, with its sentence of what it is for and "No" in
  the Managed column.
- The project addresses showed where they point, the proxy off, and no
  project or environment, since none is managed. The filter by project was
  there.
- "Other" and "Needs attention" did not show: nothing was left without a
  group, and no environment of the console is in the cloud.
- A record led to its own screen, under Domain: the type, the mark "Not
  managed, never touched", what it is for, the four explained fields, no
  labels, and the fourteen properties the provider returned, in the table
  and as returned. The record carries a comment left by the previous
  project; it is not the mark of the console, and the record came as not
  managed, as it should.

Not seen there: a record the console manages, with its project, its
environment and its labels; the filter in use; "Needs attention"; "Other";
the records not read; and a narrow window. These are covered by the
automated tests.

## The Not managed screen

Checked on the hosted console on 15 December 2026 (roadmap step 1.20):

- The header counted eleven boxes, fourteen resources, two repositories and
  twenty-three DNS records. The boxes are the eleven the account sees, and
  the resources are the sum of what each block says it has.
- Each box showed as a folded block, by name, with its identifier, where it
  sits and how many resources it has. Open, the block of the console's own
  box showed its two resources (the image store and the service, both
  "fine", the service with the vendor's word beside it), the link to the
  vendor, and what could not be read in it.
- A resource without the labels led to its screen, under "Not managed",
  with the mark "Not managed, never touched" and the version of the
  publication made minutes before.
- The two repositories without a project file showed with visibility and
  last change; the repository with a project file was not among them.
- The DNS records showed as a count only, with the way to Domain.
- No part for loose resources showed: the console manages no box yet.

Not seen there: a loose resource in a box of the console, a source that was
not read, "Everything is managed", and a narrow window. These are covered by
the automated tests.

Seen there and left for later: the sentence about the jobs that could not
be read in one region repeats itself and is hard to read.

## The Resource screen and the secret values

Checked on the hosted console on 15 December 2026 (roadmap step 1.19), on the
console's own service, which was made outside the console:

- The screen opened under "Not managed" with the name, the kind, the mark
  "Not managed, never touched", the status with the vendor's word beside
  it, and the link to the vendor's page.
- The explained fields showed the region, the addresses, the entry, the
  last deployment and the version: the commit of the publication made
  minutes before, with the whole name of the image. It was the first
  version seen written on a screen there.
- The eight variables and the five secrets showed by name, each with "Value
  never shown"; each secret said where it is kept. No value showed.
- "All other properties" started folded and said 82. Open, every property
  the vendor returned was there, and every value of a variable read "Value
  never shown", in the table and in the text as the vendor returned it.

Not seen there: the filter in use, a resource the console manages with its
labels, the table of variables and secrets on the Environment screen, a
scheduled job and a narrow window. These are covered by the automated tests.

## The Project screen and the version

Checked on the hosted console on 15 December 2026 (roadmap step 1.18):

- On the Overview the name of the test project led to its screen.
- The screen showed the names, the phase, the mark of a test project, the
  repository with its visibility and the file as valid; one line in "Needs
  attention"; the table with the one environment as a column, its nine
  properties and, below the band, the one component with its small
  properties and "Not in the cloud"; then the rest of the project file as
  name and value pairs, the link to the file and the whole file.
- The version was compared at its source, on the console's own service: the
  image the service answered for it ended in the commit of the publication
  made minutes before, the one of the merge of this step.

Not seen there, because the console has created nothing in the cloud yet and
only what it manages shows on these screens: a version written on a screen,
"Mixed", several environments side by side, the result of a job, a file that
is not valid, and a narrow window. These are covered by the automated tests.

## The Environment screen and the status

Checked on the hosted console on 15 December 2026 (roadmap step 1.17):

- On the Overview the name of the one environment led to its screen.
- The screen showed what the project file says (how it receives versions,
  region, access, no database, its address, no clean alias), one line in
  "Needs attention" saying the environment was not found in the cloud, the
  explanation that there is no resource and so no status to show, and that
  it has no tenants. The path led back to the Overview.
- The status was compared on a real resource, the console's own service.
  The service answered "fine" for it, with the vendor's word beside
  (`CONDITION_SUCCEEDED`), and the vendor's console showed the same service
  with its sign of success. The image store beside it came as "fine" with
  no word of the vendor: the vendor gives no status for that kind.

Not seen there, because the console has created nothing in the cloud yet: an
environment that is in the cloud, the counts on the Overview, a resource that
needs attention or is stopped, the tenants with something dedicated, what
was made outside in the box of an environment, and a narrow window.

Seen in the same answer and left for later: the vendor refused the reading
of jobs in one region, and the answer said so beside what was read.

## The Overview

Checked on the hosted console on 15 December 2026 (roadmap step 1.16):

- Without the connection with GitHub the projects part said so and led to
  Connections, and "Needs attention" had one line for it. The summary line
  stayed: connections, no shared platform yet, the boxes and resources made
  outside, and no cost counted for the month yet.
- After connecting, the one repository with a project file showed as a
  project, with its one environment. Its file says it is a test, so it
  showed under "Test projects", and the projects part said no project was
  found and how one comes to show.
- The environment is in the file and not in the cloud: its row said so, with
  the hollow circle, and "Needs attention" had one line for it. The row also
  showed its address under `aleogr.dev`, no tenants and no database.

Not seen there: a project that is not a test, an environment that is in the
cloud, a project file that is not valid, a cost on a row, a narrow window,
and the block of a project folded.

## The frame of the console

Checked on the hosted console on 15 December 2026 (roadmap step 1.30):

- Each of the six places of the navigation opened at its own address, with
  the place marked in the navigation and named in the top bar.
- An address that does not exist showed "Not found" inside the frame, with a
  path of two steps; the first step led back to the overview.
- The top bar showed when the reading was made, and its last control opened
  Preferences.
- In a narrow window the navigation went away, a menu button opened it as a
  panel over the screen, and the top bar kept only the time.
- With the page scrolled the navigation stayed in place; the top bar went up
  with the page.

Not seen there: the panel closing (button, Escape, click outside), reading
again, and the warning, which shows only when a connection is down.

Four adjustments asked for at the acceptance were checked on the hosted
console on 16 December 2026 (roadmap step 1.32):

- The button at the start of the top bar collapsed the navigation to its
  icons, with the current place still marked, and the choice held from one
  screen to the next.
- The button beside "Read again" switched between the light and the dark
  theme.
- The tab of the browser showed the mark of the product as the page's icon.
- The mark, clicked on the Costs screen, led to the Overview.
- With the navigation collapsed, pointing at each of the six icons showed
  the name of its place.

Not seen there: the choices still holding after the browser is closed.

The Overview with one card per environment (roadmap step 1.33) was seen on the
hosted console on 16 December 2026, at two window widths. Wide, with the
navigation open: the four items of the summary in one row and the card of the
one environment taking half of its project block. Narrow, with the navigation
gone: the items two and two, the card still half of the block. Neither showed
a sideways scroll bar. Not seen: a window as narrow as a phone, a project with
several environments, and an environment that is in the cloud; these are
covered by the automatic tests and by screenshots with made-up data only.

The four adjustments of roadmap step 1.34 were seen on the hosted console on
16 December 2026. The tables of the Domain screen fold at three window widths
and never scroll sideways. The note on the Costs screen is a yellow warning,
in the light theme and in the dark one. The explained fields of a DNS record
are a list, at three window widths, and a long value breaks inside it. What a
record is for shows in a tip under its name, in the light theme and in the
dark one, and the content column took the width that was freed. Not seen: the
list on the screen of a resource of the cloud (there is none yet), the tip by
keyboard focus and on a touch device, and the list in the dark theme.

## The notebook and the queue

A task goes on with the tab closed because a queue wakes the service once
per step, and what the task did is written in a notebook (decisions 8 and
60). Both live in the console's own cloud project.

| Piece | Name | Notes |
|---|---|---|
| Notebook (Firestore) | the default database, `(default)` | Native mode, Standard edition, `us-central1`. The one free database of the project; the vendor's answer said `freeTier: true`. Point-in-time recovery off |
| Queue (Cloud Tasks) | `console-queue` | `us-central1`. At most 20 attempts per call, 5 to 60 seconds between two |
| What the service may do | `roles/datastore.user` on the project, `roles/cloudtasks.enqueuer` on that queue only | Given to `console-run` |

The commands, in order, with `P` as in "The commands, in order":

```bash
gcloud services enable firestore.googleapis.com cloudtasks.googleapis.com --project="$P"
gcloud firestore databases create --location=us-central1 --project="$P"
gcloud tasks queues create console-queue --location=us-central1 --project="$P" \
  --max-attempts=20 --min-backoff=5s --max-backoff=60s
gcloud projects add-iam-policy-binding "$P" --condition=None \
  --member="serviceAccount:console-run@$P.iam.gserviceaccount.com" --role="roles/datastore.user"
gcloud tasks queues add-iam-policy-binding console-queue --location=us-central1 --project="$P" \
  --member="serviceAccount:console-run@$P.iam.gserviceaccount.com" --role="roles/cloudtasks.enqueuer"
gcloud run services update console --region=us-central1 --project="$P" \
  --update-env-vars="NOTEBOOK=firestore,TASKS_QUEUE=projects/$P/locations/us-central1/queues/console-queue"
```

The region of the database cannot be changed afterwards. The queue calls
`PUBLIC_URL` + `/api/tasks/wake`, so its calls come in through the door at
the domain like any visit; `TASKS_WAKE_URL` names another address when that
is wanted. The call carries no identity of the queue: the service accepts it
only when its body opens with the service's own key. Without `NOTEBOOK` and
`TASKS_QUEUE` the service keeps the tasks in memory and the Tasks screen says
so in a warning.

Erasing the notebook, when it is wanted (it asks before it does):

```bash
gcloud firestore bulk-delete --collection-ids=tasks --database='(default)' --project="$P"
```

### What the live check saw

Checked on the hosted console on 17 December 2026 (roadmap step 2.3), with
the test task, which reads the account at GitHub with the access it took and
then waits. It cost nothing.

| Check | Result |
|---|---|
| The Tasks screen before the set-up | The warning that the console was started without a notebook |
| The Tasks screen after the set-up | The warning gone; the list read from the notebook |
| A task of five steps, four of them waiting 30 seconds, with the screen open | Done in 2 min 5 s; each step shown as it happened; "1 task running" in the top bar; the queue's calls passed the door at the domain |
| The same task with every tab of the console closed for three minutes | Done in 2 min 4 s, found in the history when the console was opened again |
| A task made to fail at its third step | Stopped after 7 s; "1 needs you" in the top bar; the step said what was answered and that nothing is undone by itself |
| Continue on that task | Went on from the step that stopped, with the access taken again from the session; the two steps already done were not done again; ended as done |
| The notebook erased | Tasks back to "No task was started yet", with no history; the Overview as before, with its project, its environment and the cost of the month |

Four defects showed and were corrected after the check: the sign in the top
bar stayed on the task screen after the task ended, the time in the top bar
did not follow the task screens while they read by themselves, one
continuation was written "Continued 1 times", and the step that went on
counted the time it had waited for the operator. The corrections are covered
by tests and were seen on the hosted console afterwards, on the same day.

Not seen there: a call of the queue that finds the service busy or down, a
wake that the queue refuses, an access that ends while a task runs, two
tasks at once, the history past fifty tasks, and the task screens in a
narrow window (these last ones were seen with made-up data only). The first
five are covered by tests.

## Not done yet

- Cleaning old images automatically (a cleanup policy on the image store).
- Publishing the door from the repository: the Worker is pasted by hand, so
  the copy at Cloudflare can drift from `edge/worker.js`.

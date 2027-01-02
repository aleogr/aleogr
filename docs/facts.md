# Checked facts

What deliveries 1 and 2 depend on, checked against the vendor's own
documentation (roadmap steps 1.2, 2.1, 2.4, 2.12 and 2.14). Each fact has its source. Checked
on 2026-12-15, and on 2026-12-16 for delivery 2; prices and limits change, so
a fact is checked again before money depends on it.

A fact marked **Not confirmed** was not found on a vendor page. Nothing is
built on it before a free test or a new check settles it.

Prices are in US dollars.

## Google Cloud

### Hosting the service (Cloud Run)

| Fact | Value | Source |
|---|---|---|
| Free per month, billed by request | 180,000 vCPU-seconds, 360,000 GiB-seconds, 2 million requests | [Cloud Run pricing](https://cloud.google.com/run/pricing) |
| The free amount is shared | Added up across projects of the same billing account; resets every month | same |
| Idle with zero minimum instances | Not charged | same |
| Beyond the free amount, Tier 1 region | $0.000024 per vCPU-second, $0.0000025 per GiB-second, $0.40 per million requests | same |
| Tier 1 regions in the US | us-central1, us-east1, us-east4, us-east5, us-south1, us-west1, us-west8 | same |
| Outbound data | 1 GiB free per month within North America, then Premium Tier rates | same |

### Storing the images (Artifact Registry)

| Fact | Value | Source |
|---|---|---|
| Free storage | 0.5 GiB per month | [Artifact Registry pricing](https://cloud.google.com/artifact-registry/pricing) |
| Beyond it | $0.000136986 per GiB per hour (about $0.10 per GiB per month, our arithmetic) | same |
| Pulling an image from the same region | Free | same |

### Secrets (Secret Manager)

| Fact | Value | Source |
|---|---|---|
| Free per month | 6 active secret versions, 10,000 access operations | [Secret Manager pricing](https://cloud.google.com/secret-manager/pricing) |
| Beyond it | About $0.06 per version per month; $0.03 per 10,000 accesses | same |
| A disabled version | Still counts as active | same |
| The free amount is shared | Added up across projects of the same billing account | same |

### Around the hosting (step 1.23)

Checked on 2026-12-15.

| Fact | Value | Source |
|---|---|---|
| Publishing from GitHub without a stored key (Workload Identity Federation) | "All use of Identity and Access Management API is free of charge"; the federation pages state no price of their own | [IAM pricing](https://cloud.google.com/iam/pricing) |
| Logs | First 50 GiB per project per month free, kept 30 days by default at no retention charge | [Observability pricing](https://cloud.google.com/products/observability/pricing) |
| Cleaning old images | Cleanup policies can keep a number of recent versions and delete the rest; no charge is listed for them | [Cleanup policies](https://docs.cloud.google.com/artifact-registry/docs/repositories/cleanup-policy) |
| The free image storage is shared | 0.5 GiB across all projects of the billing account; moving data within the same region is free | [Artifact Registry pricing](https://cloud.google.com/artifact-registry/pricing) |
| The service's own address | Every service has a stable HTTPS address ending in `run.app`; no charge is listed for it | [HTTPS requests](https://docs.cloud.google.com/run/docs/triggering/https-request) |
| Billing account | Required for the free tier and to deploy to Cloud Run in a project of one's own | [Free cloud features](https://docs.cloud.google.com/free/docs/free-cloud-features) |
| Memory of a service | Default 512 MiB; minimum 128 MiB (first generation) or 512 MiB (second generation) | [Memory limits](https://docs.cloud.google.com/run/docs/configuring/services/memory-limits) |
| Secrets in a service | Read as environment variables when an instance starts; the free amount (6 versions, 10,000 reads) is shared across the billing account | [Secrets](https://docs.cloud.google.com/run/docs/configuring/services/secrets), [Secret Manager pricing](https://cloud.google.com/secret-manager/pricing) |
| An image built outside Google | Cloud Build is used only when deploying from source; it charges by build-minute, so no build means no charge (our reading; no page says it in one sentence) | [Deploying from source](https://docs.cloud.google.com/run/docs/deploying-source-code), [Cloud Build pricing](https://cloud.google.com/build/pricing) |
| Sign-in client asking only for the identity | Verification "is not mandatory" for non-sensitive scopes; apps in testing are not subject to it | [When verification is not needed](https://support.google.com/cloud/answer/13463073) |
| Cost of creating a sign-in client | **Not confirmed**: no page states a price or says it is free | — |

### Pointing a domain at the service

| Way | What the vendor says | Cost | Source |
|---|---|---|---|
| Global external Application Load Balancer | Recommended | $0.025 per hour for the first forwarding rules (about $18 per month with no traffic, our arithmetic) plus $0.008 per GiB | [Mapping custom domains](https://docs.cloud.google.com/run/docs/mapping-custom-domains), [Load balancing pricing](https://cloud.google.com/load-balancing/pricing) |
| Cloud Run domain mapping | Preview, limited availability, "not recommended for production services"; some regions only (us-central1, us-east1, us-east4, us-west1 among them); the certificate takes about 15 minutes and up to 24 hours; no wildcards | **Not confirmed**: no page states a price or says it is free | [Mapping custom domains](https://docs.cloud.google.com/run/docs/mapping-custom-domains) |
| Firebase Hosting in front | "Low price"; 60-second request timeout; the service must accept all ingress; cookies are stripped from requests to the service, and only one named `__session` passes | A billing account must be tied to the Firebase project to use Cloud Run behind it, which moves the project to the pay-as-you-go plan. 10 GB stored free; transfer free up to 360 MB per day on one page and 10 GB per month on another. Whether the custom domain itself is free: **not confirmed** | [Firebase Hosting and Cloud Run](https://firebase.google.com/docs/hosting/cloud-run), [Firebase pricing](https://firebase.google.com/pricing) |
| Cloudflare Worker in front | A Worker on a custom domain of the zone, the apex included: Cloudflare creates the DNS record and the certificate. It cannot be created on a hostname that has a CNAME record. Overriding the Host header with an Origin Rule, the other way to put Cloudflare in front, is for the Enterprise plan only | Free plan: 100,000 requests per day, 10 ms of processor per request (waiting for the service does not count), 50 requests to other addresses per visit, request body up to 100 MB. Past the daily limit a route either skips the Worker or answers error 1027, as chosen. The paid plan starts at $5 per month | [Workers pricing](https://developers.cloudflare.com/workers/platform/pricing/), [Workers limits](https://developers.cloudflare.com/workers/platform/limits/), [Custom Domains](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/), [Origin Rules](https://developers.cloudflare.com/rules/origin-rules/) |

Read again on 15 December 2026, before step 1.25. The operator chose the
Cloudflare Worker (decision 55). Two things no page says were settled by a
free test in step 1.25, on 15 December 2026: the service answers visits
handed over by a Worker (which Host header it receives was not looked at; the
service does not use it), and a Custom Domain on the domain itself is offered
on the Free plan.

### Names and labels

| Fact | Value | Source |
|---|---|---|
| Project identifier | 6 to 30 characters; lowercase letters, digits and hyphens; starts with a letter; does not end with a hyphen; never reusable, even after deletion | [Creating and managing projects](https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects) |
| Cloud Run service name | 49 characters or less; begins with a letter; does not end with a hyphen; unique per region and project; cannot change | [Deploying](https://docs.cloud.google.com/run/docs/deploying), [services.create](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/create) |
| Allowed characters of a service name | **Not confirmed** on a page that was opened (lowercase letters, digits and hyphens, from memory) | — |
| Labels | Up to 64 per resource; key 1 to 63 characters, starting with a lowercase letter; value up to 63 characters, may be empty; lowercase letters, digits, underscores and dashes | [Labels overview](https://docs.cloud.google.com/resource-manager/docs/labels-overview) |

### Reading costs (item 6 of "To verify during construction")

| Fact | Value | Source |
|---|---|---|
| Cloud Billing API | Does not return what was spent: only billing accounts, links to projects and the public price catalog | [Cloud Billing API](https://docs.cloud.google.com/billing/docs/reference/rest) |
| Budgets API | Returns the budget, not what was spent | [Budgets](https://docs.cloud.google.com/billing/docs/reference/budget/rest/v1/billingAccounts.budgets) |
| Where the actual cost per project is | In the billing export to BigQuery, which has to be turned on once in the billing account | [Export to BigQuery](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery) |
| Is the export the only way | **Not confirmed** as a vendor statement; no method that returns spend was found | — |
| Delay | "Typically within a day, but can sometimes take more than 24 hours"; no guarantee | [Export tables](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables) |
| Cost of the export | Loading is free; storing and querying are BigQuery usage | [Export to BigQuery](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery) |
| BigQuery free per month | 10 GiB stored and 1 TiB queried | [BigQuery pricing](https://cloud.google.com/bigquery/pricing) |
| With borrowed access | Yes: a query runs with the signed-in user's access | [jobs.query](https://docs.cloud.google.com/bigquery/docs/reference/rest/v2/jobs/query) |

#### Read in the documentation for step 1.15

| Fact | Value | Source |
|---|---|---|
| Scope for asking a question | `jobs.query` and `jobs.getQueryResults` accept `cloud-platform.read-only`; `jobs.insert` does not | [jobs.query](https://docs.cloud.google.com/bigquery/docs/reference/rest/v2/jobs/query) |
| How the export fills in the past | When first turned on, with a multi-region dataset, it adds the current and the previous month, in order of time; it can take up to five days to catch up. Until then a past month is only partly there | [Set up the export](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-setup) |
| What the export needs first | A dataset that already exists, and the BigQuery API turned on | [Export to BigQuery](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery) |
| Where to put the dataset | A multi-region (US or EU) is recommended; only there the export brings the current and the previous month from before it was turned on | Same page |
| First data | "A few hours" after turning on; the months from before may take up to five days | Same page |
| Name of the table | `gcp_billing_export_v1_` followed by the billing account's identifier: it is a setting, never written in this repository | [Export tables](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables) |
| Columns used | `project.id`, `cost`, `currency`, `credits` (a list, each with `amount`), `usage_start_time`, `usage_end_time` | [Standard usage cost table](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables) |
| Price of a question | Per byte read: the first 1 TiB of the month is free; each question counts at least 10 MB | [BigQuery pricing](https://cloud.google.com/bigquery/pricing) |
| Whether the table is split by date | Not stated in the documentation. The real table is split by day, by the time the vendor wrote each line, and does not demand a filter on it | Seen on the real table, 15 December 2026 |
| Where the vendor suggests keeping the export | In a project only for it. The console's own project was used, to keep one project less | [Export to BigQuery](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery) |

#### Tested against the vendor (step 1.15)

On 15 December 2026, in Google's OAuth Playground, with an access that had
only `cloud-platform.read-only`: a question (`SELECT 1`) sent to `jobs.query`
in the console's project answered `200`, finished, with zero bytes read and
zero charged. So the connection needs no new scope and no new consent. The
Playground's access was taken back afterwards.

On the same day, some hours after the export was turned on, the table
existed with 1,790 lines: the vendor filled the past first (October and the
first day of November), and the current month had not arrived yet. The
console's question for October and for November answered amounts in BRL, and
the two gross totals added up to the sum of `cost` over the whole table, asked
directly of the vendor. Credits cancelled the cost of each project to within a
few millionths, on the negative side.

Answer to item 6: costs can be read with borrowed access, with a delay of about
a day, if the operator turns the billing export on. Without the export there
is no cost to read.

#### When a month turns (step 1.26)

Seen on 29 December 2026, at the acceptance. For a whole month already
counted, the Costs screen and the vendor's report of costs differed by about
one in a hundred, in the usage, in the credits and in what is left to pay.
One question asked of the export, free, added the month up three ways. By
the time of the usage in UTC, the amounts were the ones of the console, to
the cent. By the time of the usage in the vendor's zone (`America/Los_Angeles`),
they were the ones of the report, to the cent. By the month of the invoice
(`invoice.month`), they were a third pair, close to both. So the data is the
same and the report turns the day, and the month, at midnight in the vendor's
zone. The console now counts a month the same way; the invoice may still
differ, and the screen says so.

Seen the same day, after the change was published: the hosted Costs screen
showed that month with the usage and the credits of the vendor's report, to
the cent, and what is left to pay one cent above the report's subtotal and
equal to its total; the vendor rounds each line before adding.

### Borrowed access to read the cloud

| Fact | Value | Source |
|---|---|---|
| Listing Cloud Run services | The reference lists only the full `cloud-platform` scope | [services.list](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/list) |
| Listing Cloud SQL instances | `cloud-platform` or the SQL administration scopes; no read-only scope listed | [instances.list](https://docs.cloud.google.com/sql/docs/mysql/admin-api/rest/v1/instances/list) |
| Searching projects | Accepts `cloud-platform.read-only` | [projects.search](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/search) |
| An application in "Testing" status | Not subject to verification; the authorization expires seven days after consent when any scope beyond name, e-mail and profile is asked | [Unverified apps](https://support.google.com/cloud/answer/13464323), [OAuth 2.0](https://developers.google.com/identity/protocols/oauth2) |
| An application used only by its owner | Does not require verification | [Unverified apps](https://support.google.com/cloud/answer/13464323) |

#### Tested against the vendor (step 1.13)

On 15 December 2026 the operator borrowed an access with chosen scopes at
Google's OAuth 2.0 Playground and listed each kind in the console's own
project. Nothing was charged. A refusal names the scopes the service accepts.

| Listing | With `cloud-platform.read-only` | Scopes the service accepts |
|---|---|---|
| Cloud Run services | Refused (`ACCESS_TOKEN_SCOPE_INSUFFICIENT`) | `cloud-platform`, `run`, `run.readonly`. With `run.readonly` the list came, complete |
| Cloud SQL instances | Refused | `cloud-platform`, `sqlservice.admin`, `cloudsql`. No read-only one |
| Cloud Scheduler jobs | Refused | `cloud-platform`, `cloud-scheduler`. No read-only one |
| Secret Manager secrets | Refused | `cloud-platform` only |
| Cloud Storage buckets | Accepted | — |
| Artifact Registry repositories | Accepted | — |

Also seen: a Cloud Run service comes with the values of its plain variables
and, for each secret, only the name of the secret and of its version. The
`gcloud` tool refuses to borrow an access without the full `cloud-platform`
scope, so it cannot be used for this test.

Searching projects with the read-only scope was confirmed in the live check
of the step, the same day.

Consequence, agreed with the operator (decision 6): the console asks for the
smallest scope each service accepts, and never for the full `cloud-platform`.
For Cloud SQL and Cloud Scheduler that scope is able to write; there, "read
only" is guaranteed by the console's own code and its tests. The secrets vault
is not listed in delivery 1: the names of the secrets a service uses come with
the service.

#### Seen in the live check of step 1.13

On 15 December 2026, on the hosted console. Nothing was charged and no amount
was shown on any screen.

| Fact | What was seen |
|---|---|
| Class of the four scopes | All four are listed as "sensitive"; none as "restricted" |
| An application in "Testing" that asks for a sensitive scope | Access is blocked ("has not completed the Google verification process") until the account is added as a test user. Asking only for the identity had not needed it |
| After being added as a test user | A warning "Google hasn't verified this app", with "Continue"; then the consent with one box for each scope |
| Where the readings are counted | In the project that owns the OAuth client: each API read has to be turned on there, or the vendor refuses with "has not been used in project ... or it is disabled". Turning an API on showed no amount |
| The API in the project that is read | Also has to be on there: where it is not, that part comes as "turned off" and the rest is read |
| A project whose deletion was asked | Is still listed for 30 days, with the state `DELETE_REQUESTED`; most readings in it are refused, yet its Cloud SQL instances were still listed. The console leaves it out |
| A region the account may not use | Cloud Run refused one region for jobs ("Permission denied on 'locations/...'") and answered the others |

#### Read in the documentation for step 1.13

| Fact | Value | Source |
|---|---|---|
| Taking an access back | `POST https://oauth2.googleapis.com/revoke` with the token; taking back an access also takes back its renewal | [OAuth 2.0 for web server apps](https://developers.google.com/identity/protocols/oauth2/web-server) |
| How long an access lasts | One hour; the renewal is given once (`access_type=offline`) and is not replaced at each use | same |
| What was granted | The answer says which scopes the user granted; the user may grant fewer than asked | same |
| Scopes not declared in the application's "Data access" | The consent shows an "unverified app" warning | [Unverified apps](https://support.google.com/cloud/answer/13464323) |
| Cloud Run: listing services | One region at a time; "-" for every region is not accepted. Regions are listed in version 1 of the API | [services.list](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/list) |
| Cloud SQL: a stopped instance | Its state stays `RUNNABLE`; what tells is `settings.activationPolicy` (`ALWAYS` or `NEVER`). Labels are in `settings.userLabels` | [instances](https://docs.cloud.google.com/sql/docs/mysql/admin-api/rest/v1/instances) |
| Cloud Scheduler: a job | Has no labels. States: `ENABLED`, `PAUSED`, `DISABLED`, `UPDATE_FAILED` | [jobs](https://docs.cloud.google.com/scheduler/docs/reference/rest/v1/projects.locations.jobs) |
| A service that is turned off in a project | Refusal with the reason `SERVICE_DISABLED` | [Errors](https://docs.cloud.google.com/apis/design/errors) |
| Every region at once ("-") for Cloud Run jobs, Cloud Scheduler and Artifact Registry | **Not confirmed** for each one: in the live check at least one accepted it. The representative tries it and, when refused, reads region by region |  — |
| Whether "open or closed" of a service can be read with `run.readonly` | **Not confirmed**; today the representative says "open" only when the service itself says so, and "not read" otherwise | — |

### The sign-in button

| Fact | Value | Source |
|---|---|---|
| The Google "G" | "The button must always include the standard color for the Google G"; its size and color cannot change | [Sign in with Google branding guidelines](https://developers.google.com/identity/branding-guidelines) |
| Text | "Sign in with Google", "Sign up with Google" or "Continue with Google"; translation allowed | same |
| Look | Light: white fill, 1px gray stroke. Dark: near-black fill, gray stroke. Neutral: light gray fill, no stroke | same |

Consequence for the layout: the button in the "Sign in" menu carries the "G"
and follows one of the three looks. The sketch drew it as plain text.

### The sign-in itself (step 1.9)

Read from Google's own description of its doorkeeper, the public discovery
document, on 2026-12-15.

| Fact | Value | Source |
|---|---|---|
| Issuer | `https://accounts.google.com` | [Discovery document](https://accounts.google.com/.well-known/openid-configuration) |
| Signature kind of the identity token | Only `RS256` | Same |
| Code flow with PKCE | `code` is supported; challenge method `S256` is supported | Same |
| Scopes | `openid`, `email`, `profile`; the console asks only `openid` | Same |
| How the secret is sent | In the request body or in the header, both accepted | Same |
| Whether a real sign-in with Google works end to end | **Yes.** On 2026-12-15 the operator signed in on the hosted console: account chooser, consent asking only for the identity, back to the console. An account that is not the allowed one was refused; the allowed one landed on `/console` | Real run, roadmap step 1.31 |
| A "test user" or "access blocked" screen for the operator's own account | None appeared, with the application just created and nothing else set. Whether another account would see one was **not tried** | Same |

## Cloudflare

### Marking and recognizing DNS records

| Fact | Value | Source |
|---|---|---|
| Fields a record carries besides its content | `comment` and `tags`; neither changes the DNS answer | [List DNS records](https://developers.cloudflare.com/api/resources/dns/subresources/records/methods/list/) |
| On the Free plan | Comments yes: one per record, 100 characters, no line breaks. Tags no | [Record attributes](https://developers.cloudflare.com/dns/manage-dns-records/reference/record-attributes/) |
| On paid plans | Comment of 500 characters; up to 20 tags per record | same |
| Listing by comment | Yes: exact, contains, starts with, ends with, present, absent; not case-sensitive | [List DNS records](https://developers.cloudflare.com/api/resources/dns/subresources/records/methods/list/) |
| Other field a tool could write | None: `meta` is set by Cloudflare | same |

Consequence for the DNS family contract (step 1.3): on the Free plan the
comment is the only place to mark a record as managed by the console.

### The access token

| Fact | Value | Source |
|---|---|---|
| Read-only for one zone | Yes: permission "DNS Read" limited to a chosen zone | [Create a token](https://developers.cloudflare.com/fundamentals/api/get-started/create-token/), [Permissions](https://developers.cloudflare.com/fundamentals/api/reference/permissions/) |
| Whether "Zone Read" is also needed | No: listing records accepts "DNS Read" or "DNS Write", and reading the domain's own details (its name) accepts "DNS Read" too. Only finding a domain by its name needs "Zone Read"; the console is given the identifier instead | [List DNS records](https://developers.cloudflare.com/api/resources/dns/subresources/records/methods/list/), [Zone details](https://developers.cloudflare.com/api/resources/zones/methods/get/), [List zones](https://developers.cloudflare.com/api/resources/zones/methods/list/) |
| Asking whether a token counts | `GET /user/tokens/verify` answers `active`, `disabled` or `expired`, and the end date when there is one. It is for tokens of a user; tokens owned by an account have another address | [Verify token](https://developers.cloudflare.com/api/resources/user/subresources/tokens/methods/verify/), [Account owned tokens](https://developers.cloudflare.com/fundamentals/api/get-started/account-owned-tokens/) |
| Listing in pages | 100 records per page by default; the answer says how many pages there are | [List DNS records](https://developers.cloudflare.com/api/resources/dns/subresources/records/methods/list/) |
| A record's caching time | `1` means "automatic" | same |
| Which status answers a token that is not valid | One per route: `401` with code `1000` on the token check, `401` with code `10000` on the records, `403` with code `9109` on the domain's details. The representative reads all three as ended | Asked with a made-up token on 15 Dec 2026 |
| Which status answers a real token that ended or lacks the permission | **Not confirmed**: no page maps them and the live check had no such token. The representative reads `401` as ended and any other `403` as refused | — |
| End date | Optional: none, 7, 30, 90 days, 1 year or custom | [Create a token](https://developers.cloudflare.com/fundamentals/api/get-started/create-token/) |
| Cost of a token | No amount is shown on any screen while one is made; no page states a price | Seen when the token of step 1.14 was made |
| Limit of calls | 1,200 in 5 minutes per token; beyond it every call is blocked for 5 minutes | [API limits](https://developers.cloudflare.com/fundamentals/api/reference/limits/) |

### Seen in the live check of step 1.14

| Fact | Seen |
|---|---|
| Where a token is made | "Create token", "Start from scratch", "Start with a Zone policy"; then "Specific zone", the domain, and under "DNS & Zones" the line "DNS", box "Read". The older names on the documentation page ("Create Custom Token") are not on the screen |
| "DNS Read" alone | Enough for the token check, the domain's name and every record |
| A token with no end | The check answers `active` with no end date |
| A record's text content | Comes inside double quotes, as stored |
| Comments on records made before the console | The previous platform wrote its own comment; it is not the console's mark, so those records are "not managed" |

### The free certificate (item 3 of "To verify during construction")

| Fact | Value | Source |
|---|---|---|
| What Universal SSL covers | The domain itself and first-level subdomains; deeper subdomains "are not covered" | [Universal SSL limitations](https://developers.cloudflare.com/ssl/edge-certificates/universal-ssl/limitations/) |
| When it is presented | Only for records that are proxied | [Enable Universal SSL](https://developers.cloudflare.com/ssl/edge-certificates/universal-ssl/enable-universal-ssl/) |
| Deeper levels | Need a paid certificate | [Advanced certificates](https://developers.cloudflare.com/ssl/edge-certificates/advanced-certificate-manager/) |

Answer to item 3: confirmed. Addresses stay one level under the domain, as
[naming.md](naming.md) already has them.

## GitHub

### Borrowed access to read repositories

| Fact | Value | Source |
|---|---|---|
| OAuth App | No scope reads private repositories without also writing: `repo` is "full access ... including read and write" | [Scopes for OAuth apps](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps) |
| GitHub App | Fine-grained permissions; "Contents: read" and "Metadata: read" are enough to list repositories, read a file, releases and tags | [Permissions required for GitHub Apps](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps) |
| Which repositories a GitHub App sees | Only those it is installed on, chosen by the owner; and only what both the user and the app can reach | [Generating a user access token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app) |
| How long the access lasts | The access token expires after eight hours; the refresh token after six months | [Refreshing user access tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens) |
| Turning the expiry off | Not for apps registered from 5 January 2027 on: they "will only support expiring user access tokens" | [Differences between GitHub Apps and OAuth apps](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/differences-between-github-apps-and-oauth-apps) |
| Cost of registering a GitHub App | **Not confirmed** as a statement; the documentation mentions no price | — |

Consequence for the repository family contract (step 1.3): only a GitHub App
gives access that the vendor itself limits to reading.

### What the connection calls (step 1.12)

Read in the vendor's documentation on 15 December 2026.

| Fact | Value | Source |
|---|---|---|
| Authorizing | The browser goes to `/login/oauth/authorize` with the app's identifier, the return address, a `state` and a PKCE challenge (`S256` only); the return address must equal a "Callback URL" of the app | [Generating a user access token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app) |
| Renewing | A renewal gives a new access and a new renewal; the used one and the old access stop working; an invalid one answers `bad_refresh_token` | [Refreshing user access tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens) |
| Which repositories are seen | `GET /user/installations`, then `GET /user/installations/{id}/repositories`; up to 100 per page; the first needs no permission, the second "Metadata: read" | [Installations](https://docs.github.com/en/rest/apps/installations) |
| Reading a file | `GET /repos/{owner}/{repo}/contents/{path}` with "Contents: read"; whole up to 1 MB; `404` when the file is not there | [Repository contents](https://docs.github.com/en/rest/repos/contents) |
| The point in history | `GET /repos/{owner}/{repo}/commits/heads/{branch}` with the media type `application/vnd.github.sha` answers only the identifier | [Commits](https://docs.github.com/en/rest/commits/commits) |
| Whose access it is | `GET /user` needs no permission | [Users](https://docs.github.com/en/rest/users/users) |
| Taking an access back | `DELETE /applications/{client_id}/token`, with the app's identifier and secret; it revokes that one token and leaves the app installed | [OAuth applications](https://docs.github.com/en/rest/apps/oauth-applications) |
| Version of the API | `2026-03-10`, sent on every call; a version is supported for at least 24 months after the next one | [API versions](https://docs.github.com/en/rest/about-the-rest-api/api-versions) |
| Asked to slow down | `403` or `429`, with `x-ratelimit-remaining: 0` or `retry-after`; 5,000 calls an hour for the operator's account | [Rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api) |
| Registering the app | Webhooks can be turned off; "Only on this account" limits where it is installed; up to 10 callback addresses | [Registering a GitHub App](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/registering-a-github-app) |

Seen in the live check of step 1.12, on 15 December 2026.

| Fact | Value | Source |
|---|---|---|
| Cost of registering the app | No amount was shown on any screen, from the form to the installation | The vendor's own screens |
| The field for the return address | The form calls it "Redirect URI"; the documentation calls it "Callback URL" | The form |
| Where the client secret is made | The app's "Credentials" page, "Client secrets", "New secret" | The app's page |
| Installing without a private key | Works, although the app's page says a private key must be generated first; the console uses no private key | The installation |
| A repository with nothing in it | The call for the newest point answers `409`; the call for the file answers `404`. The service treats both as "no file" | A free test on a new, empty repository |

### Automatic tests

| Fact | Value | Source |
|---|---|---|
| Standard runners in a public repository | Free | [GitHub Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions) |
| Larger runners | Billed even in a public repository | same |
| Cache | 10 GB per repository included; entries unused for 7 days are removed | [Dependency caching](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching) |
| Storage of artifacts in a public repository | **Not confirmed** as free; the workflows of delivery 1 keep no artifacts | — |

### Merging (item 5 of "To verify during construction")

| Fact | Value | Source |
|---|---|---|
| "Rebase and merge" | Commits are added "without commit signature verification": GitHub re-creates them and cannot sign for the author | [About commit signature verification](https://docs.github.com/en/authentication/managing-commit-signature-verification/about-commit-signature-verification) |

Answer to item 5: confirmed.

## Material Design 3 on the web (item 8 of "To verify during construction")

| Library | What it is | State | Source |
|---|---|---|---|
| `@material/web` | Google's own components, as Web Components | Maintenance mode since June 2024: "no current work planned for new features or components". Still released (2.5.0 in July 2026) | [Repository](https://github.com/material-components/material-web), [Roadmap](https://github.com/material-components/material-web/blob/main/docs/roadmap.md) |
| Material UI (MUI) | The best-known React library | Implements Material Design 2. Its Material Design 3 work stopped in March 2024 | [Getting started](https://mui.com/material-ui/getting-started/), [Pull request 41544](https://github.com/mui/material-ui/pull/41544) |
| `@m3e/web`, `@m3e/react` | Community Web Components with React bindings, named after Material 3 Expressive | Active (released December 2026); not affiliated with Google; quality not evaluated | [Repository](https://github.com/matraic/m3e) |
| `actify` | Community React components on Tailwind CSS | Version 0.x; last release October 2025 | npm registry |
| `@material/material-color-utilities` | Google's color algorithms: light and dark schemes from one color | Maintained (0.4.0 in January 2026; commits in December 2026) | [Repository](https://github.com/material-foundation/material-color-utilities) |

Material 3 Expressive on the web: Google's library does not plan it ("new
Expressive features are not planned"), apart from a few experimental pieces in
its `labs` folder. What the Material Design site itself says could not be read
directly: **not confirmed**.

Answer to item 8: no library is at once official, maintained and complete for
Material Design 3 in React, and none brings Expressive officially. The choice
for step 1.7 is made with the operator, among: Google's components in
maintenance mode, a community library, or our own components on Google's color
algorithms.

Choice, made with the operator in step 1.7: **our own components on Google's
color algorithms** (`@material/material-color-utilities`), as decision 53
foresees when no library fits. Light and dark schemes come from one source
color, which is one line of configuration; the base color itself is still not
decided.

## What delivery 2 depends on (roadmap step 2.12)

Read on the vendors' pages on 2026-12-16. A monthly amount marked "our
arithmetic" is the hourly price times 730 hours; no page states it. Region
us-central1.

### The shared database instance (Cloud SQL for PostgreSQL)

| Fact | Value | Source |
|---|---|---|
| Smallest machine | `db-f1-micro`, shared-core, "low-cost test and development instances only"; not covered by the service agreement | [Instance settings](https://docs.cloud.google.com/sql/docs/postgres/instance-settings), [Cloud SQL pricing](https://cloud.google.com/sql/pricing) |
| Price while on, one zone | `db-f1-micro` $0.0105 per hour (about $7.67 per month, our arithmetic); `db-g1-small` $0.035 per hour (about $25.55) | [Cloud SQL pricing](https://cloud.google.com/sql/pricing) |
| Smallest machine that is not shared-core | 1 vCPU and 3.75 GB: about $0.0676 per hour (about $49 per month, our arithmetic) | same |
| While stopped | "Stopping an instance suspends instance charges"; "charges for storage and IP addresses continue to apply" | [Start, stop and restart](https://docs.cloud.google.com/sql/docs/postgres/start-stop-restart-instance) |
| Disk | SSD $0.000232877 per GiB-hour (about $0.17 per GiB per month); HDD about $0.09; the default size is 10 GB. Whether 10 GB is the smallest: **not confirmed** | [Cloud SQL pricing](https://cloud.google.com/sql/pricing), [gcloud sql instances create](https://docs.cloud.google.com/sdk/gcloud/reference/sql/instances/create) |
| A public IPv4 address while the instance is stopped | "IPv4 addresses while idle: $0.01 / 1 hour" (about $7.30 for a whole month stopped, our arithmetic) | [Cloud SQL pricing](https://cloud.google.com/sql/pricing) |
| Backups | $0.000109589 per GiB-hour (about $0.08 per GiB per month); on by default, can be turned off | same, [gcloud sql instances create](https://docs.cloud.google.com/sdk/gcloud/reference/sql/instances/create) |
| Free amount | None that lasts; only a trial instance for 30 days, one per project | [Free trial instance](https://docs.cloud.google.com/sql/docs/postgres/free-trial-instance) |
| Stopping and starting on a schedule | No setting of the instance was found. The vendor's tutorial uses Cloud Scheduler, a message topic and a function that calls the administration API; read again in step 2.5 (below): the schedule may call that API itself | [Scheduling tutorial](https://docs.cloud.google.com/scheduler/docs/start-and-stop-compute-engine-instances-on-a-schedule) |

**What this changes.** With a public address, the smallest instance costs about
$7.67 a month always on and about $7.30 a month always stopped, plus the disk
(about $1.70 for 10 GB) either way: the automatic shutdown of decision 14 saves
close to nothing. It saves only if the instance has no public address. How the
services reach an instance without one, and what that costs, was read at the
start of step 2.5 (below).

### Reaching the shared instance without a public address

Read on the vendor's pages on 2026-12-18, region us-central1. Nothing was
created.

| Fact | Value | Source |
|---|---|---|
| An instance with no public address | "To disable public IP, use the --no-assign-ip flag"; the public address can be removed and enabled again later ("you receive a different IPv4 address"); the private one, "After it's activated, it can't be deactivated" | [Configure private IP](https://docs.cloud.google.com/sql/docs/postgres/configure-private-ip), [Instance settings](https://docs.cloud.google.com/sql/docs/postgres/instance-settings) |
| What the private address costs | "When you create a private services access connection, there are no hourly or data charges for the connection itself"; "There is no charge for static or ephemeral internal IP addresses". The Cloud SQL pricing page lists no line for a private address | [VPC pricing](https://cloud.google.com/vpc/pricing), [Cloud SQL pricing](https://cloud.google.com/sql/pricing) |
| How a service or a job reaches it | Direct VPC egress, to "the same VPC network as your Cloud SQL instance", then "your instance's private IP address and port 5432". "Cost: You only pay for network traffic charges, which scale to zero just like the service itself"; "There is no charge for data transfer to Google Cloud resources in the same region". The subnet "must be /26 or larger"; jobs "that run for more than 1 hour might experience connection breaks" | [Connect from Cloud Run](https://docs.cloud.google.com/sql/docs/postgres/connect-run), [Connecting to a VPC](https://docs.cloud.google.com/run/docs/configuring/connecting-vpc), [Direct VPC egress](https://docs.cloud.google.com/run/docs/configuring/vpc-direct-vpc), [Cloud Run pricing](https://cloud.google.com/run/pricing) |
| From another project: a shared network | "Shared VPC connects projects within the same organization"; Direct VPC egress sends traffic "to a Shared VPC network without a Serverless VPC Access connector"; "You can connect to your instance using a Shared VPC between projects" | [Shared VPC](https://docs.cloud.google.com/vpc/docs/shared-vpc), [Direct VPC egress with Shared VPC](https://docs.cloud.google.com/run/docs/configuring/shared-vpc-direct-vpc), [Private IP](https://docs.cloud.google.com/sql/docs/postgres/private-ip) |
| From another project: peering two networks | Does not reach the instance: "because VPC Network Peering isn't transitive, a private connection isn't available to peered VPC networks" | [Private services access](https://docs.cloud.google.com/vpc/docs/private-services-access) |
| From another project: Private Service Connect | One endpoint "in each VPC network that needs to connect"; "Private Service Connect endpoint (forwarding rule) $0.01 / 1 hour" (about $7.30 a month each, our arithmetic) and $0.01 per GiB: the price of the idle public address, once per project | [About Private Service Connect](https://docs.cloud.google.com/sql/docs/postgres/about-private-service-connect), [VPC pricing](https://cloud.google.com/vpc/pricing) |
| The older connector (Serverless VPC Access) | At least 2 machines, always on, that "don't scale down": about $12.23 a month with the default `e2-micro` (our arithmetic) | [VPC connectors](https://docs.cloud.google.com/run/docs/configuring/vpc-connectors), [Compute pricing](https://cloud.google.com/products/compute/pricing/general-purpose) |
| The built-in connection of Cloud Run (`/cloudsql`) | Described under "Public IP (default)": "Make sure that the instance has a public IP address". "For private IP paths, your application connects directly ... without using the Cloud SQL Auth Proxy" | [Connect from Cloud Run](https://docs.cloud.google.com/sql/docs/postgres/connect-run), [Quickstart](https://docs.cloud.google.com/sql/docs/postgres/connect-instance-cloud-run) |
| Signing in to the database with the service's identity | "can only be performed over an SSL connection"; the automatic form "requires the use of a Cloud SQL connector" (there is one for Go) | [IAM authentication](https://docs.cloud.google.com/sql/docs/postgres/iam-authentication) |

**What this changes.** One way has no fixed cost: a private address in a
network of the shared platform's box, shared with each environment's box
(Shared VPC), reached by Direct VPC egress. With it a stopped instance costs
only its disk. Every other way costs, per month, as much as the public address
or more.

What the shared network asks, read on 2026-12-18:

| Fact | Value | Source |
|---|---|---|
| Who may share a network between boxes | "Shared VPC Admins have the Compute Shared VPC Admin (compute.xpnAdmin) and Project IAM Admin (resourcemanager.projectIamAdmin) roles for the organization or one or more folders". The grant is made by an organization administrator, at the organization or at a folder, never at a box. The owner role does not carry the two permissions that share (`compute.organizations.enableXpnHost`, `enableXpnResource`): the role has to be given explicitly | [Shared VPC](https://docs.cloud.google.com/vpc/docs/shared-vpc), [Provisioning Shared VPC](https://docs.cloud.google.com/vpc/docs/provisioning-shared-vpc), [Compute roles](https://docs.cloud.google.com/iam/docs/roles-permissions/compute) |
| The calls | `projects.enableXpnHost` on the box that holds the network; `projects.enableXpnResource` there, naming each box that uses it; `getXpnResources` lists them. "A service project can only attach to one host project". "The Compute Engine API must be enabled" in both | [Provisioning Shared VPC](https://docs.cloud.google.com/vpc/docs/provisioning-shared-vpc) |
| A lock on the box that holds the network | "a special lock—called a lien—is placed upon it", removed when the box no longer shares: it matters when the platform is removed | same |
| What a service or job of another box needs | The Cloud Run service agent of that box needs "Compute Network User (roles/compute.networkUser) on the Shared VPC host project", or the viewer role there and the user role on the subnet alone. The agent "is automatically created when you deploy or execute a Cloud Run resource in your project", so it may not exist yet | [Direct VPC egress with Shared VPC](https://docs.cloud.google.com/run/docs/configuring/shared-vpc-direct-vpc) |
| The subnet | The region of the service "must match the region of your subnet"; "/26 or larger"; addresses are taken "in blocks of 16", about twice the number of running instances, kept "for up to 20 minutes" after scaling down; a job's task keeps one for its run "plus 7 minutes". "You might experience connection establishment delays of a minute or more on instance startup". A subnet in use cannot be deleted for "1-2 hours" after its last user leaves | same, [Direct VPC egress](https://docs.cloud.google.com/run/docs/configuring/vpc-direct-vpc) |
| The private address of the instance | Two steps in the box that holds the network: set a range aside (`globalAddresses.insert`, purpose `VPC_PEERING`), then one connection (`services.connections.create` of Service Networking). "The minimum size for such blocks is 256 addresses (prefix length /24)"; Service Networking and Compute Engine have to be switched on in that box. On a shared network the private address is given at creation: "You can't assign a private IP address for an existing Cloud SQL instance in a Shared VPC network" | [Configure private services access](https://docs.cloud.google.com/sql/docs/postgres/configure-private-services-access), [About private services access](https://docs.cloud.google.com/sql/docs/postgres/about-private-services-access) |
| Creating the instance | `settings.ipConfiguration` with `ipv4Enabled: false`, `privateNetwork` and `allocatedIpRange`; `sslMode: ENCRYPTED_ONLY` refuses a connection that is not encrypted. "Connections to a Cloud SQL instance using a private IP address are automatically authorized for RFC 1918 address ranges" | [instances](https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/instances), same |
| What the vendor recommends | "Private Service Connect is recommended over private services access"; private services access stays supported. It is not followed here because each endpoint has an hourly price | [Private IP](https://docs.cloud.google.com/sql/docs/postgres/private-ip) |
| Access for the calls | Networks, subnets, ranges and sharing accept `compute`; the connection and switching a service on accept `service.management`; the instance `sqlservice.admin`; a box `cloudplatformprojects`; who pays and the spending alert `cloud-billing`. For a bucket the method page lists none; the scopes page lists `devstorage.read_write` and `devstorage.full_control` | The reference page of each method |

**How AWS would fit**, read on its pages the same day: the owner account
"shares one or more subnets with other accounts (participants) that belong to
the same organization"; a database "has a private IP address for traffic
inside the VPC" and the public one is an option. The same shape. Prices were
not on the pages read.

What the automatic shutdown, the copies and the spending alert ask, read on
2026-12-18:

| Fact | Value | Source |
|---|---|---|
| A schedule that stops the instance with nothing in between | A Cloud Scheduler job may call the vendor's own interface: "Cloud Scheduler accepts OAuth tokens only for target URLs hosted on *.googleapis.com". Its target accepts `PATCH`, a body and "Content-Type ... application/json". The stop is `PATCH .../instances/<name>` with `{"settings": {"activationPolicy": "NEVER"}}`. No page of the vendor shows the two together; its tutorial puts a topic and a function between them | [HTTP target authentication](https://docs.cloud.google.com/scheduler/docs/http-target-auth), [Jobs](https://docs.cloud.google.com/scheduler/docs/reference/rest/v1/projects.locations.jobs), [Start, stop and restart](https://docs.cloud.google.com/sql/docs/postgres/start-stop-restart-instance), [Tutorial](https://docs.cloud.google.com/scheduler/docs/start-and-stop-sql-server-instances-on-a-schedule) |
| Who the schedule acts as | A service account "within the same project as the job"; who creates the job needs `iam.serviceAccounts.actAs` on it. The narrowest ready-made role that changes an instance is Cloud SQL Editor; "you can define your own custom roles" | same, [Cloud SQL roles](https://docs.cloud.google.com/sql/docs/postgres/iam-roles) |
| The schedule itself | "$0.10/job/31 days", not per run; "Each Google billing account gets 3 jobs per month free"; five cron fields and a `timeZone` "from the tz database"; no labels, a `description` of at most 500 characters; scope `cloud-scheduler`; no App Engine app needed for this kind of target | [Cloud Scheduler pricing](https://cloud.google.com/scheduler/pricing), [Jobs](https://docs.cloud.google.com/scheduler/docs/reference/rest/v1/projects.locations.jobs), [Setup](https://docs.cloud.google.com/scheduler/docs/setup) |
| While the instance is stopped | It "does not respond to application connections, until you start it again"; automatic backups are taken "while your instance is running"; a maintenance update is skipped and applied at the next start. The vendor itself stops an instance "nearly out of storage capacity" | [Start, stop and restart](https://docs.cloud.google.com/sql/docs/postgres/start-stop-restart-instance), [Backups](https://docs.cloud.google.com/sql/docs/postgres/backup-recovery/backups), [Maintenance](https://docs.cloud.google.com/sql/docs/postgres/maintenance) |
| The instance's own backups | Daily; "The default value for the number of retained backups is 7 but you can change it to any value in the range of 1 to 365" | [Instance settings](https://docs.cloud.google.com/sql/docs/postgres/instance-settings) |
| Copies sent to a bucket | "Cloud SQL does not provide a way to automate exports"; the call is `instances.export`, and it needs the instance running. The serverless kind "costs extra" ($0.01 per GiB of the disk) | [Import and export](https://docs.cloud.google.com/sql/docs/postgres/import-export), [Cloud SQL pricing](https://cloud.google.com/sql/pricing) |
| The bucket | A rule deletes by age: `lifecycle.rule` with action `Delete` and condition `age` in days. Always free: "5 GB-months of regional storage (US regions only)", us-central1 included | [Buckets](https://docs.cloud.google.com/storage/docs/json_api/v1/buckets), [Free features](https://docs.cloud.google.com/free/docs/free-cloud-features) |
| The spending alert | A budget may count "usage from only this set of projects". It "doesn't automatically cap ... usage or spending". Creating one by the interface asks `billing.budgets.create` on the billing account (Billing Account Costs Manager or Administrator) | [Budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets), [budgets.create](https://docs.cloud.google.com/billing/docs/reference/budget/rest/v1/billingAccounts.budgets/create) |

Not confirmed on the pages read: what the vendor answers when an instance
already stopped is asked to stop again; how long a stop and a start take;
that a new instance has its backups on by default; that a budget is free.

Not confirmed on the pages read: whether the line "IPv4 addresses while idle"
of the price list charges only a public address (the private one is IPv4 too;
the page does not say); whether one subnet serves services of several boxes
(the page says only "place multiple resources on the same subnet"); whether
jobs with Direct VPC egress are past the preview stage (an example still
carries `launch-stage: BETA`); that the smallest machine (`db-f1-micro`)
accepts a private address (no page says yes or no); that a network, a subnet
and the range set aside for the vendor are free (no price line exists, and no
sentence says so); what sharing a network asks of the operator's account in
the organization; whether an instance on a shared network stops and starts as
any other.

### Seen live (step 2.5)

On 18 December 2026 the operator created the shared platform from the
console, after seeing the cost, then stopped the instance and turned it on.

| Asked | Seen |
|---|---|
| Whether the operator may share a network | `testIamPermissions` on the organization answers with the reading access: no, then yes about a minute after the role was given |
| The role, given by hand | Compute Shared VPC Admin (`roles/compute.xpnAdmin`) at the organization, by one `gcloud organizations add-iam-policy-binding`, was enough: the owner of the organization already administers the roles of a box |
| The first start | Stopped at its first step: "Cloud Billing API has not been used in project ... or it is disabled". A call made with the operator's access is counted in the box of the OAuth client, the console's own, whichever box it changes; the APIs were switched on there ([hosting.md](hosting.md)) and "Continue" went on |
| The creating calls | Each one, written from the reference and from memory, was accepted at the first try |
| The smallest machine with no public address | `db-f1-micro` was created with a private address only, and read back so |
| The budget | Accepted an amount with no currency |
| How long each step took | Box 7 s; services 1 min 1 s; network 20 s; reach of the databases 1 min 3 s; sharing 5 s; instance 9 min 20 s; shutdown schedule 27 s; bucket 5 s; alert 5 s. The whole task: 16 min 52 s |
| Stop | 32 s for the task, 20 s of it the vendor's. Stopped, the vendor says `RUNNABLE` with activation policy `NEVER` |
| Turn on | 28 s for the task, 19 s of it the vendor's; an instance on a shared network stops and starts as any other |
| Reading the networks of a box | Refused with the reading access: "Request had insufficient authentication scopes". `networks.list` accepts `compute.readonly`, `compute` and `cloud-platform`, not `cloud-platform.read-only` ([networks.list](https://docs.cloud.google.com/compute/docs/reference/rest/v1/networks/list)); the connection asks for `compute.readonly` since |

The first automatic shutdown was seen on 19 December 2026: the instance, left
on the day before, was found stopped after 22:00 of São Paulo, the schedule
read "Last result: succeeded", and the screen showed the cost of the month so
far.

Not seen yet: the first bill (whether a private address is charged while the
instance is stopped); what the vendor answers when a stopped instance is
asked to stop again.

### Scheduled jobs, test revisions and the notebook

| Fact | Value | Source |
|---|---|---|
| Cloud Scheduler | $0.10 per job per 31 days, however often it runs; 3 jobs free per billing account, not per project; "A paused job is counted as a job" | [Cloud Scheduler pricing](https://cloud.google.com/scheduler/pricing) |
| A Cloud Run job that is not running | Billed only "for the entire lifetime of any instance started, with a minimum of 1 minute" | [Cloud Run pricing](https://cloud.google.com/run/pricing) |
| Free per month for Cloud Run jobs | 240,000 vCPU-seconds and 450,000 GiB-seconds, added up across the billing account | same |
| A revision that receives no visits | Not charged with zero minimum instances, which is the default | same, [Minimum instances](https://docs.cloud.google.com/run/docs/configuring/min-instances) |
| The trap | With minimum instances set on the revision, "all tagged revisions are started and then kept active, even when there are no incoming requests"; set at the service level they are not | [Minimum instances](https://docs.cloud.google.com/run/docs/configuring/min-instances), [Rollouts and traffic](https://docs.cloud.google.com/run/docs/rollouts-rollbacks-traffic-migration) |
| Cloud Storage | Standard about $0.020 per GiB per month, Nearline about $0.010; free always: 5 GB of Standard, 5,000 writes and 50,000 reads a month, in us-central1, us-east1 and us-west1 together | [Cloud Storage pricing](https://cloud.google.com/storage/pricing) |
| Deleting objects after 30 days by a rule | Appears as free; read from a flattened table, so **partly confirmed**. Nearline charges a deletion before 30 days | same, [Lifecycle](https://docs.cloud.google.com/storage/docs/lifecycle) |
| Budgets and alerts | "free to use"; a budget can cover one project; an alert "doesn't automatically cap" the spending | [Cloud Billing pricing](https://cloud.google.com/billing/v1/pricing), [Budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets) |
| Firestore, free per project | 1 GiB stored; 50,000 reads, 20,000 writes and 20,000 deletes a day; "exactly one free database per project"; the database has to be created. Automatic expiry of documents, backups and point-in-time recovery are outside the free amount | [Firestore pricing](https://cloud.google.com/firestore/pricing), [Firestore quotas](https://docs.cloud.google.com/firestore/quotas) |
| Cloud Run job name | 49 characters or less, unique per region and project | [Deploying](https://docs.cloud.google.com/run/docs/deploying) |
| Allowed characters of a service or job name | **Not confirmed** again: the sentence "only lowercase characters, digits, and hyphens" is on the page of services.create, but about another field. Settled by the first free creation of step 2.7; the console already keeps to those characters | [services.create](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/create) |

Items 4 and 7 of "To verify during construction": item 4 holds with zero
minimum instances. Item 7 holds for the job itself and fails for its
schedule: each Cloud Scheduler job past the third of the billing account costs
$0.10 a month, running or not.

The notebook (decision 8) fits the free amount either as the default Firestore
database of the console's own project or as files in a Standard bucket there;
no page says so, it is our reading of the amounts above. The choice is made in
step 2.3.

### Hosting a static site at its own address

| Way | What the vendor says | Fixed cost | Source |
|---|---|---|---|
| Cloud Storage bucket with a load balancer | "Cloud Storage doesn't support custom domains with HTTPS on its own" | About $18 a month | [Hosting a static website](https://docs.cloud.google.com/storage/docs/hosting-static-website), [Network pricing](https://cloud.google.com/vpc/network-pricing) |
| Bucket named after the address, behind Cloudflare | Documented as HTTP only; the bucket needs the proof of ownership of the domain; Cloudflare in front is **not confirmed** by Google | None | [Static website over HTTP](https://docs.cloud.google.com/storage/docs/hosting-static-website-http), [Domain verification](https://docs.cloud.google.com/storage/docs/domain-name-verification) |
| Firebase Hosting | 10 GB stored free; transfer free up to 10 GB a month on one page and 360 MB a day on another; at most 36 sites per project; the project has to be added to Firebase | None within the free amounts | [Usage and pricing](https://firebase.google.com/docs/hosting/usage-quotas-pricing), [Multiple sites](https://firebase.google.com/docs/hosting/multisites) |
| A small Cloud Run service that serves the files | Fits the free amount of Cloud Run; a bucket can be mounted as a folder (second generation). The address still needs a Worker in front, as the console's own | None within the free amounts | [Cloud Run pricing](https://cloud.google.com/run/pricing), [Cloud Storage volume mounts](https://docs.cloud.google.com/run/docs/configuring/services/cloud-storage-volume-mounts) |
| Cloudflare Workers static assets | "Requests to static assets are free and unlimited"; 20,000 files of up to 25 MiB per version; 100 Workers per account on the Free plan; the address and its certificate are made by Cloudflare | None | [Static assets billing](https://developers.cloudflare.com/workers/static-assets/billing-and-limitations/), [Workers limits](https://developers.cloudflare.com/workers/platform/limits/), [Custom Domains](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) |
| Cloudflare Pages | 500 builds a month, 20,000 files, 100 projects per account, 100 addresses per project; files can be sent without a repository connection | None | [Pages limits](https://developers.cloudflare.com/pages/platform/limits/), [Direct Upload](https://developers.cloudflare.com/pages/get-started/direct-upload/) |

The choice is the operator's and is made in step 2.4, with the write contracts:
on Cloudflare the files of a site live outside the project's cloud.

### The smallest access that writes

**GitHub** (a GitHub App acting for the operator, on a personal account):

| To do | Permission | Source |
|---|---|---|
| Create a repository, empty or from a template | "Repository creation" (write), narrower than "Administration"; a template also needs "Contents" (read) | [Repositories](https://docs.github.com/en/rest/repos/repos) |
| Write files | "Contents" (write); files under `.github/workflows` also need "Workflows" | [Permissions required for GitHub Apps](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps), [Choosing permissions](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app) |
| Open a pull request | "Pull requests" (write) | same |
| Variables and secrets of a repository | "Variables" (write), "Secrets" (write) | same |
| Branch protection, rulesets, creating an environment | "Administration" (write); "Environments" covers only an environment's variables and secrets | same |
| A permission added to the app later | The owner approves it; until then the old ones stay | [Modifying a registration](https://docs.github.com/en/apps/maintaining-github-apps/modifying-a-github-app-registration) |
| Whether the app reaches a repository it has just created when it is not installed on all repositories | **Not confirmed**, and not shown by step 2.6: both apps are installed on all repositories, and with that the app reached the repository it had just created (seen live). The console does not depend on the other case | — |

**Google Cloud** (scopes each method accepts, from its reference page):

| To do | Narrowest scope |
|---|---|
| Create a project, set its labels and its access policy | `cloudplatformprojects` |
| Tie a project to the billing account | `cloud-billing` |
| Switch a service on in a project | `service.management` |
| Cloud SQL: instance, database, user | `sqlservice.admin` |
| Cloud Scheduler job | `cloud-scheduler` |
| Cloud Run service and job, Artifact Registry repository, Secret Manager secret | `cloud-platform` only |
| Cloud Storage bucket | **Not confirmed** on the reference page; `devstorage.read_write` by the discovery document |

Creating anything on Cloud Run needs `cloud-platform`, the full access: there
is no smaller one. What the console can do is ask for it only when a task
needs it. A later, wider request keeps the scopes already granted
([Web server applications](https://developers.google.com/identity/protocols/oauth2/web-server)).
One scope cannot be given back alone: "Revocation removes all OAuth 2.0 scopes
previously granted", so lowering an access means ending it and connecting
again with the read scopes.

**Cloudflare** (one more token, or a wider one, made by the operator):

| To do | Permission | Source |
|---|---|---|
| Create, change and delete DNS records of one zone | Zone, "DNS Write" ("Edit" on the dashboard), limited to that zone | [Create a DNS record](https://developers.cloudflare.com/api/resources/dns/subresources/records/methods/create), [Create tokens via API](https://developers.cloudflare.com/fundamentals/api/how-to/create-via-api/) |
| Limits on a token | Addresses it may come from; an expiry date | [Restrict tokens](https://developers.cloudflare.com/fundamentals/api/how-to/restrict-tokens/) |
| A Worker route in a zone | Zone, "Workers Routes Write" | [Create a route](https://developers.cloudflare.com/api/resources/workers/subresources/routes/methods/create) |
| Publish a Worker | Account, "Workers Scripts Write"; the smallest set that works is **not confirmed** | [Token templates](https://developers.cloudflare.com/fundamentals/api/reference/template/) |
| Publish a Pages site | Account, "Cloudflare Pages", "Edit" | [Direct Upload in CI](https://developers.cloudflare.com/pages/how-to/use-direct-upload-with-continuous-integration/) |

## What the write contracts depend on (roadmap step 2.4)

Read on the vendors' pages on 2026-12-16, by a helper; each line names the
page it came from.

### Cloudflare: the door by program

| Fact | Value | Source |
|---|---|---|
| Access application | Created, changed and deleted by API; its addresses go in `destinations`; up to 50 addresses per application | [Applications](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/applications/methods/create/), [Account limits](https://developers.cloudflare.com/cloudflare-one/account-limits/) |
| Reusable policy | Created, changed and deleted by API, with a rule per e-mail; "reuse policies across multiple applications"; it must be taken off every application before it is deleted | [Policies](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/policies/methods/create/), [Policy management](https://developers.cloudflare.com/cloudflare-one/access-controls/policies/policy-management/) |
| Permission for policies | "Access: Policies Write", or "Access: Apps and Policies Write" | same |
| Permission for applications | **Not confirmed**: the application pages list none. "Access: Apps and Policies Write" exists for an account and for a zone | [Permissions](https://developers.cloudflare.com/fundamentals/api/reference/permissions/) |
| Users and seats | Listed by API, with the seat of each; a seat is freed by API: "Removes a user from a Zero Trust seat when both `access_seat` and `gateway_seat` are set to false". Permission "Access: Users Write" | [Users](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/users/methods/list/), [Seats](https://developers.cloudflare.com/api/resources/zero_trust/subresources/seats/methods/edit/) |
| When a seat is taken and freed | A user takes a seat at the first sign-in and keeps it until removed; "If a user is removed but authenticates later, they will consume a seat again"; inactive users are not removed by default, and an automatic removal after one month to one year can be switched on | [Seat management](https://developers.cloudflare.com/cloudflare-one/team-and-resources/users/seat-management/) |
| Tags of an application | "up to 25 custom tags", each "up to 35 alphanumeric characters"; a tag is created first, then given. Whether tags are in the Free plan: **not confirmed** | [Tags](https://developers.cloudflare.com/learning-paths/clientless-access/customize-ux/tags/) |
| Worker | Uploaded and deleted by API; a custom domain is attached and detached by API ("Attaches a domain that routes traffic to a Worker"). Permission "Workers Scripts Write", of the account | [Scripts](https://developers.cloudflare.com/api/resources/workers/subresources/scripts/methods/update/), [Domains](https://developers.cloudflare.com/api/resources/workers/subresources/domains/methods/update/) |
| Tags of a Worker | The upload takes `tags`, "List of strings to use as tags for this Worker". Their limits and reading them back: **not confirmed** | same |
| One Worker, many addresses | "You can add multiple Custom Domains"; "Custom Domains do not support wildcard DNS records" | [Custom Domains](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) |
| Limits | 100 Workers per account on the Free plan; 100 custom domains per zone; 500 applications and 500 reusable policies, not split by plan | [Workers limits](https://developers.cloudflare.com/workers/platform/limits/), [Account limits](https://developers.cloudflare.com/cloudflare-one/account-limits/) |
| What a detached custom domain leaves | Its certificate is not removed by itself; the DNS record goes too (seen in step 3.5) | [Custom Domains](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) |

Seen live when the test of step 2.1 was cleaned: removing the one test user
left the user list empty, although the page above says the record stays as
inactive.


Read again on 19 December 2026, before part D of step 2.7 was built:

| Fact | What the page says | Source |
|---|---|---|
| Uploading a Worker | Multipart form with a JSON `metadata` part: `main_module`, `compatibility_date`, `bindings` (`{"type": "plain_text", "name", "text"}`) and `tags`; a module part is `application/javascript+module`. Accepted with "Workers Scripts Write". The page marks this call as deprecated in favour of a newer upload interface, and still documents it | [Scripts](https://developers.cloudflare.com/api/resources/workers/subresources/scripts/methods/update/), [Upload metadata](https://developers.cloudflare.com/workers/configuration/multipart-upload-metadata/) |
| Attaching an address to a Worker | `PUT /accounts/{account}/workers/domains` with `hostname`, `service`, `zone_id`. Accepted with "Workers Scripts Write"; no permission of the zone is named. "Cloudflare will create DNS records and issue necessary certificates on your behalf"; an address held by another Worker answers 409 unless `override_existing_origin` is sent | [Domains](https://developers.cloudflare.com/api/resources/workers/subresources/domains/methods/update/), [Custom Domains](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) |
| Detaching it | Accepted with "Workers Scripts Write". "the associated Advanced Certificate is not automatically deleted"; what happens to the DNS record is not stated; seen in step 3.5, it goes too | same |
| Access application by program | `POST /accounts/{account}/access/apps` with `type: "self_hosted"`, `name`, `destinations` (`{"type": "public", "uri"}`), `session_duration` (default `24h`), `policies` (`{"id", "precedence"}`), `tags`; the answer carries `id` and `aud`. The guide asks for "Access: Apps and Policies Write". The call that makes a policy inside one application is deprecated: a reusable policy is made first and named by its id | [Applications](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/applications/methods/create/), [Self-hosted application](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/self-hosted-public-app/) |
| A rule for one e-mail | `{"email": {"email": "..."}}` in `include`, with `decision: "allow"` | same |
| Tags of applications | `POST /accounts/{account}/access/tags` with `name`; accepted with "Access: Apps and Policies Write" | [Tags](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/tags/methods/create/) |
| Changing a token | The permissions of a token are edited at the vendor without changing its value | Stated from memory; to see when a permission is added |

So the second token starts with two permissions of the account, "Workers
Scripts Write" and "Access: Apps and Policies Write", plus the reading of the
Zero Trust organization (for the team's sign-in domain, which Google trusts).
"Access: Users Write" waits for the guest lists of step 2.9. Not stated by any
page, to see at the first free creation: whether attaching an address needs a
permission of the zone after all; the limits of the tags of a Worker; whether
an application takes a tag that was not made first.

Seen live on the test project on 19 December 2026, at the first "Initialize
again" with an address and a first guest (15 steps, 37 seconds, no cost):

| What | Seen |
|---|---|
| The first token's reading of the domain names the account; the reading of the organization answers where the guests sign in | The step that closes the address ended |
| An application takes the tag made a moment before, with no policy; a reusable policy with one e-mail is made and attached to it | The steps that close the address and put the guest on the list ended |
| A provider with the team's sign-in address as issuer and the application's audience as its one allowed audience is accepted with no condition | The step that lets the guest list in ended |
| The upload of the Worker, the switching off of its vendor-given address and the attaching of the address are accepted with "Workers Scripts Write" alone: no permission of the zone was needed | The step that opens the door ended |
| Cloudflare made the DNS record and the certificate by itself | The address answered over HTTPS within the minute |
| From outside, with no session and with a forged token, the address sends to the vendor's sign-in page | `302` both times |
| The guest named at the start signs in with a code sent by e-mail and sees the page of the service | The operator did it |
| Google's token exchange takes the guest's token, whose `aud` is a list | The page of the closed service came through the door |
| The service's own address still refuses whoever comes from outside | `403` |

Seen live on the same day, on the screens, after the console learned to read
its doors:

| What | Seen |
|---|---|
| The list of Workers returns their tags: the door is known as the console's own | Yes |
| Domain: the record the vendor made for the address shows as managed, with its project and its environment, and the header counts it | 1 managed of 19 |
| Domain: the record of the console's own address, a Worker made by hand, stays not managed | Yes |
| Environment: the address is a link in the header and the first row of "Whole environment", fine, with its door and "Closed" | Yes |
| Overview: the address is a link on the card of the environment that has a door, and plain text on one that is not in the cloud | Yes |

Not seen: a second "Initialize again" on an address that is there; someone
who is not on the list asking for a code; a second guest; the end of the 24
hours of a session; the screens of the address on a phone.

### Google Cloud: what carries a label and what does not

| Fact | Value | Source |
|---|---|---|
| Workload identity pool and provider | Created and deleted with the scope `iam`, narrower than the full access. No labels; each has a description. The identifier has 4 to 32 characters | [Pools](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.locations.workloadIdentityPools/create), [Providers](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.locations.workloadIdentityPools.providers) |
| A deleted pool or provider | "You can undelete a pool for 30 days"; until then "you cannot reuse its name" | [Manage pools and providers](https://docs.cloud.google.com/iam/docs/manage-workload-identity-pools-providers) |
| How many pools per project | **Not confirmed** | — |
| Service account | Created and deleted with the scope `iam`. No labels: only a display name and a description of up to 256 bytes. The identifier has 6 to 30 characters. Removed for good 30 days after deletion; the same name can be made again and is "a separate identity" | [Service accounts](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.serviceAccounts), [Delete and undelete](https://docs.cloud.google.com/iam/docs/service-accounts-delete-undelete) |
| Who may call a Cloud Run service | Set only with `cloud-platform` | [setIamPolicy](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/setIamPolicy) |
| Labels | Cloud Run services and jobs take them. Up to 64 per resource; keys of 1 to 63 characters, values up to 63; lowercase letters, digits and dashes are accepted everywhere | [Labels overview](https://docs.cloud.google.com/resource-manager/docs/labels-overview), [Projects](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects) |
| Cloud Scheduler job | No labels; the only free text is `description` | [Jobs](https://docs.cloud.google.com/scheduler/docs/reference/rest/v1/projects.locations.jobs) |
| A service that only serves files | Two documented ways: a ready-made base with Nginx ("The Static runtime only serves static files"), deployed with a `beta` command; or the public `nginx` image with a bucket mounted, where "each file read by Cloud Run translates to a Cloud Storage API call" and the mount "can slightly increase" the cold start | [Static runtime](https://docs.cloud.google.com/docs/buildpacks/static), [Cloud Storage volume mounts](https://docs.cloud.google.com/run/docs/configuring/services/cloud-storage-volume-mounts) |

Chosen in step 2.8 (decision 61): an image of our own with the files inside,
handed out by a small server.

### GitHub: creating a repository

A GitHub App acting for the operator can create a repository for them
(`POST /user/repos`) with "Repository creation" (write), and from a template
with that and "Contents" (read)
([Repositories](https://docs.github.com/en/rest/repos/repos)).

## Raising and lowering an access (roadmap step 2.14)

Read on the vendors' pages on 2026-12-17, by a helper; each line names the
page it came from.

### GitHub

| Fact | Value | Source |
|---|---|---|
| What a user access token of a GitHub App may do | "A GitHub App user access token only has permissions that both the user and the app have". Nothing is chosen when authorizing: the `scope` parameter "does not control permissions for the user access token" | [Generating a user access token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app) |
| A token with less than the app has | `POST /applications/{client_id}/token/scoped`: "Use a non-scoped user access token to create a repository-scoped and/or permission-scoped user access token", each permission `read` or `write`. How long the scoped token lasts, and whether the first one stays valid: **not confirmed** | [Apps](https://docs.github.com/en/rest/apps/apps) |
| A permission added to the app | For repository permissions, "each account where the app is installed will need to approve the new permissions"; "Updated permissions won't take effect on an installation or user authorization until the new permissions are approved". A permission removed takes effect at once. Whether a token already lent gains the new permission after the approval: **not confirmed** | [Modifying a registration](https://docs.github.com/en/apps/maintaining-github-apps/modifying-a-github-app-registration) |
| Taking back one token, or everything | `DELETE /applications/{client_id}/token` ends "a single token"; `DELETE /applications/{client_id}/grant` "will also delete all OAuth tokens associated with the application for the user" | [OAuth applications](https://docs.github.com/en/rest/apps/oauth-applications) |
| A repository the app creates | "If the app creates any repositories, the app will automatically be granted access to those repositories as well". The page does not say with which kind of token: a free test settles it | [Installing your own GitHub App](https://docs.github.com/en/apps/using-github-apps/installing-your-own-github-app) |
| One person authorizing two apps | Not said in a sentence; the settings page lists "the GitHub Apps that have access to your account". **Seen live** in step 2.14: one account authorized both apps and both accesses worked at once | [Reviewing authorizations](https://docs.github.com/en/apps/using-github-apps/reviewing-and-revoking-authorization-of-github-apps) |

### Google Cloud

| Fact | Value | Source |
|---|---|---|
| Asking for more later | With `include_granted_scopes=true`, "the new access token will also cover any scopes to which the user previously granted the application access" | [Web server applications](https://developers.google.com/identity/protocols/oauth2/web-server) |
| Asking for less later | Whether a new authorization that asks for fewer scopes, without that parameter, gives a token limited to them: not said on the page. **Seen live** in step 2.14, after everything was given back: the vendor's page asked only for the reading accesses. The `scope` field of the answer was not read apart, so that the token holds nothing more rests on the revocation before it | same |
| Giving back | "Revocation removes all OAuth 2.0 scopes previously granted to a project, invalidating any issued access or refresh tokens". No way to give back one scope was found | same |
| The consent screen | Without `prompt`, "the user will be prompted only the first time your project requests access"; with `prompt=consent` it shows every time | same, and [OpenID Connect](https://developers.google.com/identity/openid-connect/openid-connect) |
| Renewals | "a limit of 100 refresh tokens per Google Account per OAuth 2.0 client ID"; past it the oldest stops working without warning | [OAuth 2.0](https://developers.google.com/identity/protocols/oauth2) |

### Seen live

On the hosted console on 17 December 2026; the checks are in
[hosting.md](hosting.md), "Raising and lowering".

| Fact | Value |
|---|---|
| What the second GitHub App's access reports | `actions_variables: write`, `contents: write`, `metadata: read`, `pull_requests: write`, `repository_creation: write`, `secrets: write`, `workflows: write` |
| Renaming a GitHub App | The connection made before the new name kept working |
| Google's consent for more | Asked on its own page, one line for full access to Google Cloud; the application is in testing, so the "not verified" notice shows first |
| Google's consent after giving everything back | The reading accesses are asked again, each with a box that comes unticked |

### Cloudflare

| Fact | Value | Source |
|---|---|---|
| Whether a token works | `GET /user/tokens/verify`, with the token itself: `status` (active, disabled or expired), `expires_on`, `not_before`. It does not say what the token may do | [Verify token](https://developers.cloudflare.com/api/resources/user/subresources/tokens/methods/verify/) |
| What a token may do | Only `GET /user/tokens/{token_id}`, which needs "API Tokens Read": a common token cannot read its own permissions | [Token details](https://developers.cloudflare.com/api/resources/user/subresources/tokens/methods/get/) |
| An end date | `not_before` and `expires_on` are set when the token is made; "By default, tokens do not expire" | [Create tokens via API](https://developers.cloudflare.com/fundamentals/api/how-to/create-via-api/), [Restrict tokens](https://developers.cloudflare.com/fundamentals/api/how-to/restrict-tokens/) |
| Tokens made by program | Possible only with a token that can make tokens, which "can create tokens with access to any of a user's resources". The console does not hold one | same |

## A task that goes on with the tab closed (roadmap step 2.3)

Read on the vendors' pages on 2026-12-17, by a helper; each line names the
page it came from.

| Fact | Value | Source |
|---|---|---|
| Work after the answer, in a service charged by request | "when the Cloud Run service finishes handling a request, the instance's access to CPU will be disabled or severely limited"; "an idle instance can be shut down at any time". Work left running after the answer is not kept | [Tips](https://docs.cloud.google.com/run/docs/tips/general), [Container contract](https://docs.cloud.google.com/run/docs/container-contract) |
| A service charged by instance | "billed for the entire lifetime" of an instance, idle time included; "An instance will never stay idle for more than 15 minutes after processing a request"; only "short-lived background tasks" are promised | [Pricing](https://cloud.google.com/run/pricing), [Billing settings](https://docs.cloud.google.com/run/docs/configuring/billing-settings) |
| How long one request may last | "set by default to 5 minutes (300 seconds) and can be extended up to 60 minutes" | [Request timeout](https://docs.cloud.google.com/run/docs/configuring/request-timeout) |
| Cloud Tasks, price | The first 1,000,000 operations a month are free, then $0.40 per million; "A billable operation is an API call or push delivery attempt". Whether a queue alone costs: **not confirmed**, the page prices only operations | [Cloud Tasks pricing](https://cloud.google.com/tasks/pricing) |
| Cloud Tasks calling a closed service | With an identity token; "to access a handler on Cloud Run, grant the Cloud Run Invoker role" | [HTTP target tasks](https://docs.cloud.google.com/tasks/docs/creating-http-target-tasks) |
| Cloud Tasks, limits | A call may wait for its answer between 15 seconds and 30 minutes; a task holds up to 1 MiB and may be set up to 30 days ahead; anything but a 2xx answer "will be retried"; the body is readable only with `cloudtasks.tasks.fullView` | [Tasks](https://docs.cloud.google.com/tasks/docs/reference/rest/v2/projects.locations.queues.tasks), [Quotas](https://docs.cloud.google.com/tasks/docs/quotas) |
| A Cloud Run job started by the service | Possible, with values for that run; they are literal values in the run's description, so no access goes that way | [Execute jobs](https://docs.cloud.google.com/run/docs/execute/jobs) |
| Firestore, expiry by a rule | "TTL delete operations count towards your document delete costs", with no free amount: the notebook is cleaned with ordinary deletes | [TTL](https://docs.cloud.google.com/firestore/docs/ttl) |
| Firestore, which database is free | The pricing page says named databases do not qualify; the quotas page says the first one created does. The default database is used, which both accept | [Pricing](https://cloud.google.com/firestore/pricing), [Quotas](https://docs.cloud.google.com/firestore/quotas) |
| Firestore, access | `roles/datastore.user` for the service's account | [IAM](https://docs.cloud.google.com/firestore/docs/security/iam) |
| How long a lent access lasts | Google: "User access tokens automatically expire after one hour". GitHub: "The user access token expires after eight hours, and the refresh token expires after six months" | [Token types](https://docs.cloud.google.com/docs/authentication/token-types), [Refreshing user access tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens) |

### Seen live

On 2026-12-17, while setting up the notebook and the queue (the commands and
the check are in [hosting.md](hosting.md), "The notebook and the queue").

| Fact | Value |
|---|---|
| Which database is free | The default database, created in `us-central1` without naming an edition, answered `databaseEdition: STANDARD` and `freeTier: true` |
| The free amounts, read again | Firestore: 1 GiB stored, 50,000 reads, 20,000 writes and 20,000 deletes a day, "exactly one free database per project". Cloud Tasks: the first 1,000,000 operations free, the table says "per 1 month / account" |
| A queue or a database that is idle | Still **not confirmed** in words: both pages price only use (operations; reads, writes, deletes, storage) and name no fixed charge. To be read on the Costs screen after a month |
| Whether the free million of Cloud Tasks is per billing account or per project | **Not confirmed**: the page says only "account" |
| The queue calling the service through the domain | Worked: the calls passed Cloudflare and the Worker with no change there |
| A permission on one queue only | `gcloud tasks queues add-iam-policy-binding` accepted `roles/cloudtasks.enqueuer` for the service's account, and creating calls worked with it alone |
| Firestore refusing a write over a newer one | Not seen live: no two calls worked on a step together. The code still takes 400, 409 and 412 with `FAILED_PRECONDITION` or `ABORTED` as "changed" |
| Erasing a collection | `gcloud firestore bulk-delete --collection-ids=tasks` asked first and then erased it |

## Closing a project address with a guest list (roadmap step 2.1)

Tested live on 2026-12-16 with one small closed service, one test Worker and
one Access application, all removed afterwards (step 2.15). It cost nothing.

### The way that worked

```
guest -> Cloudflare Access (the list) -> Worker -> Cloud Run service that requires authentication
```

1. Access stops the request before the Worker runs and sends the visitor to
   the team's sign-in page. A guest on the list comes back with a signed
   token, which the Worker receives in the `Cf-Access-Jwt-Assertion` header.
2. The Worker hands that token to Google (Security Token Service), which
   checks its signature, issuer and audience, and gives back a short-lived
   federated token.
3. With it the Worker asks for an ID token of a service account whose only
   role is invoker of that one service, and forwards the request with the ID
   token in `X-Serverless-Authorization`.

No key and no secret is stored anywhere: the Worker holds only names and
addresses. The Worker does not check the guest token itself; Google does.

### What the test showed

| Tried | Result |
|---|---|
| Creating a service-account key for the Worker | Refused: `constraints/iam.disableServiceAccountKeyCreation` is on by default in the organization. This is what led to the keyless way |
| The team domain publishes `/.well-known/openid-configuration` with `issuer` and `jwks_uri` | Yes, although the Cloudflare documentation does not mention it. Google reads the signing keys by itself, so their rotation every 6 weeks needs no action |
| Creating the workload identity pool and an OIDC provider with the team domain as issuer and the application's AUD tag as allowed audience | Accepted |
| Granting `roles/iam.workloadIdentityUser` on the service account to the pool (`principalSet://…/workloadIdentityPools/POOL/*`) | Accepted: the default domain restriction of the organization did not block it |
| Guest on the list, signing in with a one-time code by e-mail | Reached the closed service |
| Signing in with an account that is not on the list | "That account does not have access"; the Worker was not reached |
| The address with no sign-in | Redirect to the sign-in page; the Worker was not reached |
| The service's own `run.app` address, directly | 403 |
| The Worker's `workers.dev` address with a made-up token | Refused by Google ("Unable to parse the ID Token") |
| Processor time of the Worker on the request that did the whole exchange | 3 ms, against the 10 ms of the Free plan. The request took 1.7 s in all, with the two calls to Google and the service waking up; the next ones reused the ID token kept in memory |

### Facts behind it

| Fact | Value | Source |
|---|---|---|
| Zero Trust Free plan | $0, up to 50 users, a payment method is asked at activation | Seen on the plan page and the order summary |
| Who counts toward the 50 | Guests of project addresses. The console is not behind Access | By the design: only project addresses get a guest list |
| Guest token | Signed with RS256; `iss` is the team domain, `aud` the application's AUD tag, `sub` the user's ID | [Application token](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/application-token/) |
| Signing keys | Public at `/cdn-cgi/access/certs`; rotated every 6 weeks, the previous key valid 7 more days | [Validate JWTs](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/validating-json/) |
| Session length | 24 hours by default | [Session management](https://developers.cloudflare.com/cloudflare-one/access-controls/access-settings/session-management/) |
| Tokens Google accepts | RS256 or ES256; `exp` at most 24 hours after `iat`. A session longer than 24 hours would break the exchange | [Workload Identity Federation with other providers](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-other-providers) |
| Cloud Run and federated identities | No direct access; the federated identity impersonates a service account | [Supported services](https://docs.cloud.google.com/iam/docs/federated-identity-supported-services) |
| ID token for a service | `generateIdToken` with the service address as audience; needs `iam.serviceAccounts.getOpenIdToken`, which Workload Identity User holds | [Service-to-service](https://docs.cloud.google.com/run/docs/authenticating/service-to-service), [generateIdToken](https://docs.cloud.google.com/iam/docs/reference/credentials/rest/v1/projects.serviceAccounts/generateIdToken) |
| Cost at Google | Identity and Access Management is free of charge. Limits: 6,000 exchanges and 60,000 credential generations per project per minute | [IAM pricing](https://cloud.google.com/iam/pricing), [IAM quotas](https://docs.cloud.google.com/iam/quotas) |
| The key-creation rule | Blocks only user-managed keys; it does not touch federation | [Restricting service accounts](https://docs.cloud.google.com/resource-manager/docs/organization-policy/restricting-service-accounts) |

### Seen on the way

- A new account offers two sign-in methods: the Cloudflare account and the
  one-time code by e-mail. Guests use the code; signing in with Google is a
  choice for later.
- The sign-in page kept showing the team's first, automatic name after the
  team was renamed. The address and the tokens use the new name.
- The Workers list has a switch that puts one Access policy in front of every
  Worker of the account. It was left off: the console's own Worker is in that
  account.

### The other ways, kept as reserve

| Way | State |
|---|---|
| Access in front of the Worker, service open at `run.app` | Works by the same test, without steps 2 and 3. Leaves the `run.app` address open to whoever knows it |
| A service-account key in the Worker | Barred by the organization's default rule; lifting it was not considered |
| Google's own sign-in (IAP) directly on the service | Not tested. Its behaviour behind a Worker is not documented |

## Creating a project from scratch (roadmap step 2.6)

Read on 17 December 2026, on the vendor's pages, for the task of the wizard.

| Fact | What the page says | Source |
|---|---|---|
| Creating a repository in the operator's account | `POST /user/repos` takes `name`, `description`, `private`, `has_issues`, `has_projects`, `has_wiki`, `auto_init`, `allow_squash_merge`, `allow_merge_commit`, `allow_rebase_merge` and `delete_branch_on_merge`; it answers 201, and 422 when it is not valid. It takes no topics | [Repositories](https://docs.github.com/en/rest/repos/repos) |
| Writing one file | `PUT /repos/{owner}/{repo}/contents/{path}` takes `message` and `content` (Base64); `branch` defaults to the repository's default branch; the author defaults to the authenticated user; it answers 201 for a new file. Each call is one point of history | [Repository contents](https://docs.github.com/en/rest/repos/contents) |
| Calls of that address at the same time | "the concurrent requests will conflict and you will receive errors. You must use these endpoints serially instead": the console writes one file after the other | same |
| Writing the first file of a repository with nothing in it | **Not said on the page.** The console does it this way because the other way, building the point of history piece by piece, is known from memory to refuse an empty repository; the first project created by the wizard shows whether it works | — |
| Topics | Setting them is another call, which asks for "Administration"; the app does not have it, so the task refuses a project file with extra topics and sets none. The schema speaks of topics "the console always sets": none is set in delivery 2 | [Permissions required for GitHub Apps](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps), from memory; settled with the main line's protection |
| Creating in an organization | Another address (`POST /orgs/{org}/repos`), not built: the task creates only in the account that lent the access, and says so otherwise | — |

### Seen live

On 2026-12-17, on the hosted console: the operator created a test project by
the wizard, private, with one service and one environment, at no cost.

| Fact | Value |
|---|---|
| Writing the first file of a repository with nothing in it | Worked: `PUT /contents/{path}` wrote the project file to a repository created with `auto_init` off, and the README after it |
| The app reaching the repository it had just created | Worked at once, with both apps installed on all repositories: the writing app wrote to it and the reading app read the project back in the same task |
| The whole task | Four steps done in 11 seconds, most of it the wait between one step and the next; each step by itself took under a second |
| Raising the access for the task | The vendor asked for the authorization of the writing app again, since the access had been given back before; the browser came back to the wizard and the task started by itself |
| Giving the access back | After the task ended the Connections screen said "0 can write now" and GitHub was at reading. That the token was ended at the vendor was not read apart |
| What the Overview shows | The project under "Test projects", its file valid, its environment as not in the cloud and one line under "Needs attention" saying so |
| Not seen live | A public repository and its own yes; a name that is taken; a task that stops and continues with the access raised again; the wizard on a narrow window and in the dark theme; a project with a database, a job or a static site |

Two things were found on the way and corrected the same day: a short name
that did not follow the rule left "Next" off without a word, and what was
typed came back after leaving the wizard. Two are left: the steps of a task
show their own time and not the wait between them, and the sentence about the
access raised for a task stays in the present after the task ended.

## The automation of a project (roadmap step 2.8)

Read on 18 December 2026, on the vendors' pages.

| Fact | What the page says | Source |
|---|---|---|
| A private repository calling a reusable workflow of a public one | Allowed: "The called workflow is stored in a public repository, and your organization allows you to use public reusable workflows". The page speaks of an organization; for a personal account nothing is said | [Reusing workflow configurations](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations) |
| Which point of history | "the {ref} can be a SHA, a release tag, or a branch name"; "Using the commit SHA is the safest option for stability and security"; "a tag can be moved or deleted if a bad actor gains access to the repository storing the action" | [Workflow syntax](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax), [Secure use](https://docs.github.com/en/actions/reference/security/secure-use) |
| Limits of a called workflow | Ten levels; 50 called from one file; its `GITHUB_TOKEN` permissions "can only be the same or more restrictive"; the `env` of the caller is not passed | first source |
| `secrets: inherit` | "across repositories within the same organization, or across organizations within the same enterprise"; a personal account is not named. Not used | second source |
| Tests in a private repository, free plan | "$12 USD" of use included a month, "expressed as a monetary amount, not a fixed number of minutes"; a standard Linux runner is 0.006 US dollars a minute, so about 2,000 minutes (our arithmetic). "If your account does not have a valid payment method on file, usage is blocked once you consume the included compute usage" | [GitHub Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions), [Runner pricing](https://docs.github.com/en/billing/reference/actions-runner-pricing) |
| Requiring a check before a merge | Protected branches and rulesets are "available in public repositories with GitHub Free", and in private ones only from GitHub Pro: in a private repository on the free plan the tests cannot block | [About protected branches](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches), [About rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets) |
| The actions used | `actions/checkout` and `actions/setup-go` are at v7 (tags read from the repositories); `go-version-file` takes `go.mod`; the cache is on unless turned off | [checkout](https://github.com/actions/checkout), [setup-go](https://github.com/actions/setup-go) |
| A devcontainer feature of our own | Distributed from an image registry; "By default, GHCR packages are marked as private. To stay within the free tier, Features need to be marked as public", by hand, once per feature, and "you cannot make it private again". A feature by a local path must sit under `.devcontainer/` of the same repository. Public packages are free | [Features distribution](https://containers.dev/implementors/features-distribution/), [Author a feature](https://containers.dev/guide/author-a-feature), [Packages billing](https://docs.github.com/en/billing/concepts/product-billing/github-packages) |
| Building in the cloud from the source, with no Dockerfile | Uses Cloud Build, with "2,500 free build-minutes per month" per billing account. Not used: the image is built by the tests and, later, by the publication, in the runner | [Deploying from source](https://docs.cloud.google.com/run/docs/deploying-source-code), [Cloud Build pricing](https://cloud.google.com/build/pricing) |

Read on 18 December 2026, for the proposal by pull request:

| Fact | What the page says | Source |
|---|---|---|
| Files in one point of history | "Create a tree" takes `base_tree` ("an existing Git tree object which will be used as the base for the new tree") and, per file, `path`, `mode`, `type` and either `sha` or `content`: "GitHub will write this blob out and use that SHA for this entry"; entries "will overwrite items from `base_tree` with the same `path`". "Create a commit" takes `message`, `tree` and `parents`. Both answer 201 | [Git trees](https://docs.github.com/en/rest/git/trees), [Git commits](https://docs.github.com/en/rest/git/commits) |
| A branch | "Create a reference" takes `ref` ("the fully qualified reference (ie: `refs/heads/master`)") and `sha`, and answers 201. "Update a reference" takes `sha` and `force`: "Leaving this out or setting it to `false` will make sure you're not overwriting work" | [Git references](https://docs.github.com/en/rest/git/refs) |
| Branches by the start of their name | "List matching references": "If the `:ref` doesn't exist in the repository, but existing refs start with `:ref`, they will be returned as an array" | same |
| A pull request | "Create a pull request" takes `title`, `head`, `base` and `body`, answers 201 with `number` and `html_url`; 422 is "Validation failed". "List pull requests" filters by `head` "in the format of `user:ref-name`" and by `state` | [Pulls](https://docs.github.com/en/rest/pulls/pulls) |
| Every file of a point of history | From memory, not read this time: `GET /git/trees/{sha}?recursive=1` lists every path with the identifier of its content, and says `truncated` when the list is cut short | [Git trees](https://docs.github.com/en/rest/git/trees) |
| The development container | From memory, not read this time: the image `mcr.microsoft.com/devcontainers/base:ubuntu` and the feature `ghcr.io/devcontainers/features/go:1` with a `version` option. Nothing checks it: the tests do not build the development container | [Dev container features](https://containers.dev/features) |

Seen live on 18 December 2026, on the hosted console, with the test project
the wizard had created the day before (a private repository of a personal
account, on the free plan, with one service in Go), at no cost:

| Fact | What was seen |
|---|---|
| The reading | The app that reads, with "Contents" and "Metadata" at reading, listed every file of the main line and the branches of the proposals. Before the proposal the three pieces showed "Missing" |
| The proposal | The task ended in five steps and 11 seconds: a branch named after the task, one point of history with the six files that had been shown (107 lines), and the pull request, opened in the name of the operator "with" the app that writes. The vendor asked the operator to authorize that app again, as when creating the project |
| The permissions of the app that writes | Enough as registered (decision 59): the branch, the tree with a file under `.github/workflows`, the commit and the pull request were all accepted |
| A private repository of a personal account calling the pieces of this public repository | It works: the two checks of the pull request, the component and the last job, ran and passed |
| The point of history written by the app | The vendor marks it "Unverified": it is not signed. Nothing depends on it |
| While the proposal waited | The Project screen said when it was proposed, linked the pull request and offered only "See the task" |
| After the operator merged, at the vendor | Read again, the tests showed "Up to date" with the point of the common pieces, the other pieces "Present", and no action |

Not seen live: tests that are behind and the update proposed; a project with
a job or a static site; a proposal on a repository that changed between the
screen and the task; the development container being built; a task of the
wizard writing the automation of a new project; a narrow window and the dark
theme on the hosted console.

## What "Initialize environment" depends on (roadmap step 2.7)

Read on the vendors' pages on 18 December 2026, by two helpers; each line
names the page it came from. Nothing was created.

### Where a box sits

| Fact | What the page says | Source |
|---|---|---|
| The parent of a box | "A reference to a parent Resource. eg., organizations/123 or folders/876"; creating one asks `resourcemanager.projects.create` (Project Creator). That the role has to be held on the folder itself is not said | [projects](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects), [Creating projects](https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects) |
| A shared network across folders | "Linked projects can be in the same or different folders, but if they are in different folders the admin must have Shared VPC Admin rights to both folders"; the role given at the organization holds "for all folders in the organization" | [Shared VPC](https://docs.cloud.google.com/vpc/docs/shared-vpc) |
| Moving a box later | Possible, with Project Mover on where it leaves and where it goes. What it does to a shared network already attached is not said | [Moving projects](https://docs.cloud.google.com/resource-manager/docs/moving-projects-folders) |

What a folder per project (decision 63) asks, read the same day:

| Fact | What the page says | Source |
|---|---|---|
| Creating a folder | `folders.create` with a parent and a display name; it answers with an operation to follow. Scopes `cloud-platform` and the narrower `cloudplatformfolders`. At most 6 creations a minute | [folders.create](https://docs.cloud.google.com/resource-manager/reference/rest/v3/folders/create), [Limits](https://docs.cloud.google.com/resource-manager/docs/limits) |
| Who may | "To create folders, you must have the Folder Admin or Folder Creator role at the parent level". The administrator of the organization does not: "this role does not include the permission to perform other actions, such as creating folders or projects". The grant is one `gcloud organizations add-iam-policy-binding`, as for sharing a network | [Creating folders](https://docs.cloud.google.com/resource-manager/docs/creating-managing-folders), [Creating an organization](https://docs.cloud.google.com/resource-manager/docs/creating-managing-organization) |
| What the creator gets | "when a person creates a folder, that person is automatically granted the Folder Editor role", which deletes it; another sentence of the same page adds Folder Admin | [Folder access control](https://docs.cloud.google.com/resource-manager/docs/access-control-folders) |
| Creating a box inside | Project Creator, which everyone of the domain has at the organization by default, and which a folder inherits | same, [Default access](https://docs.cloud.google.com/resource-manager/docs/default-access-control) |
| The name | Unique among the folders of the same parent; letters, digits, spaces, hyphens and underscores, up to 30 characters; the guide says at least 3, which is the shortest project name | [folders](https://docs.cloud.google.com/resource-manager/reference/rest/v3/folders) |
| The mark | "Labels apply to projects only. Folders and organization resources don't support labels". A folder has no description. Tags exist, are free, ask one more role, and giving them at creation is in preview. So a folder is recognized by its name and its parent, and by the labelled boxes inside it | [Labels](https://docs.cloud.google.com/resource-manager/docs/creating-managing-labels), [folders](https://docs.cloud.google.com/resource-manager/reference/rest/v3/folders) |
| Finding one | `folders.list` by parent is "strongly consistent" and accepts the reading scope `cloud-platform.read-only`; `folders.search` is "eventually consistent" | [folders.list](https://docs.cloud.google.com/resource-manager/reference/rest/v3/folders/list), [folders.search](https://docs.cloud.google.com/resource-manager/reference/rest/v3/folders/search) |
| Removing one | Only when it holds no folder or box "in the ACTIVE state"; it stays 30 days marked for deletion and may be brought back. Folder Editor or Folder Admin | [folders.delete](https://docs.cloud.google.com/resource-manager/reference/rest/v3/folders/delete), [Managing folders](https://docs.cloud.google.com/resource-manager/docs/manage-folders) |
| Limits and price | 300 folders under one parent; "All use of the Cloud Resource Manager API ... free of charge" | [Limits](https://docs.cloud.google.com/resource-manager/docs/limits), [Pricing](https://cloud.google.com/resource-manager/pricing) |

Seen live on 18 December 2026, when the operator removed the four folders
the previous project left: `gcloud resource-manager folders delete` answered
at once with the folder in `DELETE_REQUESTED`; a folder whose only children
were folders already marked for deletion was accepted as empty; the creator
of the folders could delete them with no role given for it.

Not said on the pages: whether the name of a folder marked for deletion is
free at once; whether `testIamPermissions` on the organization answers for
`resourcemanager.folders.create`. Both are settled by the first folder.

### The version put to run by the project's automation, with no key

| Fact | What the page says | Source |
|---|---|---|
| Who signs the token of a workflow | Issuer `https://token.actions.githubusercontent.com`; Google's side is a workload identity pool with one provider, as the door's (step 2.1) | [Deployment pipelines](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines), [OIDC reference](https://docs.github.com/en/actions/reference/security/oidc) |
| Which repository is let in | A condition on the provider is required. Names can be taken by someone else: "use the numeric *_id fields instead, which are unique and can't be reused" (`repository_id`, `repository_owner_id`). In a called workflow these describe the caller, the project's repository | same, [Security considerations](https://github.com/google-github-actions/auth/blob/main/docs/SECURITY_CONSIDERATIONS.md) |
| The subject of the token | Repositories created, renamed or transferred after 15 July 2026 carry the owner's and the repository's numbers in it (`repo:octo-org@123456/octo-repo@456789:ref:refs/heads/main`); older ones keep the names. A condition written on the old form would not match | [OIDC reference](https://docs.github.com/en/actions/reference/security/oidc) |
| Which workflow is let in | `job_workflow_ref` is "the ref path to the reusable workflow", and "job_workflow_sha" its commit; GitHub says Google Cloud supports conditions on it. Google's page says only "any of the claims" | [OIDC with reusable workflows](https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-with-reusable-workflows) |
| Where the permission to ask for a token goes | "For reusable workflows outside your enterprise or organization, set the permissions setting for id-token to write explicitly at the caller workflow or job level"; the called workflow can only lower what it receives. A private repository may call a public reusable workflow | [OIDC reference](https://docs.github.com/en/actions/reference/security/oidc), [Reusing workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations) |
| Acting directly, or as a service account | "Cloud Run doesn't support Workload Identity Federation direct resource access. To allow access, use service account impersonation." Artifact Registry has "No known limitations", but every documented way to log Docker in uses an access token, which asks for a service account. So the workflow acts as a service account of the environment's box; no key exists | [Supported services](https://docs.cloud.google.com/iam/docs/federated-identity-supported-services), [auth](https://github.com/google-github-actions/auth) |
| What that account needs | Workload Identity User for the pool on it; Artifact Registry Writer on the one repository; on each service or job, Cloud Run Developer; Artifact Registry Reader on the repository; Service Account User on the identity the service runs as. Roles "can be granted ... on individual Cloud Run resources" | [Pushing and pulling](https://docs.cloud.google.com/artifact-registry/docs/docker/pushing-and-pulling), [Cloud Run roles](https://docs.cloud.google.com/run/docs/reference/iam/roles), [Create jobs](https://docs.cloud.google.com/run/docs/create-jobs) |
| Who pulls the image | The vendor's own Cloud Run agent of the box, which has the role by default; an identity made for the service needs none for a registry of the same box. The agent "might not exist yet" before the first service | [Cloud Run roles](https://docs.cloud.google.com/run/docs/reference/iam/roles), [Deploying](https://docs.cloud.google.com/run/docs/deploying) |
| A service before the project has an image | The vendor's own sample is the example of its pages: `us-docker.pkg.dev/cloudrun/container/hello` for a service, `.../job` for a job. No page promises it stays there | [Deploying](https://docs.cloud.google.com/run/docs/deploying), [Create jobs](https://docs.cloud.google.com/run/docs/create-jobs) |
| Name of a service | "49 characters or less", "must begin with letter, and cannot end with hyphen". The allowed characters are still not said | same, [services.create](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/create) |
| Price | "All use of Identity and Access Management API is free of charge". Image registry: 0.5 GiB free, then $0.10 a GiB a month, counted over the whole billing account, not per box. A rule may keep only the newest versions; whether the rule costs is not said | [IAM pricing](https://cloud.google.com/iam/pricing), [Artifact Registry pricing](https://cloud.google.com/artifact-registry/pricing), [Cleanup policies](https://docs.cloud.google.com/artifact-registry/docs/repositories/cleanup-policy) |

Read again on 18 December 2026, before part C was built:

| Fact | What the page says | Source |
|---|---|---|
| Creating the pool and the provider | `POST .../locations/global/workloadIdentityPools?workloadIdentityPoolId=` and `.../providers?workloadIdentityPoolProviderId=`; identifiers of 4 to 32 characters of `[a-z0-9-]`, `gcp-` reserved; both answer an operation. A provider of a vendor with many customers, such as GitHub, "requires" a condition | [Pools](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.locations.workloadIdentityPools/create), [Providers](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.locations.workloadIdentityPools.providers) |
| A pool or provider that was removed | Kept about 30 days as `DELETED`; "You cannot reuse the ID of a soft-deleted pool until it is permanently deleted". It can be restored | same |
| Who comes through a pool | `principalSet://iam.googleapis.com/projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/POOL_ID/attribute.NAME/VALUE`: "You must use the project number, not the project ID" | [Deployment pipelines](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines) |
| Services of the vendor to switch on | IAM, Service Account Credentials (`iamcredentials.googleapis.com`) and Security Token Service (`sts.googleapis.com`) | same |
| Reading who may do what on one thing | A service account: `POST ...:getIamPolicy`. An image repository and a Cloud Run service: `GET ...:getIamPolicy`. "The request body must be empty" in the three. Writing is `POST ...:setIamPolicy` with the whole policy | [Service accounts](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.serviceAccounts/getIamPolicy), [Repositories](https://docs.cloud.google.com/artifact-registry/docs/reference/rest/v1/projects.locations.repositories/getIamPolicy), [Services](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/getIamPolicy) |
| What the workflows of a private repository cost | A personal account on the free plan has an included amount each month, said in money, not in minutes: 12 US dollars of compute, which at 0.006 a minute of the standard Linux runner is about 2,000 minutes (our arithmetic), and 500 MB of artifacts. "If your account does not have a valid payment method on file, usage is blocked once you consume the included compute usage"; with one, a budget limits the spending. Standard runners in public repositories are free | [Billing of GitHub Actions](https://docs.github.com/en/billing/concepts/product-billing/github-actions) |
| Asking GitHub for the token inside a job | The address and the bearer to ask with are given to actions, not shown to be in a plain step: the page's own example reads them in an action first. The official action of Google does the whole exchange, so the piece uses it, pinned by its commit | [OIDC in cloud providers](https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-in-cloud-providers), [auth](https://github.com/google-github-actions/auth) |
| Logging Docker in | User `oauth2accesstoken`, the access token as password, at `https://LOCATION-docker.pkg.dev`; the token is "valid for 60 minutes" at most | [Authentication](https://docs.cloud.google.com/artifact-registry/docs/docker/authentication) |
| Changing the version of a service | `PATCH https://run.googleapis.com/v2/{service.name}` with the service in the body; it answers an operation. The fields the vendor fills are marked "Output only" | [services.patch](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/patch) |


Seen live on the test project on 19 December 2026, at the first run of part C:

- "Initialize again" on an environment already in the cloud used the same box
  and created only what was missing: done in 39 s, at the first try and at no
  cost. Switching on the two new services took 6 s, the trust 15 s, the
  publisher account with its four roles 6 s; every step that found its
  resource there took under a second.
- Giving a role to an account made a moment before was accepted at once.
- The automation screen showed the tests piece as "Behind" and the publication
  as "Missing"; the proposal was opened in 12 s.
- Merged, the publication ran green at the first try in 1 min 50 s: so a
  service read, changed only in its image and sent back whole is accepted, and
  the roles named above are enough to publish and put a version to run.
- The Environment screen then showed the service running the merged commit as
  its version, and a request from outside to the service's own address still
  got 403.

### The database of an environment in the shared instance

| Fact | What the page says | Source |
|---|---|---|
| Creating the database and its user | `databases.insert` takes a name and no owner; `users.insert` takes a name, a password and `databaseRoles`. A built-in user "is granted the cloudsqlsuperuser role automatically" (it may create roles and databases), unless roles are named at creation, and those "must exist in the database". Keeping a user to one database is done by statements inside the database, not by the interface | [databases](https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/databases), [users](https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/users), [Users](https://docs.cloud.google.com/sql/docs/postgres/create-manage-users) |
| A user with no password | The identity a service runs as may be the database user (`CLOUD_IAM_SERVICE_ACCOUNT`, with the flag `cloudsql.iam_authentication` on the instance); it "is granted no privileges on any databases, by default". Signing in is done by the vendor's connector inside the program, or by passing a one-hour token as the password, always encrypted | [IAM authentication](https://docs.cloud.google.com/sql/docs/postgres/iam-authentication), [IAM users](https://docs.cloud.google.com/sql/docs/postgres/add-manage-iam-users) |
| A service of another box reaching the instance | The Cloud Run agent of that box needs Compute Network User on the box of the network (or on the subnet); the subnet is the network's own, in the region of the service; the service names it in `vpcAccess.networkInterfaces`, and only private addresses go that way by default. "Network costs scale to zero just like the service itself" | [Shared VPC with Direct VPC egress](https://docs.cloud.google.com/run/docs/configuring/shared-vpc-direct-vpc), [VpcAccess](https://docs.cloud.google.com/run/docs/reference/rest/v2/VpcAccess), [Direct VPC egress](https://docs.cloud.google.com/run/docs/configuring/vpc-direct-vpc) |
| A secret | Carries labels. Free each month, over the whole billing account: 6 active versions and 10,000 readings; then about $0.06 a version a month | [Secret Manager pricing](https://cloud.google.com/secret-manager/pricing), [secrets](https://docs.cloud.google.com/secret-manager/docs/reference/rest/v1/projects.secrets) |

### The box of an environment: registry, identity and service (part B)

Read on 18 December 2026. Nothing here was tested against the vendor yet.

| Question | What the vendor says | Source |
|---|---|---|
| Creating a service | `services.create` of the Cloud Run Admin API v2, with the name in `serviceId` (fewer than 50 characters); it answers with an operation. Labels in the namespaces `run.googleapis.com`, `cloud.googleapis.com`, `serving.knative.dev` and `autoscaling.knative.dev` are rejected | [services.create](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/create), [Service](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services) |
| When a service is ready | "Once reconciliation is over (and this field is false) ... This state can be found in `terminalCondition.state`": ready is `reconciling` false and the state `CONDITION_SUCCEEDED` | same |
| Labels and the bill | "Cloud Billing and Cloud Logging only receive labels that are specified in the spec.template.metadata.labels attribute": the labels go on the service and on its template | [Labels](https://docs.cloud.google.com/run/docs/configuring/services/labels) |
| Closed by default | "Cloud Run enforces this check by default"; a service is public only if the check is turned off or the invoker role is given to `allUsers`. Owners and editors of the box can call it too | [Managing access](https://docs.cloud.google.com/run/docs/securing/managing-access) |
| Who a service runs as | Without one named, "the project's default service account", which the vendor recommends not using, and which may not exist: the troubleshooting page has the error for "the default Compute Engine service account doesn't exist in the project". So each service is given an identity of its own | [Service identity](https://docs.cloud.google.com/run/docs/securing/service-identity), [Troubleshooting](https://docs.cloud.google.com/run/docs/troubleshooting) |
| Attaching an identity | Asks `iam.serviceAccounts.actAs` on it; the owner of the box has it | [Service identity](https://docs.cloud.google.com/run/docs/configuring/services/service-identity), [IAM permissions](https://docs.cloud.google.com/iam/docs/roles-permissions/iam) |
| Creating an identity | `serviceAccounts.create`; the name has 6 to 30 characters, the description up to 256 bytes. "You might need to wait for 60 seconds or more before you use the service account": a call that fails right after is made again. Free; how many a box may hold "varies depending on the project" | [Create service accounts](https://docs.cloud.google.com/iam/docs/service-accounts-create), [IAM quotas](https://docs.cloud.google.com/iam/quotas), [IAM pricing](https://cloud.google.com/iam/pricing) |
| The placeholder | `us-docker.pkg.dev/cloudrun/container/hello` is the image the vendor's own pages deploy as an example | [Deploying](https://docs.cloud.google.com/run/docs/deploying) |
| Creating a registry | `repositories.create` with `repositoryId`, the format `DOCKER` and labels; it answers with an operation. Only the scope `cloud-platform`. Empty, it costs nothing: storage is free up to 0.5 GiB, counted across the whole billing account | [repositories.create](https://docs.cloud.google.com/artifact-registry/docs/reference/rest/v1/projects.locations.repositories/create), [Pricing](https://cloud.google.com/artifact-registry/pricing) |
| The boxes inside a folder | `projects.list` by parent "provides a strongly consistent view"; only active boxes come unless asked otherwise; it accepts the reading scope | [projects.list](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/list) |
| Asking whether the account may | `organizations.testIamPermissions`: "There are no permissions required for making this API call" | [testIamPermissions](https://docs.cloud.google.com/resource-manager/reference/rest/v3/organizations/testIamPermissions) |
| How many boxes | "The number of projects any user or service account can create is limited"; no number is published, and boxes waiting to be erased count | [Creating projects](https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects) |

Not confirmed on the pages read, settled by the first creation: the characters
and the length a registry name accepts; whether `testIamPermissions` answers
for `resourcemanager.folders.create`; and whether Cloud Run and Artifact
Registry, called with the operator's access, have to be switched on in the
console's own box too (both already are, since the console runs there).

Seen live on 18 December 2026, at the first "Initialize" of a test
environment (no identifier is written here):

- `testIamPermissions` answers for `resourcemanager.folders.create`: with the
  role "Folder Creator" given by hand, the page offered "Start".
- The folder was created in 5 seconds and the box in 8; switching the
  vendor's services on took 7.
- Right after a service of the vendor is switched on, and already shown as
  on, its first call was refused: "Artifact Registry API has not been used in
  project ... before or it is disabled ... If you enabled this API recently,
  wait a few minutes for the action to propagate". The task stopped there.
  Fixed: the steps that follow now wait for it, for up to ten minutes.
- Continued some minutes later, the same task went on from that step: the
  registry took 15 seconds and the service, with its identity, 14. The
  registry accepted a name of lowercase letters only. Read back with the
  reading access, both showed as managed.
- Neither Cloud Run nor Artifact Registry asked for anything to be switched
  on in the console's own box.
- The Environment screen then showed the box, the registry as "Fine" and the
  service as "Fine" with the placeholder image, "Running, 2 of 2". A request
  to the service's own address from outside, with no identity, got 403: the
  service is closed.

### Copies of a database sent to the bucket

| Fact | What the page says | Source |
|---|---|---|
| The call | `instances.export` with the file type, the address in the bucket and the database. "If the file already exists, the request succeeds, but the operation fails": each copy needs its own name; a name ending in `.gz` is compressed. Scopes `cloudsql` and `cloud-platform` | [instances.export](https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/instances/export), [Export SQL](https://docs.cloud.google.com/sql/docs/postgres/import-export/import-export-sql) |
| Who writes to the bucket | The instance's own service account, which needs to create objects there | same |
| One at a time | "You can perform only one import or export operation at a time for each instance, and a long-running import or export blocks other operations, such as daily automated backups" | [Import and export](https://docs.cloud.google.com/sql/docs/postgres/import-export) |
| A schedule | "Cloud SQL doesn't provide a built-in way to automate database exports". The vendor's example puts a topic and a function between a schedule and the call; a schedule that calls it directly is not shown anywhere | same |
| The instance's own backups | Of the whole instance, taken "while your instance is running". Restoring "overwrites all data on the target instance": one database alone is brought back only by restoring to a new instance, which is charged | [Backups](https://docs.cloud.google.com/sql/docs/postgres/backup-recovery/backups), [Restore](https://docs.cloud.google.com/sql/docs/postgres/backup-recovery/restore) |
| Price | The serverless kind is $0.01 a GiB of the disk. No line for the ordinary kind | [Cloud SQL pricing](https://cloud.google.com/sql/pricing) |

Not confirmed on the pages read: whether one ordinary export takes more than
one database; whether it works with the instance stopped (expected not) and
on an instance with a private address only; whether the "no direct access" of
Cloud Run covers the calls that put a version to run; whether a role given on
one service is enough to follow the operation of a deploy; how many pools a
box may have; whether signing in with the identity of the service is offered
for PostgreSQL 16 by name. Each is settled by the first free creation of its
part.

### Static sites, jobs and the nightly copy (part E)

Read on the vendor's pages on 19 December 2026, before part E was built:

| Fact | What the page says | Source |
|---|---|---|
| A workflow of the vendor, free each month | "Internal steps: 5,000", "External steps: 2,000"; past it, $0.01 per 1,000 internal steps. "Requests sent to *.googleapis.com APIs", calls to connectors and "polling attempts made by connectors for long-running operations" are internal steps. The price is "based on the number of workflow steps executed" | [Workflows pricing](https://cloud.google.com/workflows/pricing) |
| A workflow calls the database administration | A connector lists `instances.export` and `databases.list` of the Cloud SQL Admin API | [Cloud SQL Admin connector](https://docs.cloud.google.com/workflows/docs/reference/googleapis/sqladmin/Overview) |
| A schedule starts a workflow | The schedule calls `https://workflowexecutions.googleapis.com/v1/projects/<box>/locations/<region>/workflows/<name>/executions` with an OAuth token of a service account that holds `roles/workflows.invoker` | [Schedule a workflow](https://docs.cloud.google.com/workflows/docs/schedule-workflow) |
| A schedule starts a job | `POST https://run.googleapis.com/v2/projects/<box>/locations/<region>/jobs/<job>:run`, with an OAuth token of a service account that may invoke the job | [Jobs on a schedule](https://docs.cloud.google.com/run/docs/execute/jobs-on-schedule) |
| Who writes a copy to the bucket | "the service account for the Cloud SQL instance must have" `storage.objectAdmin` on the bucket, or a role of our own with `storage.objects.create` | [Export SQL](https://docs.cloud.google.com/sql/docs/postgres/import-export/import-export-sql) |
| The serverless kind of copy | Optional (`offload`), and it "costs extra": not used | same |
| A job, free each month | "First 240,000 vCPU-seconds free per month" and "First 450,000 GiB-seconds free per month"; a job is billed "for the entire lifetime of any instance started, with a minimum of 1 minute" | [Cloud Run pricing](https://cloud.google.com/run/pricing) |

Not confirmed on the pages read, and settled by the first free creation of
each piece: that the vendor's sample image for a job
(`us-docker.pkg.dev/cloudrun/container/job`) is there and that a job is made
by `jobs?jobId=` with the program under `template.template`; whether one
copy takes several databases (the body takes a list); whether the connector
waits for a copy to end, and for how long; whether a copy works on an
instance with a private address only.

Seen live on 19 December 2026, on the test project's `dev` environment,
with a job and a static site at a path added to its project file:

- "Initialize again" made the static site in 15 seconds and the job in 10,
  and left alone what was there (folder, box, registry, the service with
  its version, the trust and the accounts: 0 seconds each). It ran over an
  address that was already there with no error. The sample image of a job
  and the shape of the call that makes it are settled: both were accepted.
- The Environment screen showed the three components, the two new ones
  with "No version" and the vendor's samples.
- "Propose the automation" opened a pull request with the first files of
  the job and of the site, the tests and the publication at the new pin;
  its four checks passed.
- Merged, the publication put a version in the service, in the job (not
  started) and in the static site, each in under two minutes, with no
  stored key.
- The address at the path of the site answered "404 Not Found", from the
  small server of the site: the door led to the right component and
  handed it the whole path, which the site does not hold. The door now
  takes the path of the component off ([families.md](families.md), Door
  family).

- After the door changed and a third "Initialize again" uploaded it (16
  steps in 20 seconds, nothing made again), the bare path of the site went
  by itself to the one with the slash and showed the first page of the
  site. The Environment screen showed the three components at the
  published version, the job with the image of the project.

Not seen: the job started (piece E2); the main address after the door
changed; a component at a path that answers a redirect of its own.

For the schedule of a job (piece E2), the price is the one read for the
automatic shutdown, above: charged by the month past the first three of
a billing account, and a paused one counts. The console counts only the schedules of the boxes it reads: one made
in a box it does not see, under the same billing account, is not in the
count. Stated from memory and settled by the first creation: that the
role `roles/run.invoker`, given on one job, lets an account start it;
that a schedule is changed by `PATCH` with `updateMask=schedule,timeZone`.

Seen on 20 and 21 December 2026: the account was made in 10 seconds and
the schedule in 5; the screen of the environment showed it as a scheduled
job, enabled; the job was started by it at 06:00 UTC of the next day, and
again a week later, with "succeeded" as the last result. The right to
start given on the job alone is enough. Not seen: the result of the run
of the job itself, which the screen does not show.

### The nightly copy (piece E4)

Read on the vendor's pages on 28 December 2026, before the piece was built:

| Fact | What the page says | Source |
|---|---|---|
| The copy from a workflow | The call is `googleapis.sqladmin.v1.instances.export`; it "waits---the workflow execution is paused---until the operation is complete, fails, or times out", for 1,800 seconds unless told otherwise. `databases.list` and `instances.get` are there too | [Connector, instances.export](https://docs.cloud.google.com/workflows/docs/reference/googleapis/sqladmin/v1/instances/export) |
| One database a copy | "PostgreSQL instances: You must specify one database to be exported" | [Cloud SQL Admin connector](https://docs.cloud.google.com/workflows/docs/reference/googleapis/sqladmin/v1/Overview) |
| What the one that asks needs | `cloudsql.instances.export` for the copy, `cloudsql.databases.list` for the list, `cloudsql.instances.get` for reading the instance and for following the copy. "All permissions are applied to the project" | [Cloud SQL permissions](https://docs.cloud.google.com/sql/docs/postgres/iam-permissions) |
| Creating a workflow | `POST https://workflows.googleapis.com/v1/projects/<box>/locations/<region>/workflows?workflowId=<name>`, with the text in `sourceContents`, the account in `serviceAccount`, `labels` and a `description`. Who creates it has to be allowed to act as that account | [Workflows, create](https://docs.cloud.google.com/workflows/docs/reference/rest/v1/projects.locations.workflows/create), [Create a workflow](https://docs.cloud.google.com/workflows/docs/creating-updating-workflow) |
| Starting it | `roles/workflows.invoker` holds `workflows.executions.create`; the body carries what is said to the workflow, and may say nothing | [Access control](https://docs.cloud.google.com/workflows/docs/access-control), [Schedule a workflow](https://docs.cloud.google.com/workflows/docs/schedule-workflow) |
| How the last run ended | `GET https://workflowexecutions.googleapis.com/v1/projects/<box>/locations/<region>/workflows/<name>/executions`, "ordered by their start time (newest first)"; each has `state` (`ACTIVE`, `SUCCEEDED`, `FAILED`, `CANCELLED`, `QUEUED`), `startTime`, and `result` or `error.payload`. The page names only the scope `cloud-platform` | [Executions, list](https://docs.cloud.google.com/workflows/docs/reference/executions/rest/v1/projects.locations.workflows.executions/list) |
| The time, in a workflow | `time.format(sys.now(), "<zone>")` gives "2024-07-12T14:50:33.000000+02:00"; `text.substring` takes the start, inclusive, and the end, exclusive | [time.format](https://docs.cloud.google.com/workflows/docs/reference/stdlib/time/format), [text.substring](https://docs.cloud.google.com/workflows/docs/reference/stdlib/text/substring) |

How it was built: the account `aleogr-shared-copy` holds a role of our own
with those three permissions and the vendor's role that starts workflows,
and nothing else; the instance's own account may create objects in the
backup bucket (`roles/storage.objectCreator`), and neither read nor erase
there; the workflow `aleogr-shared-copy` reads the instance, ends at once
when it is not on, and otherwise asks for one copy of each database but
the vendor's own `postgres`, one after the other, to
`<database>/<day>-<hour>.sql.gz`, in the time of São Paulo; the schedule
`aleogr-shared-copy` starts it every day at 21:30, half an hour before the
automatic shutdown. It is the third schedule of the billing account, the
last free one. The Shared platform screen shows the newest copy of each
database that is in the bucket, read with the access that reads.

Seen on 29 December 2026, on the shared platform: the two services of
workflows were switched on by the names `workflows.googleapis.com` and
`workflowexecutions.googleapis.com`, in six seconds; the vendor accepted
the text of the workflow as written, the account, the role, the rule of
the bucket and the schedule, in twenty-five seconds; the schedule read
back "ENABLED". The access that reads was refused how the last run of
the workflow ended, as the page that names only the scope
`cloud-platform` suggested: the screen first asked that, and was changed
to read the bucket.

Seen the same night, in the test project. At 21:30 the schedule started
the workflow by itself, with the instance stopped: the run ended
"SUCCEEDED" in under a minute, with nothing copied. With the instance on
and "RUNNABLE", the schedule was started by hand at the vendor, the same
call it makes each night: the run ended "SUCCEEDED" in fifteen seconds
and said the one database it copied, the one of the test environment and
not `postgres`. So a copy works on an instance with a private address
only, with the instance's account allowed only to create objects, and
the schedule's call with an empty body starts the workflow. The Shared
platform screen, with the access that reads, said "No copy in the backup
bucket yet." before and the newest copy of that database, with its time,
after. The instance was on for half an hour and then for twenty-three
minutes.

Not seen: a night with the instance on at 21:30 by itself (the two halves
were seen apart); a copy of more than one database; a copy brought back
into a database; the rule of the bucket erasing a copy after 30 days; a
run that fails, which the screen no longer says: the date of the newest
copy is the sign.

### The database of an environment, with no password (piece E3)

Read on the vendor's pages on 20 December 2026, before the piece was built:

| Fact | What the page says | Source |
|---|---|---|
| A secret, free each month | "6 versions" and "10,000 operations"; "Monthly free usage limits are aggregated across projects by billing account". The console's own secrets already take the six | [Secret Manager pricing](https://cloud.google.com/secret-manager/pricing) |
| Signing in with a pass in place of the password | "Manual IAM database authentication requires the IAM principal to explicitly pass the access token for the password attribute"; "with either a direct connection to the database or with a Cloud SQL connector"; the pass is "only valid for one hour"; "can only be performed over an SSL connection" | [IAM authentication](https://docs.cloud.google.com/sql/docs/postgres/iam-authentication) |
| The name of the user | "For service accounts, the username uses the `service-account-name@project-id.iam` format"; "must be all lowercase"; "limited to 63 characters" | [IAM users](https://docs.cloud.google.com/sql/docs/postgres/add-manage-iam-users), same |
| What the identity needs to sign in | `cloudsql.instances.login`, "included in the Cloud SQL Instance User role" (`roles/cloudsql.instanceUser`). Another role is asked only for the vendor's connector | same, [Cloud SQL roles](https://docs.cloud.google.com/sql/docs/postgres/iam-roles) |
| What the user may do | "You can assign one or more database roles to provide the user with database privileges when you create the user account"; otherwise "Use the PostgreSQL GRANT command", from inside the database | [IAM users](https://docs.cloud.google.com/sql/docs/postgres/add-manage-iam-users), [IAM authentication](https://docs.cloud.google.com/sql/docs/postgres/iam-authentication) |
| Switching it on in the instance | The flag `cloudsql.iam_authentication`. "When you set, remove, or modify a flag for a database instance, the database might be restarted"; "The `PATCH` command overwrites the existing flags with the ones specified in the request" | [Flags](https://docs.cloud.google.com/sql/docs/postgres/flags) |
| A box using the network of another | `POST .../projects/<host>/enableXpnResource` with `xpnResource` (`id`, `type`); `GET .../getXpnResources` lists them. The role on the place of a region is given by `.../subnetworks/<name>/getIamPolicy` and `/setIamPolicy` | [enableXpnResource](https://docs.cloud.google.com/compute/docs/reference/rest/v1/projects/enableXpnResource), [subnetworks](https://docs.cloud.google.com/compute/docs/reference/rest/v1/subnetworks/setIamPolicy) |
| Who plugs a program in | `service-<number of the box>@serverless-robot-prod.iam.gserviceaccount.com`, with Compute Network User on the box of the network or on the place alone | [Shared VPC with Direct VPC egress](https://docs.cloud.google.com/run/docs/configuring/shared-vpc-direct-vpc) |
| A program plugged in | `vpcAccess` with `networkInterfaces` (`network`, `subnetwork`, by "the fully qualified resource name") and `egress`, which "defaults to PRIVATE_RANGES_ONLY" | [VpcAccess](https://docs.cloud.google.com/run/docs/reference/rest/v2/VpcAccess), same |

Not confirmed on the pages read, and settled by the first creation: that
the role `cloudsqlsuperuser` may be named for a user that is an identity
(seen only in an example of another tool); the value of `type` in
`xpnResource` (`PROJECT`, from memory); whether the flag restarts the
instance; whether a database is made or read with the instance stopped
(taken as no); whether a job plugs into a shared network past the preview
stage; what a change of a service sent with no list of fields replaces.

Seen on 21 December 2026, on the first try: the task that turns the
instance on ended in 29 seconds, and two minutes later the instance was
still not `RUNNABLE` at the vendor. "Initialize" took that for a stopped
instance and stopped, with nothing made. Since then it tells the two
apart: an instance its owner stopped stops the task, and one that is
coming up is waited for. The state the vendor gave in between was not
read.

Seen on 28 December 2026, when the task was continued with the instance
turned on again: every call was accepted at the first try, so each of the
points above is settled as written. The instance took 5 minutes 35 seconds
to be `RUNNABLE` after the task that turns it on had ended; the flag
restarted it, once, and that step took 2 minutes 40 seconds; the database
took 4 seconds, attaching the box 6, each user 5, plugging the job 5 and
the service 10. The service, the static site and the job stayed fine, in
the version they were in, and the screen of the environment shows the
three variables on the service and on the job, with no value. A job
plugged into the shared network without complaint. Switching on the
vendor's network service in the box of the environment made its `default`
network, which the console shows as not managed and does not touch.

Not seen: a program signing in to the database (the second half of the
piece); the job run by its schedule after it was plugged in.

For the second half, tried on 28 December 2026 with the tools of this
repository, no cloud: `github.com/jackc/pgx/v5` at `v5.8.0` builds with Go
1.24, and from `v5.9.0` on asks for Go 1.25; its `go.mod` has to say
`go 1.24.0`, the full form. With `sslmode=require` the library encrypts
the connection and has no open one to fall back to. The certificate of the
instance is not checked by the example: it is signed by the instance
itself, and checking it takes its authority, which the program is not
given yet. Not seen, and settled by the first sign-in: that the pass the
cloud gives a service is accepted as the password; what the user may do
once inside.

Seen on 28 December 2026, in the test project: with the shared instance
stopped, the first page of the service said the database did not answer,
after the five seconds the example waits. With the instance on, the service
and the job each signed in with no password, as the identity it runs as:
the pass the cloud gives a program is accepted as the password, the name of
the user is the identity without `.gserviceaccount.com`, and the encrypted
connection with the certificate not checked is accepted. The job was started
by hand at the vendor, since the console has no way to start one yet, and
what it said was read in the vendor's log. The instance answered several
minutes later than the five and a half of the first time: the time it takes
to come up varies. It was on for twenty minutes. Not seen: what the user may
do once inside beyond one question; the job signing in when started by its
schedule, which runs while the instance is stopped.

The Environment screen shows the database of the environment as a row of
its own: the name the console gives it, the shared instance it is in and,
while the instance is on, whether it is there and which programs of the
environment sign in to it. What is inside an instance (its databases and
its users) is asked of the vendor only while the instance is on. To verify
during construction: what the vendor answers to those two questions for an
instance that is stopped; until it is seen, a stopped instance is not
asked and the row says so.

Seen on 28 December 2026, in the test project: with the instance stopped
the row said "Stopped" and that what is inside was not read. Turned on at
12:03, the vendor said `MAINTENANCE` three minutes later and `RUNNABLE`
at most eight minutes after the start. One minute after `RUNNABLE` the
vendor still refused the two questions, and the row said what is inside
could not be read; two minutes later it answered, and the row said "Fine"
and named the job and the service as the ones that sign in, and not the
static site. The instance was on for eleven minutes. Not seen: the reason
the vendor gave for that refusal; a database that is absent from an
instance that is on.

A limit, with or without a password: the vendor's interface does not keep
a user of one database from the others of the instance; that takes
statements inside the database, which the console does not reach.

## Promotion (roadmap step 2.10)

Read on 29 December 2026, before the step was designed.

| Fact | What the page says | Source |
|---|---|---|
| An image of another box | "you or your administrator must grant the deployer account and the Cloud Run service agent the required IAM roles": Artifact Registry Reader, which may be given on the one repository ("For stronger security, grant access to the Artifact Registry repository"). The agent "might not exist yet" before the first service of the box. Jobs are not named | [Deploying](https://docs.cloud.google.com/run/docs/deploying), [Access control](https://docs.cloud.google.com/artifact-registry/docs/access-control) |
| The vendor's own copy | "The container image is imported by Cloud Run when deployed." "Cloud Run keeps this copy of the container image as long as it is used by a serving revision", "so new Cloud Run instances start without pulling the image from your container repository" | [Deploying](https://docs.cloud.google.com/run/docs/deploying) |
| Naming the exact image | An image is named "with a tag" or "with an exact digest"; "If you deploy from a container image tag, it will be resolved to a digest and the revision will always serve this particular digest" | same |
| Copying an image to another registry | "You can use the `gcrane` tool to copy images between Docker repositories in Artifact Registry"; no call of the vendor and no command of its own tool is named. It runs on a machine, with a reader's role on one side and a writer's on the other | [Copy images](https://docs.cloud.google.com/artifact-registry/docs/docker/copy-images) |
| Changing only the image | The vendor's example sends `PATCH` with only the template's container and its image; `updateMask` is "the list of fields to be updated". Whether a mask on the image alone is taken is not said | [services.patch](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/patch), [Deploying](https://docs.cloud.google.com/run/docs/deploying) |
| From a tag to its digest | `GET …/packages/*/tags/*` answers `name` and `version`, "The name of the version the tag refers to, for example: projects/p1/locations/us-central1/repositories/repo1/packages/pkg1/versions/sha256:5243811" (read on 30 December 2026) | [tags](https://docs.cloud.google.com/artifact-registry/docs/reference/rest/v1/projects.locations.repositories.packages.tags) |
| Who may read one registry | `:getIamPolicy` by `GET` and `:setIamPolicy` by `POST`, on the repository | [setIamPolicy](https://docs.cloud.google.com/artifact-registry/docs/reference/rest/v1/projects.locations.repositories/setIamPolicy) |
| The agent and jobs | "When you create a new job, the Cloud Run service agent needs to be able to access the container, which is the case by default." An image of another box is not named | [Create jobs](https://docs.cloud.google.com/run/docs/create-jobs) |

Seen live on the test project on 30 December 2026, at the first promotion (two
services and a job, 7 steps, 31 seconds, no cost):

| What | Seen |
|---|---|
| A service takes an image of another box, by its digest, with the reader role on that one registry | Yes, twice |
| A job takes one the same way | Yes: the job was changed and the vendor calls it ready. It was not run |
| How long the vendor takes to know a permission just given | The first change of version, right after it, ended in 9 seconds |
| The version alone changes | The variables of the database were still there |

Not seen: the words the vendor refuses with while a permission is not known yet
(the console tries again for about two minutes); a job running with an image of
another box. An image named with a tag and a digest together is not mentioned on
the pages read, so the console does not use one: the version is kept in a label
([naming.md](naming.md)).

## Guest lists (roadmap step 2.9)

Read on the vendor's pages on 30 December 2026, by a helper.

| Fact | What the page says | Source |
|---|---|---|
| Who is on a list, and since when | A rule carries the e-mail and nothing else; only the whole policy has `created_at` and `updated_at`. When each guest was added is not kept | [Policies](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/policies/methods/get/) |
| Last sign-in and seat | `GET /accounts/{account}/access/users` returns `email`, `last_successful_login`, `access_seat`, `seat_uid`. Accepted with, among others, "Access: Users Read" or "Access: Users Write" | [Users](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/users/methods/list/) |
| Off the list with a session open | Not stated that it ends at once. The policies are checked again when the token of the application is renewed | [Session management](https://developers.cloudflare.com/cloudflare-one/access-controls/access-settings/session-management/) |
| Signing one guest out | `POST /accounts/{account}/access/organizations/revoke_user` with `email`: "Revokes a user's access across all applications". One who is still on a list "can generate a new session", after up to 1 minute | [Revoke](https://developers.cloudflare.com/api/resources/zero_trust/subresources/organizations/methods/revoke_users/), Session management |
| Signing out everyone of one address | `POST .../access/apps/{id}/revoke_tokens`. Not used: it also signs out the guests who stay | [Revoke tokens](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/applications/methods/revoke_tokens/) |
| Permission to sign out | The call names none. The table of permissions has "Access: Organizations, Identity Providers, and Groups Revoke": "Grants ability to revoke users from your Zero Trust organization" | [Permissions](https://developers.cloudflare.com/fundamentals/api/reference/permissions/) |
| Giving a seat back | `PATCH /accounts/{account}/access/seats` with `seat_uid` and both seats `false`; accepted with "Access: Users Write". It "does not prevent users from accessing resources": the list does. One who signs in again takes a seat again | [Seats](https://developers.cloudflare.com/api/resources/zero_trust/subresources/seats/methods/edit/), [Seat management](https://developers.cloudflare.com/cloudflare-one/team-and-resources/users/seat-management/) |
| Someone outside the list asks for a code | "blocked users will not receive an email. The login page will always say A code has been emailed to you" | [One-time PIN](https://developers.cloudflare.com/cloudflare-one/integrations/identity-providers/one-time-pin/) |
| How long a code lasts | 10 minutes, used once; a new one cancels the one before | same |
| Erasing a policy | `DELETE /accounts/{account}/access/policies/{policy}`, accepted with "Access: Apps and Policies Write". What happens while an application uses it is not stated, so the console takes it off the application first | [Delete](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/policies/methods/delete/) |
| Changing a policy | `PUT` of the same address; whether a field left out is cleared is not stated, so what narrows a list (`exclude`, `require`) is sent back as it came | [Update](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/policies/methods/update/) |

Not stated on the pages read, and seen in the first free removals, on 30
December 2026:

- The two permissions are enough. On the dashboard they are "Access: Users"
  with "Edit" and "Access: Organizations, Identity Providers, and Groups"
  with "Revoke".
- Editing a token keeps its value: the service went on with the same secret,
  with no restart.
- One who is signed out meets the sign-in page at the next reload, about a
  minute later at most. A page already open stays on the screen until then.
- The last sign-in is one per person, for every address of the account.

Still not known: what signing out someone who never came in answers (the
console takes any answer as done). Whether a policy may have an empty list is
not stated, so the console does not keep one.

## Tenants in the shared model (roadmap step 2.11)

Read on the vendors' pages on 30 December 2026, by a helper.

| Fact | What the page says | Source |
|---|---|---|
| One policy at several applications | "reuse policies across multiple applications"; it goes in the `policies` of each one, by `id` and `precedence`. A change "is now in effect for all associated Access applications" | [Manage policies](https://developers.cloudflare.com/cloudflare-one/access-controls/policies/policy-management/) |
| Two policies that allow, at one application | "Once a user matches an Allow or Block policy, evaluation stops": either one lets the guest in | [Policies](https://developers.cloudflare.com/cloudflare-one/access-controls/policies/) |
| Erasing a policy in use | It is to be taken off all its applications first | Manage policies |
| Each application signs for itself | "a unique AUD tag to each application", which "will never change unless you delete or recreate the Access application" | [Validate JWTs](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/validating-json/) |
| One sign-in for several addresses | The global session "prevents a user from needing to log in to each application"; each application checks its own policies and gives its own token | [Authorization cookie](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/) |
| How many lists a trust at Google accepts | `allowedAudiences`: "A maximum of 10 audiences may be configured", up to 256 characters each | [Providers](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.locations.workloadIdentityPools.providers) |
| Changing a trust | `PATCH` of the provider with `updateMask`; asks for `iam.workloadIdentityPoolProviders.update` | [providers.patch](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.locations.workloadIdentityPools.providers/patch) |
| Limits of Access | 500 applications, 500 reusable policies, 50 domains per application | [Account limits](https://developers.cloudflare.com/cloudflare-one/account-limits/) |
| Limits of a door | 100 custom domains per zone; on the free plan, 64 variables per Worker, 5 KB each | [Workers limits](https://developers.cloudflare.com/workers/platform/limits/) |

Seen live on 30 December 2026: the `PATCH` of the provider with
`updateMask=oidc.allowedAudiences` was accepted, and a token signed for the
second list was let in minutes later. The guest came in at an address that
shares the door of another one. With a second tenant at the same door, the
first went on opening; a guest on the list of the first alone got no code at
the address of the second, nor at the one of the environment.

Not stated on the pages read: how many providers a pool takes, which decides
how decision 69 grows; what a field left out of an application's `PUT` does,
so the console sends the whole application back.

## The `default` network of a box (roadmap step 2.15)

Read on the vendor's pages on 30 December 2026, by a helper.

| Fact | What the page says | Source |
|---|---|---|
| Why it is there | "Unless you create an organizational policy that prohibits it, new projects start with a default network" | [VPC networks](https://docs.cloud.google.com/vpc/docs/vpc) |
| What it lets in | It comes "with ingress rules allowing protocols such as RDP and SSH"; they reach machines in that network, and the console makes none | VPC networks |
| How to do without it | The constraint `compute.skipDefaultNetworkCreation`: "Projects that inherit this policy won't have a default network" | VPC networks |

Not stated on the pages read: that an empty network costs nothing (the test
project has them and cost nothing in the month).

Read again on 31 December 2026, by a helper, for step 3.10 (VPC networks, the
list of constraints, and [secure by default organizations](https://docs.cloud.google.com/resource-manager/docs/secure-by-default-organizations)):

- Not stated: what the constraint does to a box that exists and has Compute
  Engine switched on later, which is how the console works; and whether it
  touches the networks that are already there. Only a new box can show it.
- It is not among the rules a new organization starts with.
- Setting it takes the role "Organization Policy Administrator" in the
  organization. A cost is not stated.

## A permission takes minutes to arrive (roadmap step 2.17)

| Fact | What the page says | Source |
|---|---|---|
| How long | Access changes are "eventually consistent": an edit of an allow policy takes "typically 2 minutes, potentially 7 minutes or longer". No maximum is given | [Access change propagation](https://docs.cloud.google.com/iam/docs/access-change-propagation), read on 30 December 2026 by a helper |
| In a project just made | Not stated: the page does not speak of a new project, of inherited roles or of who creates it | — |

Seen live on 30 December 2026: in a box made about 30 seconds before, with its
services already switched on, the image registry answered 403, "Permission
'artifactregistry.repositories.get' denied on resource (or it may not exist)".
Four minutes later the same call, by the same account, was accepted, with
nothing changed in between. The earlier boxes had not shown it. So, in a box
the task itself made, "Initialize" takes that refusal as "not ready yet" for
up to ten minutes, and then stops with what the vendor said. In a box that was
already there, it stops at once.

## What delivery 3 depends on (roadmap step 3.7)

Read on the vendors' pages on 30 December 2026, by helpers; each line names the
page it came from. "Not stated" means the pages read do not say it.

### Removing at Google

| Fact | What the page says | Source |
|---|---|---|
| Removing a box | It goes to `DELETE_REQUESTED`, "is immediately marked for deletion and becomes unusable"; "Shutting down a project stops all billing and resource usage". Permission `resourcemanager.projects.delete`, full access scope | [Delete and restore projects](https://docs.cloud.google.com/resource-manager/docs/delete-restore-projects), [projects.delete](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/delete) |
| How a box and a folder are removed | `DELETE /v3/projects/{id}`, only while it is `ACTIVE`, answers an operation; the box goes on being read and listed, as `DELETE_REQUESTED`, until it is gone for good. `DELETE /v3/folders/{id}` changes the folder at once, asks that nothing in it be `ACTIVE` (boxes already marked do not count), and asked again is "a no-op success". Whether a box that still has billing is refused: not stated; the first one was not (2 January 2027) | [projects.delete](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/delete), [folders.delete](https://docs.cloud.google.com/resource-manager/reference/rest/v3/folders/delete) |
| When a removed box stops being listed | `projects.search` is "eventually consistent with project mutations"; for "the latest state of a project" the page sends to `projects.get`. How long it takes: not stated. `projects.list` by parent is "strongly consistent". Seen at the first removal of a box: seconds after it was marked, the search still had it as `ACTIVE`, while the image registry inside it already answered 403, "This API method requires billing to be enabled". So the task waits for the box to leave the search before it reads what is left. That box had billing, and was not refused for it (read and seen on 2 January 2027) | [projects.search](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/search), [projects.list](https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/list) |
| Who is attached to the shared network | `projects.getXpnResources` accepts only the scopes that write, `compute` and `cloud-platform`: with the access to read the console cannot tell it, so the task looks, once the access is up (read on 2 January 2027) | [getXpnResources](https://docs.cloud.google.com/compute/docs/reference/rest/v1/projects/getXpnResources) |
| Bringing it back | For 30 days, with `resourcemanager.projects.undelete`; billing "isn't automatically re-enabled", and some services, storage among them, "might delete data sooner". After that, "permanently deleted and can't be recovered" | Delete and restore projects |
| Its name and its place in the count | "Once a project is fully deleted, its ID can't be reused"; until the 30 days pass "it continues to count toward your project quota". Whether it counts for the limit of boxes of a billing account: not stated | same |
| A box attached to the shared network | "If a service project should eventually be shut down (deleted), it must first be detached from the host project"; `projects.disableXpnResource` on the box that holds the network, by a Shared VPC Admin, only after what depends on the network is gone. For a service that reaches it directly, as ours do: not stated. Seen live on 2 January 2027: with the service and the job gone about half a minute before, it came off in 41 s, at the first try | [Deprovisioning Shared VPC](https://docs.cloud.google.com/vpc/docs/deprovisioning-shared-vpc) |
| Programs that reach the network directly | "Revoking service agent permissions or deleting the service project before the IP addresses are released can significantly delay subnet deletion"; addresses are kept "for up to 20 minutes" after a revision scales down. So the box comes off before its permission does. Whether the detaching itself waits for the addresses: not stated (read on 2 January 2027); it did not at the first removal, the same day | [Direct VPC egress](https://docs.cloud.google.com/run/docs/configuring/vpc-direct-vpc) |
| The call that detaches | `POST .../projects/{host}/disableXpnResource` with `xpnResource` (`id`, `type`), which answers an operation; scopes `compute` or `cloud-platform` (read on 2 January 2027) | [disableXpnResource](https://docs.cloud.google.com/compute/docs/reference/rest/v1/projects/disableXpnResource) |
| How a copy or the removal of a database ends | Both answer an operation, read at `.../projects/{p}/operations/{name}`: `status` goes to `DONE`, and `error` is filled "if errors occurred". Accepting the call is not the end, so the console reads it, and for a copy also looks for the file in the bucket (read on 2 January 2027) | [Operations](https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/operations) |
| What the removed box leaves in the permissions of the subnet | Not stated: the console takes its own line off before removing the box | same |
| A service | "Deleting a service is permanent: there is no undo or restore", "including all revisions". Its images stay in the registry. Role Cloud Run Developer or above | [Managing services](https://docs.cloud.google.com/run/docs/managing/services) |
| A job | "Deleting a job terminates all the job executions in progress"; its logs stay until they expire | [Managing jobs](https://docs.cloud.google.com/run/docs/managing/jobs) |
| An image registry | The data goes "after 7 days"; the vendor's support "might be able to help recover" the whole of it, never single images. What happens to a service of another box that runs an image from it: not stated | [Delete repositories](https://docs.cloud.google.com/artifact-registry/docs/repositories/delete-repos) |
| A database of the instance | `DELETE .../instances/{instance}/databases/{database}`. Not stated: undoing it, open connections, whether the instance has to be on. Seen live on 2 January 2027, with the instance on and right after the programs were removed: gone in 10 s, and nothing said it was in use | [databases.delete](https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/databases/delete) |
| A user of the instance | "Before removing a user, you must drop all the objects it owns or reassign their ownership" (read in a summary of the page). So the database goes first, then its users | [Managing users](https://docs.cloud.google.com/sql/docs/postgres/create-manage-users) |
| How each piece of a component is removed | A service or a job: `DELETE` on `run.googleapis.com/v2/projects/{p}/locations/{l}/services/{s}` or `/jobs/{j}`, which answers an operation. A schedule: `DELETE` on `cloudscheduler.googleapis.com/v1/projects/{p}/locations/{l}/jobs/{j}`, and a service account: `DELETE` on `iam.googleapis.com/v1/projects/{p}/serviceAccounts/{email}`; both answer an empty object. A user of the instance: `DELETE .../instances/{i}/users?name=`, which answers an operation; whether the instance has to be on: not stated, so the console does not try with it off (read on 31 December 2026) | [services.delete](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/delete), [jobs.delete](https://docs.cloud.google.com/scheduler/docs/reference/rest/v1/projects.locations.jobs/delete), [serviceAccounts.delete](https://docs.cloud.google.com/iam/docs/reference/rest/v1/projects.serviceAccounts/delete), [users.delete](https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/users/delete) |
| What a removed service account leaves | Its lines in the permissions of others stay, marked `deleted:`, for up to 60 days; a new account of the same name does not inherit them. It can be brought back for 30 days, not while another of the same name exists (read on 31 December 2026) | [Delete and undelete](https://docs.cloud.google.com/iam/docs/service-accounts-delete-undelete) |
| A last copy before removing | An export needs the Cloud SQL Editor role and at least 25% of the size of the database free. "Serverless exports costs extra": the ordinary export is the one used | [Export](https://docs.cloud.google.com/sql/docs/postgres/import-export/import-export-sql) |
| How long the instance takes to come on | Seen live on 2 January 2027: the vendor said `RUNNABLE` in less than a minute, and its own operation ended only after 10 minutes. Until about then a list of databases was refused, "Invalid request since instance is not running", and once that answered a copy was still refused with 409, "another operation was already in progress". The console waits for both | Seen live |
| Bringing a copy back | `gcloud sql import sql {instance} gs://{bucket}/{file} --database={database}`, into a database that exists; a `.gz` file is accepted. The account of the instance needs `storage.objects.get` on the bucket, which the console does not give it: it only writes there | [Import SQL](https://docs.cloud.google.com/sql/docs/postgres/import-export/import-export-sql) |
| Whether a copy serves | Seen live on 2 January 2027: a database with one table and three rows, accents included, was copied and brought back into a new, empty one; a copy of that one was equal to the first, line by line, leaving out the random mark the tool may write in each. The permission to read was given for the test, on that bucket only, and taken off after. Not tried: a large database, and tables owned by a program, whose user has to exist before the copy is brought back | Seen live |
| An erased file of the bucket | "Soft delete is enabled by default", 7 days, and the file goes on being charged until then; the period is chosen for the bucket | [Soft delete](https://docs.cloud.google.com/storage/docs/soft-delete) |

What follows from it, for the design of step 3.8:

- A promoted version runs from the registry of the environment it came from
  (decision 68). The vendor keeps its own copy while that version serves, so
  the other environment goes on running; but once the registry is gone, that
  image cannot be put to run again there, nor a promotion be repeated. The
  console has to look for this before removing.
- Removing a box takes everything inside it, also what the console did not
  make. The console has to look for that before too.
- A database, unlike a box, has no stated way back: a last copy is the only
  one.
- Inside a removed box, everything goes and comes back with it. What sits
  outside the box, and is removed on its own, is: the database, its users, the
  attachment to the network, the permission on the subnet, the door, the
  address, the guest lists, and the folder.

### Removing at Cloudflare and GitHub

| Fact | What the page says | Source |
|---|---|---|
| A Worker | "This will permanently delete the Worker script". Whether one that still holds an address is refused: not stated, so the address is taken off first. `DELETE /accounts/{account}/workers/scripts/{name}`, with "Workers Scripts" to write; the page says "no response body on a successful delete" and describes one all the same: an empty 200 counts as done. It marks the call as deprecated (read on 2 January 2027) | [Scripts](https://developers.cloudflare.com/api/resources/workers/subresources/scripts/methods/delete/) |
| How each is removed | An address: `DELETE /accounts/{account}/workers/domains/{id}`, with the `id` the list gives; seen live on 31 December 2026, the answer is 204 with nothing in it. A guest list: `DELETE /accounts/{account}/access/apps/{id}`. What happens to a reusable policy, or to an open session, when its application goes: not stated, so the console signs the guests out and erases their policy first (read on 31 December 2026) | [Domains](https://developers.cloudflare.com/api/resources/workers/subresources/domains/methods/delete/), [Applications](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/applications/methods/delete/) |
| What the vendor does with an error of a service behind a Worker | Seen live on 2 January 2027: an answer 502 of the service arrives at the browser as a page of the vendor, and what the service said is lost. No answer of the service uses 502: a vendor that failed is told with 424 | Seen live |
| A guest just put on a list | Seen live on 2 January 2027: a code asked for right after did not arrive; one asked for again, minutes later, did. Whether the list takes time to be in force or the e-mail was late: not known | Seen live |
| Where a Worker leads, read back | `GET /accounts/{account}/workers/scripts/{name}/settings` answers its `bindings`, plain texts with their value; "Workers Scripts" to read or to write is enough. The page marks this call as deprecated and names no other that answers the bindings: when it stops, taking a path off a door stops with an error and changes nothing (read on 31 December 2026) | [Settings](https://developers.cloudflare.com/api/resources/workers/subresources/scripts/subresources/script_and_version_settings/methods/get/) |
| Its address | "This will stop routing traffic on this domain to the Worker"; "the associated Advanced Certificate is not automatically deleted". The DNS record: not stated; at the first removal, on 31 December 2026, the name was gone from the public DNS minutes later | [Domains](https://developers.cloudflare.com/api/resources/workers/subresources/domains/methods/delete/), [Custom Domains](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) |
| A repository | "Deleting a repository requires admin access"; `DELETE /repos/{owner}/{repo}` answers 204, or 403 when an organization forbids it. For an app, the permission is "Administration", to write; creating one has a narrower permission of its own, "Repository creation", which is the one the console holds (read in a summary of the page) | [Repositories](https://docs.github.com/en/rest/repos/repos), [Permissions of an app](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps) |
| Bringing it back | "within 90 days", on the vendor's screen, and "up to an hour" after it was removed; team permissions do not come back. By API: not stated | [Restoring](https://docs.github.com/en/repositories/creating-and-managing-repositories/restoring-a-deleted-repository) |
| Archiving instead | `PATCH` with `archived: true`; code, issues and pull requests "become read-only", and it is undone with `false`. The permission is also "Administration", to write (read in a summary of the page), which the console does not hold. Whether scheduled workflows stop: not stated | [Archiving](https://docs.github.com/en/repositories/archiving-a-github-repository/archiving-repositories) |
| Several files removed in one proposal | In a tree, "If the value is `null` then the file will be deleted" | [Trees](https://docs.github.com/en/rest/git/trees) |

### An address open to anyone

| Fact | What the page says | Source |
|---|---|---|
| Two ways to open a service | "Disable the Cloud Run Invoker IAM check (recommended)", or the invoker role to `allUsers`. Cloud Run Admin holds the permissions of both | [Public access](https://docs.cloud.google.com/run/docs/authenticating/public) |
| What an organization may forbid | Organizations made "on or after May 3, 2024" are born with `iam.allowedPolicyMemberDomains`, which refuses `allUsers`; turning the check off is the way out there. `run.managed.requireInvokerIam` would refuse that one, and "is not enforced by default" | same, [Restricting domains](https://docs.cloud.google.com/resource-manager/docs/organization-policy/restricting-domains) |
| Keeping the service closed behind an open door | A trust takes the public keys by upload, with no address of ours: "You can upload an OIDC JWKS file directly", up to 8 keys, tokens of up to 24 hours. The door would sign its own pass, so it would hold a private key: the first stored key of the design | [Other providers](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-other-providers) |
| A third way: the files at the door itself | "Requests to static assets are free and unlimited". Only for a static site; it was left possible by decision 57 | [Static assets](https://developers.cloudflare.com/workers/static-assets/billing-and-limitations/) |
| Refused calls | "requests denied by IAM policy are not billed" | [Cloud Run pricing](https://cloud.google.com/run/pricing) |
| Where the ceiling is put | `scaling.maxInstanceCount` of the service, "total max instances for the service", "divided among all revisions with specified traffic"; also `template.scaling.maxInstanceCount`, of one revision, 100 when not told. The vendor recommends the one of the service, and the lesser counts (read on 2 January 2027). Whether changing it makes a revision: the page says both; not seen. The one of the service stayed after a new version was promoted (seen on 2 January 2027) | [Services](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services), [Maximum instances](https://docs.cloud.google.com/run/docs/configuring/max-instances) |
| A ceiling | The number of instances has a maximum, from 1; "We suggest starting with a maximum instances value of 3 to protect your budget", and it "can be exceeded for a brief period". Past it the caller gets 429 | [Maximum instances](https://docs.cloud.google.com/run/docs/configuring/max-instances), [Troubleshooting](https://docs.cloud.google.com/run/docs/troubleshooting) |
| Free each month, for all boxes of the billing account together | 2 million requests, 180,000 vCPU-seconds, 360,000 GiB-seconds, and 1 GiB sent within North America. After it: $0.40 per million requests; $0.12 per GiB sent to North America and $0.19 to South America | Cloud Run pricing, [Network pricing](https://cloud.google.com/vpc/network-pricing) |
| Many visits at the door | 100,000 requests a day for the account on the Free plan, the console's own door included. Past it a visitor sees "Error 1027"; nothing is charged without the paid plan, which has to be asked for | [Workers limits](https://developers.cloudflare.com/workers/platform/limits/), [Workers pricing](https://developers.cloudflare.com/workers/platform/pricing/) |
| Answering without waking the service | The door may keep an answer: "Workers deployed to custom domains have access to functional `cache` operations" | [Cache](https://developers.cloudflare.com/workers/runtime-apis/cache/) |
| Against robots, on the Free plan | Bot Fight Mode, free, for the whole domain; one rate limiting rule per domain. Whether they act before a Worker: not stated | [Bot Fight Mode](https://developers.cloudflare.com/bots/get-started/bot-fight-mode/), [Rate limiting](https://developers.cloudflare.com/waf/rate-limiting-rules/) |

A page of one line of text weighs about a kilobyte, headers included, so a
million visits send about 1 GiB (our arithmetic): the free amounts are far
above what a personal page asks.

Read on 2 January 2027, before opening was built:

| Fact | What the page says | Source |
|---|---|---|
| Turning the check of who calls off | `invokerIamDisabled`, of the service and not of its versions: "Disables IAM permission check for run.routes.invoke for callers of this service." Asks for `run.services.create`, `run.services.update` and `run.services.setIamPolicy`, all in Cloud Run Admin. Whether it makes a version, and how long it takes: not stated. Seen on 2 January 2027: 4 to 8 seconds, read back included, and it was in force at the first visit from outside | [Public access](https://docs.cloud.google.com/run/docs/authenticating/public), [Services](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services) |
| A guest list that lets everyone by | A policy of the kind "Bypass" "disables any Access enforcement for traffic that meets the defined rule criteria"; "requests are not logged". It is evaluated before the ones that let guests in, and takes "Everyone" | [Policies](https://developers.cloudflare.com/cloudflare-one/access-controls/policies/) |
| What it asks for | The same "Access: Apps and Policies Write" that makes the guest list | [Policies by API](https://developers.cloudflare.com/api/resources/zero_trust/subresources/access/subresources/policies/) |
| Whether a visit then carries a guest token, or takes a seat | Not stated. The door takes no account of a token at an open address, and hands none on | — |

Seen on 2 January 2027, in the first launch: with the guest list letting
everyone by, a visit without `https` reached the page as it came. The guest
list, while it asks, sends such a visit to `https` by itself; open, nobody
does, so the door does it. An address taken off a door and put back did not
answer for some seconds after the task ended.

The prices were read again on 2 January 2027 and are the same: $0.000024 for
each vCPU-second and $0.0000025 for each GiB-second. A service with one
processor and half a GiB, busy day and night for 30 days, is about $65
(our arithmetic, without taking off the free amounts).

### A project's own domain

| Fact | What the page says | Source |
|---|---|---|
| The domain itself, with nothing in front | An address of a Worker "Can be either the zone apex or a subdomain of the zone" | [Domains](https://developers.cloudflare.com/api/resources/workers/subresources/domains/methods/delete/) |
| What stands in the way | Only "an existing CNAME DNS record" on the same name is named. E-mail records on that name: not stated. Seen in step 1.25: the console's own domain has e-mail records and a door at its root | Custom Domains |
| Listing the domains a token reaches | `GET /zones`, up to 50 a page, asks for "Zone Read" and nothing else serves; reading one domain by its identifier accepts "DNS Read" too. A domain is `initializing`, `pending`, `active` or `moved`, and may be `paused` (read on 2 January 2027) | [List zones](https://developers.cloudflare.com/api/resources/zones/methods/list/) |
| The access | A token names each domain it reaches. It may also reach "All zones from an account". Changing what it reaches keeps its value: not stated, seen on 2 January 2027 | [Tokens by API](https://developers.cloudflare.com/fundamentals/api/how-to/create-via-api/) |

Read again on 2 January 2027, before the address of a launch was built:

| Fact | What the page says | Source |
|---|---|---|
| Giving a Worker an address on another domain of the account | The same call, with the `zone_id` of that domain. Accepted with "Workers Scripts Write" (or the two roles for Workers that hold it); no permission of the domain is named, so the token that writes stays as it is. Seen on 2 January 2027: accepted, with nothing added to the token | [Attach a domain](https://developers.cloudflare.com/api/resources/workers/subresources/domains/methods/update/) |
| Reading the addresses of the Workers | `zone_id`, `hostname` and `service` are filters and all are optional; each address comes with `zone_id` and `zone_name` | [List domains](https://developers.cloudflare.com/api/resources/workers/subresources/domains/methods/list/) |
| A domain by its name | `GET /zones?name=`, equal by default; asks for "Zone Read"; the answer has `id`, `status` and `account` | [List zones](https://developers.cloudflare.com/api/resources/zones/methods/list/) |
| What else stands in the way | Only a CNAME record is named. What happens to an address record already there: not stated, so the console refuses to start while one exists that is not its own | [Custom Domains](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/) |
| The certificate | "will also generate an Advanced Certificate on your target zone for your target hostname", with no separate subscription; how long it takes: not stated. Seen on 2 January 2027: valid in under two minutes | same |

### Turning the shared instance on by itself

| Fact | What the page says | Source |
|---|---|---|
| How | The same kind of piece as the automatic shutdown: a schedule that calls the vendor's own interface, with `activationPolicy: ALWAYS` | [Start and stop](https://docs.cloud.google.com/sql/docs/postgres/start-stop-restart-instance), [HTTP targets](https://docs.cloud.google.com/scheduler/docs/http-target-auth) |
| The price of the schedule | "Each Google billing account gets 3 jobs per month free", then "$0.10/job/31 days"; "A paused job is counted as a job". So an automatic start that is not in use is not created, rather than created and paused. Two are in use since step 2.15 (the shutdown and the nightly copy), so this one would be the third, free | [Scheduler pricing](https://cloud.google.com/scheduler/pricing) |
| The price of the hours | About 1.05 US cents for each hour on, from the price read in step 2.12 (our arithmetic): 10 hours on each working day are about $2.30 a month, besides the disk | "What delivery 2 depends on" |

Seen in step 3.4, on 2 January 2027: the schedule, made a quarter of an hour
before its time, turned the stopped instance on by itself. It acts as the
account of the shutdown, and no permission had to be given. The vendor
accepted the time, its list of days and its time zone at the first try, and
the schedule was gone seconds after it was switched off.

### Still not known, and where each is settled

| Fact | Settled in |
|---|---|
| Whether a database is removed with the instance stopped, or with a program still connected | Partly settled in step 3.5: with the programs removed first, it goes at once. Not tried: with the instance stopped, or with a program still connected; the console does neither |
| Whether the attachment to the shared network comes off as soon as the services are gone | Settled in step 3.5: yes, in less than a minute |
| What a detached address leaves in the DNS | Settled in step 3.5: nothing; the name is gone |
| Whether this organization refuses `allUsers` | It did not for the console's own service, made by hand in step 1.23. Seen again in step 3.3 if that way is chosen |
| What the rule against `default` networks does to a box that switches Compute Engine on later | Not needed: the operator decided in step 3.10 to go without the rule |

## Not confirmed, and where each is settled

| Fact | Settled in |
|---|---|
| Whether Cloud Run domain mapping has a cost; whether a custom domain on Firebase Hosting is free | Not needed: neither way was chosen (decision 55) |
| Whether the service answers behind a Worker; whether a Worker Custom Domain is offered on the Free plan | Settled in step 1.25: yes to both |
| Whether Cloud Run and Cloud SQL accept the read-only scope | A free test in step 1.13 |
| Allowed characters of a Cloud Run service name | The first free creation of step 2.7 |
| Whether a database instance without a public address can be reached by the services at no fixed cost | Read at the start of step 2.5: yes on paper, by a shared network. Settled in step 2.5: the smallest machine accepts it |
| The shape of each call that creates the shared platform (box, services, network, range and connection for the databases, shared network, instance, account and role of the shutdown, schedule, bucket, budget) | Settled in step 2.5: each was accepted at the first try |
| Whether the budget of the spending alert takes an amount with no currency and reads it in the currency of the billing account | Settled in step 2.5: the amount was accepted; the currency shows in the first alert or in the vendor's console |
| Whether a GitHub App reaches a repository it has just created | Settled in step 2.6: yes, with the app installed on all repositories. With the app installed on chosen repositories only: not needed, the console does not depend on it |
| Whether GitHub writes a file to a repository with nothing in it | Settled in step 2.6: yes |
| Whether a private repository of a personal account may call a reusable workflow of a public repository | Settled in step 2.8: yes |
| Which permission each call of the proposal asks of an app | Settled in step 2.8: the permissions the two apps already have are enough. Which call asks for which is still not written on the pages read |
| Whether GitHub takes topics without "Administration" | When the main line's protection is designed; no topic is set before |
| Whether a program leaves the network when it is written back without `vpcAccess` | The [page of the call](https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services/patch) does not say what happens to a field left out (read on 2 January 2027). The task reads the program back and does not end while it is still plugged in. Settled the first time a component leaves the database |
| Whether two addresses closed by one guest list sign their tokens for the same audience; whether a guest signed in at one enters the other without signing in again | For the second, [the vendor says yes](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/): "users only need to authenticate once to a multi-domain application". For the first, the pages name one `aud` per application and do not say it of each address (read on 2 January 2027). Settled in step 3.2: yes to both. The program, which checks the audience, opened at the second address, and the guest did not sign in again |
| What happens to an open page when the 24-hour guest session ends | Seen in step 2.9 for a guest signed out: the page stays, and the next reload shows the sign-in page. The end of the 24 hours itself was not waited for |
| Whether a job takes an image of another box as a service does; whether the image alone can be changed in a service or a job | Settled in step 2.10: yes to both. The job was changed, not run |
| Which token permissions the door needs; the tags of a Worker and of an Access application; what a detached custom domain leaves behind | The first free creation of step 2.7 |
| One Worker and one pool serving many addresses, with a list per tenant | On paper in step 2.11: possible, up to 9 tenants per environment. Settled live in the same step, with two tenants: each address has its own list. The limit of 9 was not reached |
| Whether taking an access back at GitHub also ends its renewal | Not needed: the renewal is erased from the browser at the same moment, and only the service could use it |
| Storage of workflow artifacts in a public repository | Not needed: no artifacts are kept |
| What the Material Design site says about Expressive on the web | Step 1.7 |

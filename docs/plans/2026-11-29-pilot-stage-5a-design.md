# Stage 5a, the addresses of a project: design

Status: proposed on 2026-11-29, not built. First part of stage 5 of the reference project ([DESIGN.md](../DESIGN.md) section 17): a project's components answer at addresses under the personal domain, with a certificate and behind the login. Tenants are part 5b; opening a component to the public is part 5c.

## Why

A service answers today only at the address Google gives it (`https://<service>-<hash>-uc.a.run.app`). A project needs names of its own: one for the project, and one for each other piece that is reached by itself (a site and its API). The owner's steps stay the same: declare, apply, merge, apply.

## Proven before this design (2026-11-28, by hand, at no cost)

A trial address was mapped to the service `status` of the reference project, with an unproxied `CNAME` to `ghs.googlehosted.com`, and removed afterwards.

| Fact | Result |
|---|---|
| The login of a service (IAP on the Cloud Run service) also protects the address of a domain mapping | yes: a signed-in person on the list got the page; a request with no login got IAP's redirect to Google's sign-in page and never reached the service |
| The account of the owner can map a name of the domain | yes: it is a verified owner of the domain (`gcloud domains list-user-verified`) |
| How long the certificate takes | 56 minutes from the DNS record (the documentation says about 15 minutes, up to 24 hours) |
| Cost | none |

This closes the open item of [DESIGN.md](../DESIGN.md) section 18 that asked for this test.

## Goals

- A component declared with an address answers at it, with Google's certificate and the same login as today.
- The tooling makes both pieces itself: the mapping at Google and the DNS record at Cloudflare. Nothing is clicked for an address.
- The DNS part is the definitive one: an explicit record for each hostname, made by a plugin of the DNS family, as production will need.
- Nothing is paid.

## Not in this part

- Tenants (5b), a component open to the public (5c), `hom` and `prd`.
- Removing an address (stage 6, with the other removals).
- Proxied records. Production's destination is not decided here: Google does not recommend domain mappings for production, and a load balancer has a fixed cost.

## What must never happen

- The Cloudflare key in a versioned file, in an answer, in a `+` line, in a result block, in a test fixture or in the conversation.
- A DNS record the tooling did not make being changed or removed by it.
- A service reachable without the login because of an address.

## Approaches considered

| | How | Why not, or why |
|---|---|---|
| A | One wildcard record `*.<domain>` made once by hand; the tooling makes only the mappings | No key and nothing to build for DNS, but only an intermediate: production uses other domains and proxied records, which need explicit records; development and production would work in two different ways; the DNS zone would not show which addresses exist |
| **B (chosen)** | A plugin of the DNS family makes one record per hostname, with a key of the Cloudflare account kept in a secret store | The destination: one mechanism for every environment, the zone is the inventory, and the reference project proves the DNS family |
| C | The tooling asks the owner to create each record by hand | A manual step for each address and each tenant, forever |

Chosen by the owner on 2026-11-28, with the key kept in Google's Secret Manager rather than in a file of the machine (it works on any machine where `gcloud` is signed in, and is never on a disk).

## The names

The domain is `domain` of `defaults.json`. Every address is one label under it, with the environment as its suffix ([DESIGN.md](../DESIGN.md) section 6.1):

| Declared on the component | Address | Example |
|---|---|---|
| `"address": "project"` | `<project>-<environment>.<domain>` | `pilot-dev.aleogr.dev` |
| `"address": "component"` | `<project>-<component>-<environment>.<domain>` | `pilot-status-dev.aleogr.dev` |
| no key | only the address Google gives the service, as today | |

- At most one component of a project has `"address": "project"`. Tenants (5b) hang under that address.
- The key needs `cloud` and `environments`, as `database` does. It applies to every environment of the project (only `dev` exists).
- `project-declare component=<name> address=project|component|no` sets and removes it. The key is additive: no new version of the declaration.
- The hostname is never declared: the tooling derives it. This replaces the `host` key of the example in section 6.1.
- A derived label is at most 39 characters by the rules the names already have, so no rule of length is added.
- **Two projects cannot take the same name.** The project `pilot-status` with `"address": "project"` and the component `status` of `pilot` with `"address": "component"` derive the same label. The record's comment names its project (`aleogr:<project>`), so a record of another project is `needs attention`, never this project's; and Google refuses a mapping of a name mapped in another GCP project.

## The two pieces of an address

1. **The mapping** (Google): `gcloud beta run domain-mappings create --service=<service> --domain=<host> --region=<region> --project=<project id>`. It needs no API beyond the ones a project has. Google issues the certificate once the DNS record exists.
2. **The record** (Cloudflare): a `CNAME` named `<host>` to `ghs.googlehosted.com`, **unproxied**, TTL automatic, with the comment `aleogr:<project>`. The comment marks a record the tooling made, and for which project.

The mapping is made first: a name that resolves before its mapping exists shows Google's error page.

**The certificate is not waited for.** A run that creates an address ends when both pieces exist. Until the certificate is issued the plan shows the address as waiting, with no action, and a line that says it can take an hour or more and that `/aleogr:project-plan` shows when it is ready. No command sleeps for it.

## What is new

### The plugin `aleogr-dns-cloudflare`

The seventh plugin, built like the others: a command `bin/aleogr-dns-cloudflare`, modules in `scripts/skills/`, its copy of the shared module, shells as skills. It ships no MCP server ([DESIGN.md](../DESIGN.md) section 2 listed one; commands cannot use it).

| Skill | What it does |
|---|---|
| `cloudflare_zone-describe` | reads whether the key is stored, is accepted by Cloudflare and reaches the zone of the domain; read-only |
| `cloudflare_record-describe` | reads the record of a hostname: missing, as the tooling makes it, or something else; read-only |
| `cloudflare_record-add` | `mode=plan` and `mode=apply`: creates the record when the name has none; never changes or removes one |

- **How it talks to Cloudflare:** `curl` to `https://api.cloudflare.com/client/v4/…`, run and printed like every provider command. The key goes to `curl` on its standard input (`--config -`), never in its arguments, so it is in no `+` line and in no process list. The tests get a fake `curl` beside the other fakes, which also records what it was given on standard input; fixtures hold only a visibly fictitious key.
- **How it gets the key:** `gcloud secrets versions access latest --secret=<name> --project=<shared project id>`. Its output is held as a hidden value: never printed, never in a result, never in an error's text. The secret's name is in `defaults.json` (`platform.dns.secret`, `cloudflare-dns`).
- **What the shared module gains for this** (it has none of it today: a command's standard input is closed, its output is plain text, and the table of reads is one for every plugin):
  - a read or write shape may be limited to one plugin's command, so `gcloud secrets versions access` and every `curl` shape exist only in `aleogr-dns-cloudflare`; in every other command they are refused as an unknown command is;
  - a command's output may be captured hidden: the caller gets a hidden value, and the text kept for messages is empty;
  - a command may be given a standard input, and only one the runner builds itself: for `curl`, exactly one line, the header that carries the key. A module cannot pass text of its own, so the input cannot name another address, method or output file. The key is stripped of the newline of the owner's paste and refused unless it is only letters, digits, `_` and `-`.
- **What the allowlists accept:** reads: `GET /zones?name=<domain>` and `GET /zones/<id>/dns_records?name=<host>`; one write, only in `cloudflare_record-add mode=apply`: `POST /zones/<id>/dns_records` with a body that is exactly the record above. No `PUT`, `PATCH` or `DELETE` exists in the plugin.
- A name that already has any record that is not the tooling's (another type, another target, proxied, or a comment that is not `aleogr:<this project>`) is `needs attention`: the answer says what was found and that it is fixed by hand. The tooling never takes over a record.

### In `aleogr-cloud-gcp`

| Skill | What it does |
|---|---|
| `gcp_address-describe` | reads the domain mappings of the project's services: missing, mapped to the declared service with the certificate ready or pending, or mapped to something else; read-only |
| `gcp_address-setup` | `mode=plan` and `mode=apply`: creates the mapping of each declared address that has none; never deletes or replaces one |

- The commands are `gcloud beta run domain-mappings describe|list|create`; the beta commands are in Cloud Shell. An address is ready when the mapping's condition `Ready` is `True`.
- **A mapping is made only for a service whose login is on** (as `gcp_deploy-describe` reads it): an address never reaches a service that the security pass has not closed.
- A mapping of the name to another service is `needs attention`, fixed by hand (a mapping cannot be changed, only deleted and created, and the tooling deletes nothing yet).

### The platform: the key

The key is a resource of the shared platform, prepared once.

- `defaults.json` gains `platform.dns` (`provider`: `cloudflare`, `secret`: `cloudflare-dns`) and `secretmanager.googleapis.com` among the shared project's services.
- **`platform-plan` gains a row `dns`**, after `login`: `ready` / `none` when the key is stored and Cloudflare accepts it for the zone; `not prepared` / `prepare` when the secret or its value is missing; `refused` / `fix by hand` when Cloudflare refuses the key or the zone is not reached.
- **Who creates the secret:** two skills of `aleogr-cloud-gcp`, as an orchestrator writes nothing itself: `gcp_secret-describe` (whether the secret exists and has an enabled version; it never reads a value) and `gcp_secret-setup` (`mode=plan` and `mode=apply`: creates the empty secret, `gcloud secrets create`, automatic replication; never adds, reads or destroys a version). The API is enabled by `gcp_services-enable`, as the others.
- **`platform-apply`** invokes them, then ends `pending` with a `DNS` section, as it does for the login: the steps to create the token in Cloudflare's dashboard (permission to edit DNS, limited to the one zone, written page by page), and the one command the owner types in a terminal to store it (`gcloud secrets versions add <name> --data-file=-`, the value pasted at its prompt). The value never passes through a skill or the conversation.
- The `DNS` section is printed after the `Login` section, and both may be pending in one run: neither stops the other, and the run's carried file holds the `dns` step as it holds the `login` one.
- **The token's permissions** are two, both limited to the one zone: read the zone and edit its DNS. Whether the reads below work with exactly those is proven by the real run of 5a-1, whose `cloudflare_zone-describe` makes them; the zone's id is found by the domain's name on every run and is written nowhere.
- The platform's orchestrators check the DNS plugin's command with the others before their first read; a plugin that is not installed ends the run with the fixed sentence that names it.
- **Who can read it:** only the owner's account. No service account and no workflow is granted the secret: addresses are made by the owner's run, never by CI.
- **Cost:** none. Secret Manager charges nothing for up to six active versions and ten thousand reads a month on a billing account; this is one version and a few reads per run.

### In the orchestrator

- **`project-plan`** gains a row `addresses` after `services`, only for a declaration that has a component with `address`:
  - `as declared` / `none`;
  - `missing: <hosts>` / `create` (a mapping or a record is missing);
  - `waiting for the certificate: <hosts>` / `none`, with the line under the table;
  - `needs attention: <hosts>` / `fix by hand`;
  - `waits for the DNS key` / `prepare the platform` while the platform's row `dns` is not `ready` (the line names `/aleogr:platform-plan`);
  - `not checked until the services exist` while a declared service is missing.
- **`project-apply`** makes the row after the services, under the run's `confirm=yes`: `gcp_address-setup mode=apply`, then `cloudflare_record-add mode=apply` for each host. Its answer lists the project's addresses with the ones Google gives.
- The plugin is installed per project like the others; a project with no `address` runs no `curl` and reads no secret.

## Known limits

- A new address takes up to an hour or more to answer, by Google's issuing of the certificate.
- The names of a project's addresses become public the moment a certificate is issued (certificate logs are public). The services stay behind the login.
- The DNS plugin reads its key with `gcloud`: a project on Cloudflare DNS needs the Google platform for the key. A second cloud would need another secret store.
- Google calls domain mappings a preview feature, with added latency. Accepted outside production.
- Nothing removes an address: the answer of a `needs attention` names what to remove by hand.

## Two parts, two pull requests

- **5a-1, the platform's key:** the plugin with `cloudflare_zone-describe`, the fake `curl`, the hidden read of the secret, `defaults.json`, the row `dns` and the `DNS` section of the platform's orchestrators. Real run: `platform-apply` creates the empty secret; the owner creates the token and stores it; `platform-plan` shows `dns` `ready`.
- **5a-2, the addresses:** the key `address` and `project-declare`, the two record skills, the two address skills, the row `addresses`, the apply. Real run in the reference project: `admin` with `address=project` and `status` with `address=component`, declared, proposed, merged, applied; later a plan shows both `as declared`; both pages open with the login, and a request with no login is refused at both.

## Tests

As since the scripts: every rule by free tests (scenarios in the direct mode, unit tests, golden commands for each write, the allowlists refusing what no skill names); at most ten model scenarios per part, once, for the new shells. Added for this stage: unit tests that the key is in no output, no `+` line and no error text, whatever `curl` or `gcloud` answers.

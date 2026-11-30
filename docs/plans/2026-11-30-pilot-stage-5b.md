# Stage 5b, the tenants of a project: plan

Builds [the design](2026-11-30-pilot-stage-5b-design.md), over stage 5a. No new write: a tenant's address is one more host of the row `addresses`.

## What every task obeys

- The two writes of stage 5a keep their exact shapes; nothing is changed or removed in the cloud.
- A declaration with no address and no mapping found runs no `curl` and reads no secret.
- Rules by free tests; no model run by a builder. Every existing scenario passes unchanged, except where a task lists a change.

## Tasks

### 1. The declaration, the rule of names, the guards, the new read's shape

- **The declaration**: `environments.<env>.tenants`, by the design's rules (the pattern `[a-z][a-z0-9]{0,29}`, each name once, at most 20, a component with `"address": "project"` required; an empty list never written), in the rules shared by `project-declare` and `project-plan`, the schema, its README and examples (a new example), and every reader that today writes or expects `{ "dev": {} }`. `address=no` or `address=component` on the component that holds the project's address is refused while an environment has tenants.
- **`project-declare environment=<env> tenant=<name>`** adds a tenant; `remove=yes`, accepted only beside `tenant` and only as `yes`, takes it out; a name already there, or absent on a removal, changes nothing (`unchanged`). One tenant per call.
- **The hosts**: `declared_hosts` gives the components' hosts, then each environment's tenants' (`<tenant>.<project>-<environment>.<domain>`, with the service of the component that has `"address": "project"`), its tuple unchanged; a second function tells which host is which tenant's.
- **The rule of names** in the four address and record skills (`validate`): one label under the domain beginning with `<project>-`, or two, the first a tenant's name and the second beginning with `<project>-`.
- **The guards of the two writes**, in the seven copies: a first label with a `-` must begin with `<project>-`; a first label with none must be a tenant's name and the second label must begin with `<project>-`. Unit tests: a three-label host and upper case refused by the skills; a project writing another project's tenant address refused by the guard; the golden commands unchanged and proven again for a two-label host.
- **The shape of the new read**, of `aleogr-dns-cloudflare` only: `curl` `GET https://api.cloudflare.com/client/v4/zones/<zone id>/dns_records?comment.exact=aleogr:<project>&per_page=100`, matched in full.

### 2. The two reads of what is no longer declared

- `gcp_address-list projectId= region=`, read-only (`aleogr-cloud-gcp`): the one `list`; result: each mapping's host and service, sorted by host. A failed or unreadable answer is `failed`, never an empty list.
- `cloudflare_record-list projectId=<shared project id> secret= domain= project=`, read-only (`aleogr-dns-cloudflare`): the key, the zone, the one read; result: each record whose comment is exactly `aleogr:<project>`, with its name and type, sorted by name; a key not ready is said as the other record skills say it; more records than the page holds is `failed`.
- Shells, scenarios, unit tests (the key in no output, as the sibling skills prove it).

### 3. The orchestrator, the documents, the versions

- **`project-plan`**: the row `addresses` covers the tenants' hosts; the result block names the tenant of a host. **What is no longer declared**: `gcp_address-list` for every project with an environment whose services have no action, with or without an address; `cloudflare_record-list` only when the declaration has an address or the list found a mapping; a mapping or a record whose name is not a declared host is told in one line under the table, `Not declared any more, still there: <hosts>`, followed by what removes each (the `gcloud beta run domain-mappings delete` command for a mapping; the zone and the name for a record), and in the result block. It changes no row, no status and no `nothing to do`. Without the DNS key the line says the records were not read; a failed read of either list is a line, never a failed plan.
- **`project-apply`** makes each missing host's mapping, then its record, also while another host needs attention; a host that needs attention is never passed to a write.
- **The sentence of an address that needs attention** is printed once in an answer.
- Documents: DESIGN 6.1 (tenants as built; a new address takes about an hour), 11.6 (the key), 12 and 12.2, 10.4 (the guards' rule, the new read), 15 (counts), 17 (5b built), 18 (the real run of 5b open; the two answers not seen for real; no tenant removed from the cloud); CONTRACTS (`address-list`, `record-list`); READMEs; versions and the marketplace.

Tasks run one after the other.

## After the build

One review (writes that should not happen with two-label hosts; the reads' failures; the hold rule relaxed without a host that needs attention ever being written). At most five model scenarios, once. The pull request. The real run of the design.

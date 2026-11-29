# Stage 5a-2, the addresses of a project: plan

Builds part 5a-2 of [the design](2026-11-29-pilot-stage-5a-design.md), over part 5a-1 (built and run): a component declared with an address answers at it, behind the login, with both pieces made by the tooling.

## What every task obeys

- Everything of the design's "What must never happen". The key is read only as part 5a-1 built it.
- No command waits for a certificate.
- The tooling creates a mapping and a record and never changes or removes one.
- Rules are proven by free tests; no model run by a builder. No existing scenario's expectation changes except where a row or an argument is added, each listed.

## The names, fixed for every task

- `host(project, component, address, environment, domain)`: `"project"` gives `<project>-<environment>.<domain>`; `"component"` gives `<project>-<component>-<environment>.<domain>`.
- The record: type `CNAME`, name `<host>`, content `ghs.googlehosted.com`, `proxied` false, `ttl` 1, comment `aleogr:<project>`.

## Tasks

### 1. Foundation: the declaration and the shapes

- **The declaration.** The key `address` of a component (`"project"` or `"component"`), by "The declaration's rules" kept identical in `project-declare` and `project-plan`, and in the schema and its examples: it needs `cloud` and `environments`; at most one component has `"project"`; any other value is refused. `project-declare component=<name> address=project|component|no` sets and removes it (`no` removes the key; absent is never written), with the cycle of a change as `database` has. A shared function gives the hosts of a declaration.
- **The shapes**, in the seven copies of the shared module:
  - reads of `aleogr-dns-cloudflare` only: `curl` `GET https://api.cloudflare.com/client/v4/zones/<zone id>/dns_records?name=<host>` (`<zone id>`: 32 hexadecimal digits);
  - one write, of the skill `cloudflare_record-add` only: `curl --disable --silent --show-error --max-time 30 --config - --request POST --header "Content-Type: application/json" --data <body> https://api.cloudflare.com/client/v4/zones/<zone id>/dns_records`, where `<body>` must be, parsed as JSON, exactly the record above for a host and a project of valid form; with `bearer`, as the reads;
  - reads, global: `gcloud beta run domain-mappings describe --domain=<host> --region=<region> --project=<id> --format=json` and `gcloud beta run domain-mappings list --region=<region> --project=<id> --format=json`;
  - one write, of the skill `gcp_address-setup` only: `gcloud beta run domain-mappings create --service=<service> --domain=<host> --region=<region> --project=<id>`.
  - Unit tests of each refusal (`delete`, `--force-override`, `PUT`/`PATCH`/`DELETE`, a body with `proxied` true, another content, another type, an extra key, a host outside the form).
- The fake `curl` answers a `POST` by response files as it answers a `GET`, and logs the body.

### 2. `aleogr-cloud-gcp`: `gcp_address-describe` and `gcp_address-setup`

- `gcp_address-describe projectId= region= addresses=<host>=<service>[,...]`, read-only: one `describe` per host. Per host: `missing`; `ready` (mapped to that service, condition `Ready` `True`); `waiting` (mapped to that service, not ready); `other` (mapped to another service). A failed read is `failed`.
- `gcp_address-setup` with the same arguments and `mode=plan|apply`: for each `missing` host, only when its service exists with its login on (as `gcp_deploy-describe` reads it; otherwise that host is `blocked`, with one sentence, and nothing is created for it), the one `create`. `already exists in this region` after a failed create is read again. A create refused because the name is mapped elsewhere, or for any other reason, is `failed` for that host with a fixed sentence, and the others go on.

### 3. `aleogr-dns-cloudflare`: `cloudflare_record-describe` and `cloudflare_record-add`

- `cloudflare_record-describe projectId=<shared project id> secret= domain= project=<name> hosts=<host>[,...]`, read-only: the key, the zone (once), then one read per host. Per host: `missing` (no record of any type at the name); `ready` (exactly one record, the one above, with this project's comment); `other` (anything else: another type, another content, proxied, another or no comment, more than one record). A key `not stored` or `refused` is said once, as `cloudflare_zone-describe` says it, with no host read.
- `cloudflare_record-add` with the same arguments and `mode=plan|apply`: for each `missing` host, the one `POST`; then the host is read again. It never touches a host that is `other`.
- The zone's id, Cloudflare's messages and the key are in no output.

Tasks 2 and 3 run at the same time, after task 1. Only task 2 edits the shared module in that round, and only if a shape of task 1 proves wrong.

### 4. The orchestrator, the documents, the versions

- `project-plan`: the row `addresses`, after `services`, only when a component has `address`, with the states of the design; it reads `gcp_address-describe` and `cloudflare_record-describe` (both read-only), the shared project found as the database's rows find it. A host is `as declared` only when its mapping is `ready` and its record is `ready`; `waiting for the certificate` when both exist and the mapping is not ready, with the line under the table.
- `project-apply`: after the services, under the run's `confirm=yes`: `gcp_address-setup mode=apply`, then `cloudflare_record-add mode=apply`, each only for what the plan says is missing; the last plan decides the answer. The answer lists each address beside the address Google gives its service. A run in more than one command carries nothing new: a continuation plans again.
- The plugin `aleogr-dns-cloudflare` joins the commands the project's orchestrators check, only for a declaration with an address.
- Documents: DESIGN sections 6.1, 6.2, 6.3 (the last bullet), 11.5, 11.6, 12, 12.2 (the order), 15, 17, 18 (the real run of 5a-2 open; no removal of an address); CONTRACTS (the dns family's `record-describe` and `record-add`, the cloud family's `address-*`); the READMEs; versions and the marketplace.

## After the build

One review of the whole part (the key's paths, each write against this plan, that nothing is changed or removed, that an address is never made for a service without its login). At most five model scenarios, once. The pull request. Then the real run in the reference project, one command at a time: `admin` with `address=project` and `status` with `address=component`, declared, proposed, merged, applied; a plan about an hour later shows both `as declared`; both pages open with the login and a request with no login is refused at both. No cost.

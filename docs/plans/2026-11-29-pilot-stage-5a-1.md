# Stage 5a-1, the platform's DNS key: plan

Builds part 5a-1 of [the design](2026-11-29-pilot-stage-5a-design.md): the plugin of the DNS family with its one read, the key kept in Secret Manager, and the row `dns` of the platform. No address is made yet (part 5a-2).

## What every task obeys

- The key is in no output, no `+` line, no result, no error text and no versioned file. A fixture holds only the fictitious key `fixture-key-000000000000000000000000`.
- Python 3.9 grammar, standard library only. The shared module is byte-identical in the seven plugins.
- Rules are proven by free tests: scenarios in the direct mode, unit tests, golden commands for each write. No model run by a builder.
- No existing scenario's expectation changes, except where a task below says a row is added.

## Tasks

### 1. Foundation: the shared module, the plugin's skeleton, the fake `curl`

Files: `plugins/*/scripts/aleogr_common.py` (seven copies), `plugins/aleogr-dns-cloudflare/` (`.claude-plugin/plugin.json`, `bin/aleogr-dns-cloudflare`, `scripts/`, `README.md`), `marketplace.json`, `tests/bin/curl`, `tests/bin/fake-cli`, `tests/run.sh`, `tests/run-direct.sh`, `tests/unit/`.

- `curl` joins `PROVIDER_TOOLS`.
- **Reads limited to one plugin.** A table `PLUGIN_READS = {"<command>": {"<tool>": [shapes]}}` beside `READS`; `read_refusal(argv, plugin=None)` looks at `READS`, then at the shapes of `plugin` only. Every caller passes the running command's name. Entries, all of `aleogr-dns-cloudflare`:
  - `gcloud secrets versions access latest --secret=<name> --project=<project id>`, those arguments exactly, in that order (`<name>`: `[a-z][a-z0-9-]{0,62}`);
  - `curl --silent --show-error --max-time 30 --config - --request GET <url>`, those arguments exactly; `<url>` is `https://api.cloudflare.com/client/v4/zones?name=<domain>` (part 5a-2 adds the records' URL and the one `POST`).
- **A hidden output.** `ctx.read_secret(argv) -> (Completed, Hidden or None)`: runs a read whose standard output is never kept as text. On exit 0 the caller gets `Hidden(<output without its final newline>, "<key>")` and a `Completed` whose `out` is empty; otherwise `None` and the command's error text. `gcloud secrets versions access` is refused by every other runner call, so the value cannot be read as plain text.
- **A standard input the runner builds.** `ctx.read(argv, bearer=<Hidden>)` (and the same on the writing runner): the command gets exactly one line on standard input, `header = "Authorization: Bearer <key>"`. A `curl` shape is refused without `bearer`, and `bearer` is refused for any other tool. A key that is not `[A-Za-z0-9_-]{20,200}` is refused before anything runs, with a message that does not show it.
- Unit tests: each refusal above; that the key appears in none of: the `+` line, `Completed.out`, `.err`, `.text`, `str()`/`repr()` of anything returned, an exception's text, the result block, when the fake `curl` and `gcloud` succeed, fail, or echo their input.
- The plugin's skeleton answers `--suite`, `--has`, and exit 64 for every skill. The test of equal copies counts seven.
- The fake `curl`: logs `curl <arguments>` and, when it was given a standard input, ` <<< <the input>`; answers by response files keyed as the other tools are. The direct mode puts the new plugin's `bin/` on the `PATH`.

Produces for the next tasks: `ctx.read_secret`, `bearer=`, `PLUGIN_READS`, the fake `curl`'s log and response rules, written in its report.

### 2. `aleogr-cloud-gcp`: the secret's container

Files: `scripts/skills/gcp_secret_describe.py`, `gcp_secret_setup.py`, their shells, the read and write shapes in the shared module (asked of task 1's owner through the report when a shape is missing), scenarios `secret-*`, unit tests.

- `gcp_secret-describe projectId=<id> secret=<name>`, read-only: `gcloud secrets describe <name> --project=<id> --format=json`, then, when it exists, `gcloud secrets versions list <name> --project=<id> --filter=state:ENABLED --limit=1 --format=json`. Result field `secret`: `missing` (not found, or the API is off), `empty` (no enabled version), `stored`. Any other failure is `failed`. It never runs `versions access`.
- `gcp_secret-setup projectId=<id> secret=<name> mode=plan|apply`: one write, `gcloud secrets create <name> --project=<id> --replication-policy=automatic --labels=aleogr-platform=shared`, only when `missing`. While no version is enabled the result carries the item `value`, whose `how` is `gcloud secrets versions add <name> --project=<id> --data-file=-`. It never adds, reads, disables or destroys a version.

### 3. `aleogr-dns-cloudflare`: `cloudflare_zone-describe`

Files: `scripts/skills/cloudflare_zone_describe.py`, its shell, scenarios `zone-describe-*`, unit tests.

- `cloudflare_zone-describe projectId=<shared project id> secret=<name> domain=<domain>`, read-only: the key by `ctx.read_secret`, then the one `curl` read with `bearer`.
- Result field `key`: `not stored` (the secret or an enabled version is missing); `ready` (Cloudflare answers `"success": true` with exactly one zone of that name); `refused` (Cloudflare answers `"success": false`, or no zone). An answer that is not JSON, a `curl` that fails, a secret that cannot be read for another reason: `failed`, with a sentence that shows nothing of the answer.
- The zone's id is in no output.

Tasks 2 and 3 run at the same time, after task 1.

### 4. The orchestrator, the documents, the versions

Files: `plugins/aleogr/defaults.json`, `scripts/skills/platform_plan.py`, `platform_apply.py`, their shells, scenarios `platform-*`, unit tests; `docs/DESIGN.md`, `docs/CONTRACTS.md`, `docs/PROVIDER-FACTS.md`, `docs/cloud-shell.md`, the READMEs of the plugins and of the tests; every `plugin.json` version and `marketplace.json`.

- `defaults.json`: `platform.dns` = `{ "provider": "cloudflare", "secret": "cloudflare-dns" }`; `secretmanager.googleapis.com` joins `platform.shared.services`.
- `platform-plan`: the DNS command joins the commands checked before the first read. The row `dns`, last, after `login`: `not checked, will be checked after the project exists` / `prepare`; `not prepared` / `prepare` (`gcp_secret-describe` says `missing` or `empty`, or the zone read says `not stored`); `ready` / `none`; `refused` / `fix by hand`, with a line under the table that says the key stored is not accepted for the domain and names the `DNS` section of `/aleogr:platform-apply`. A read that failed: `not checked` / `prepare`.
- `platform-apply`: after the login's step, `gcp_secret-setup mode=apply` when the row says `prepare`; then, while the key is not `ready`, the run ends `pending` with the section `DNS` after `Login`: the steps to create the token (a custom token; permissions Zone, Zone, Read and Zone, DNS, Edit; zone resources: only the domain), the command that stores it, typed in a terminal, and `/aleogr:platform-plan` to check. Neither pending section stops the other; the carried file holds the `dns` step beside `login`, validated as the rest.
- Existing platform scenarios gain the row and, where the platform was complete, stay `nothing to do` with responses for the new reads.
- Documents: DESIGN sections 2 (the seventh plugin, no MCP server), 6.1 (the declaration's example), 6.8 (the key), 10.4 (the three additions to the runner), 12, 15, 17, 18 (the trial's item closed; the real run of 5a-1 open); PROVIDER-FACTS (the trial's facts); `cloud-shell.md` (installing the seventh plugin).

## After the build

- One review of the whole part, by a fresh agent: the key's paths first, then every write against this plan.
- At most five model scenarios, once: the new shells relay their command's answer.
- The pull request, then the real run, one command at a time: update the plugins and install the seventh. The platform exists and lacks only the Secret Manager API, so `/aleogr:platform-plan` shows `services` `missing: secretmanager.googleapis.com` / `update`, the switch and the instance as they are (`ready`; `exists, stopped`), `dns` `not prepared` / `prepare` with one line saying that the key waits for that API, and no cost line; `/aleogr:platform-apply confirm=yes` enables the API, creates the empty secret (waiting thirty seconds and trying again while the API just enabled does not answer) and ends `pending` with the `DNS` section, touching nothing of the database; the owner creates the token and stores it; `/aleogr:platform-plan` shows `dns` `ready` and `nothing to do`. No cost.
- The fixes of the final review (nine findings) are in `docs/DESIGN.md` sections 10.4, 12 and 18: the rows of the database wait only for the services they need; the secret's step waits for an API just enabled; `createAsked` only for an instance known to be missing; Ctrl-C without a traceback; a hidden value that cannot be pickled; `curl` without the variables that change what it trusts; the second guard of a secret's read over every word; a stored key that could not be checked sends to the plan, later.

# Stage 5c, a component open to the public: plan

Builds [the design](2026-12-03-pilot-stage-5c-design.md), over stage 5b. The way to open a service was proven by hand on 2026-12-03 ([PROVIDER-FACTS.md](../PROVIDER-FACTS.md), Cloud Run): the design stands as approved. One new write, in one exact shape.

## What every task obeys

- The one new write is `gcloud run services update <service> --no-iap --no-invoker-iam-check --region=… --project=… --quiet`, as the sibling updates are written. Nothing ever passes `--allow-unauthenticated` or adds `allUsers` or `allAuthenticatedUsers`; such a member is still removed from every service, public or not.
- Without `public=` every cloud skill behaves exactly as today: every existing scenario and unit test passes unchanged, except where a task lists a change.
- An open service is read as the hand proof showed it: no `run.googleapis.com/iap-enabled` annotation, `run.googleapis.com/invoker-iam-disabled: "true"`, the agent's `roles/run.invoker` binding absent, no public member.
- Rules by free tests (scenarios in the direct mode, unit tests); no model run by a builder.

## Tasks

### 1. The declaration

- A component's optional key `"public": true`, written only when true, in the rules shared by `project-declare` and `project-plan`, the schema, its README and examples (a new example, `with-public.json`).
- **`project-declare component=<name> public=yes|no`**: writes or takes away the key; a component already as asked is `unchanged`; `public=yes` needs `cloud` and `environments`, as `database` does, and no address. When the key is written, the answer says once that nothing is open until `project-apply` runs with `confirmPublic=<component>`.
- Scenarios and unit tests: written, taken away, unchanged, a bad value, no environment.

### 2. The cloud skills (`aleogr-cloud-gcp`) and the write's shape

- **The allowlist**, in the seven copies of `aleogr_common.py`: the new write, accepted in its exact shape only; golden command and refusals (one flag alone, a flag more, `--allow-unauthenticated`) in unit tests.
- **`gcp_deploy-describe public=<component>[,…]`**: for those components the open shape is as declared; closed is the new difference `closed`; anything in between is told as today's differences. A name in `public=` that is not in `components` is refused. The result says, for each service, whether it is open.
- **`gcp_deploy-setup public= confirmPublic= closeOnly=yes`**:
  - the security pass, first and over every existing service: for a component in `public=` whose service is exactly open it changes nothing; half open (one of the two off) or with a public member it closes whole, with no confirmation; for every other component, as today;
  - the open write, after the service exists and its other settings are as declared, only for a component in both `public=` and `confirmPublic=`; a public component closed and not confirmed ends the run `pending` with the question and the exact command; `confirmPublic=` naming a component outside `public=` is refused;
  - a missing public service is created closed by today's command, and opened in the same run when confirmed;
  - on an open service the agent is not bound again and the person running is not put on the allowed list;
  - `closeOnly=yes`: only the security pass. It needs only `projectId`, `project`, `environment`, `region`, `components` and `public`; nothing else is required or read; no service is created and no setting, binding or person is changed.
- **`gcp_address-setup public=<service>[,…]`**: for a service in the list the check before a create accepts the login on or the exact open shape; any other shape is `blocked`.
- Shells, scenarios, unit tests for each rule above.

### 3. The orchestrator (`aleogr`)

- **`project-plan`** passes the public components to `gcp_deploy-describe`; the row `services` and the lines under the table as the design writes them (opens, with every address that would answer with no login; public as declared, ending `Nothing to do.`; open and not declared, as today). A folder's declaration that takes `public` away from what the repository's copy declares public: one line saying `project-apply confirm=yes` closes the service before anything else. `Not declared, still there` ends with `For the owner, in a terminal: nothing here is run or offered by Claude Code.`
- **`project-apply confirmPublic=<component>[,…]`**: must name exactly the components the plan would open; confirms the whole plan in the place of `confirm=yes`, beside `confirmVisibility` when both are needed; without it a plan that opens ends `pending`, nothing changed in the cloud, with the line and the exact command. It passes `public=` to `gcp_deploy-setup` and `gcp_address-setup`. A proposal that declares a component public, or adds a tenant while its component is public, says in the answer and in the pull request what applying it opens, names the addresses, and says so when the component has `database`.
- **Closing at once**, as the design's three steps, before every other stop of the run; a failure stops the run, says the service may still be open and proposes nothing; a second run finds nothing to close.
- **`project-access`** leaves an open service out of a grant, in one line; `list=yes` shows it as public.
- **The shells** of `project-plan`, `project-apply` and `project-access`: after the answer, never run and never offer a command that changes or removes something the answer tells of.
- Scenarios and unit tests for each rule; the five model scenarios of the design are written here and run once, after the review.

### 4. The documents and the versions

- DESIGN 6.3 (the three sentences), 10.4 (the new write), 11.1, 11.5, 12, 17 (5c built), 18 (the real run of 5c open; the `Auto-update failed` message of Claude Code in Cloud Shell as an open item for stage 6, item 7; the limit of the security pass for stage 6, item 1); CONTRACTS; the plugins' READMEs; versions and the marketplace.

Tasks 1 and 2 touch different files and run side by side; 3 follows them; 4 last.

## After the build

One review (a service opened without the confirmation or outside `public=`; a public member left; `closeOnly` writing anything but the pass; the close at once failing silently). The five model scenarios, once. The pull request. The real run of the design.

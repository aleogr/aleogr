# Stage 5c, a component open to the public: design

Status: approved by the owner on 2026-12-03, not built. Third and last part of stage 5 ([design of 5a](2026-11-29-pilot-stage-5a-design.md), [design of 5b](2026-11-30-pilot-stage-5b-design.md), both built and run): a component declared public answers with no login, and is closed again when the declaration stops saying so.

## Why

Outside production every service is behind the login, because a public address is found by bots and each visit wakes the service ([DESIGN.md](../DESIGN.md) section 6.3). Some components cannot work that way: an API that receives a payment provider's webhooks, an API called by a mobile app. Section 6.3 already decided that such a component "is declared public in `project.json`, and only that one has no login"; nothing builds it yet, and today every skill treats an open service as a fault to repair. The first real project is an identity provider, whose sign-in endpoints must be reachable by people who are not signed in: the path has to be proven before it.

## Goals

- `project-declare` declares a component public; the cycle of a change (apply, merge, apply) opens its service, under a confirmation of its own.
- Taking the key away closes the service **at once**, before the change is even proposed: closing never waits for a merge (the owner's decision, 2026-12-03).
- Only the declared component is open. Every other service keeps the login, and an open service that is not declared public is still closed by the security pass, as today.
- The plan says, by name, every address that is or would be reachable with no login.
- Nothing with a fixed cost. An open service costs for each visit it answers, within Cloud Run's monthly free tier and bounded by the declared maximum of instances (section 6.5).

## Not in this part

- Production, which is public by definition and has its own design (stage 6, item 4).
- A component public in one environment and closed in another: the key is the component's, and `dev` is the only environment built. `hom` follows the same key when it is built.
- Opening one address of a service and not another. The login is on the service, not on the address.
- Any limit on who visits (rate limits, a firewall, the Cloudflare proxy): the cost ceilings are the protection.
- Removals (stage 6, item 1), and the destructive-command hook that comes with them.
- The message `Auto-update failed · Run claude doctor` of Claude Code in Cloud Shell: it becomes an open item of section 18, for stage 6, item 7 (where Claude Code runs). The plugins are updated by their own command, which works.

## Approaches considered

1. **Declared in the file, opened by the cycle of a change with its own confirmation, closed at once** (chosen). It is what section 6.3 says, it is how the repository's visibility already works, and the plan can tell "open as declared" from "open by mistake".
2. **A switch outside the declaration** (a command that opens and closes on the spot). Faster for a test, but the next plan would see the service as different and close it, or would need a second place that says what is public. Dropped.
3. **Open with an expiry.** It needs something scheduled, which does not exist. Dropped.

For closing, two ways were put to the owner: at once, before the pull request, or only after the merge. **At once** was chosen: closing is always the safe direction. Its price: for the minutes until the merge, the repository's declaration still says `public` while the service is closed; a run from that declaration would not reopen it without the confirmation.

## To prove by hand before the plan (free, a few minutes)

The way to open a service is read in the documentation and in the SDK's help ([PROVIDER-FACTS.md](../PROVIDER-FACTS.md)), never seen on a real service. Before the plan is written, the owner runs it by hand on the reference project's `status`, one command at a time, and closes it in the same sitting:

| To prove | How |
|---|---|
| One `gcloud run services update <service> --no-iap --no-invoker-iam-check` is accepted and opens the service | the command, then `curl` with no login |
| Both addresses (the project's and the tenant's) answer with no login, and how long it takes | `curl` from outside |
| What `describe` shows for the open service (the two annotations) | `gcloud run services describe` |
| `--iap` and then `--invoker-iam-check` (today's security pass) close it again, the login's agent is bound again and the people let in are still let in | the two commands, `curl`, the owner signs in |

If the first row fails (an organization policy, or the SDK refusing the two flags together), the design changes before anything is built, and the owner sees the change.

## The declaration

A component gets the optional key `"public": true`, written only when true (as `database`). `project-declare component=<name> public=yes` writes it; `public=no` takes it away; a component that already is as asked changes nothing. It needs `cloud` and `environments`, as `database` and `address` do. It needs no address: without one, the component is open at Cloud Run's own address. The schema, its examples (one new, `with-public.json`) and the rules of `project-declare` change together.

When `project-declare` writes the key, it says once that nothing is open until `project-apply` runs with `confirmPublic=<component>`.

## The one shape of an open service

A service declared public is as declared in exactly one shape: the login off, the invoker check off, and **no public member** in its access policy. Nothing ever adds `allUsers` or `allAuthenticatedUsers` to anything: the rule of section 6.3 stays, and such a member is still removed from every service, public or not.

A public component's service has two accepted shapes only: closed as every other service (the difference `closed`, which the open write repairs under the confirmation), or exactly open. Anything in between (one of the two off, a public member) is closed whole by the security pass first, without any confirmation, and is then `closed`.

Three sentences of section 6.3 change from "never" to "only for a component declared public, by one write": passing `--no-iap`, passing `--no-invoker-iam-check`, and "a service is never reachable without the login". `--allow-unauthenticated` is still never passed. A new service is still created closed, by the same one command; a public one is opened after it exists.

## What changes in each skill

- **`gcp_deploy-describe`** takes `public=<component>[,…]` (optional). For those components the open shape is the expected one: the login off and the agent's binding missing are not differences. A component declared public that is closed has the new difference `closed`. A component not in the list is judged as today. The result says, for each service, whether it is open.
- **`gcp_deploy-setup`** takes `public=` and `confirmPublic=` (both optional lists of components).
  - The security pass runs first, as today, over every existing service; for a component in `public=` it does not turn the login or the invoker check back on, and still removes a public member.
  - After a public component's service exists and its other settings are as declared, the one new write opens it: `gcloud run services update <service> --no-iap --no-invoker-iam-check --region=… --project=…`, accepted by the allowlist in that exact shape; the skill's own code builds it only for a service named in `public=` (the allowlist sees a command, not the run's arguments). It runs only when `confirmPublic=` holds the same component; without it nothing is opened, and the run ends `pending` with the question and the exact command, as `github_repo-configure` does for the visibility.
  - A service that is missing and declared public is created closed, by today's command, and opened in the same run when the confirmation was given.
  - On an open service, the login's agent is not bound again and the person running it is not put on the allowed list (there is no login to get through); when the service is closed again, a later run does both, as for any service.
  - `closeOnly=yes`: only the security pass, and the end. No service is created, no setting, binding or person is changed. It needs only `projectId`, `project`, `environment`, `region`, `components` and `public`; the other arguments are neither required nor read. It is what `project-apply` calls to close at once.
- **`gcp_address-setup`** takes `public=<service>[,…]` (optional). For a service in the list, the check before a create accepts the login on, as today, or the exact open shape; any other shape is still `blocked`. A service not in the list is checked as today.
- **`project-access`** leaves an open service out of a grant and says so in one line; `list=yes` shows it as public.
- **The deploy workflow** changes nothing: it passes neither login flag, so a deploy keeps whatever the service has.

## The plan and the apply

- **`project-plan`** passes the declaration's public components to `gcp_deploy-describe`. In the row `services`:
  - declared public and closed: `differs`, with the action that updates it, and one line under the table: `This plan opens <component> to the public: project-apply runs it only with confirmPublic=<component>.`, followed by every address that would answer with no login: the declared hosts (the component's and, when it holds the project's address, each tenant's), since the mappings are not read while the row has an action;
  - open as declared: no action, and one line: `Public, as declared: <component> (<addresses>). Nothing to do.`;
  - open and not declared: `differs`, as today.
  A plan made from a declaration that is changed in the folder and not merged reads no cloud, as today. When that declaration takes `public` away from a component that the repository's copy declares public, the plan says in one line that `project-apply confirm=yes` closes its service before anything else.
  The addresses are read whenever the row `services` has no action, as today; an open service as declared is no action.
- **`project-apply`** takes `confirmPublic=<component>[,<component>…]`, which must name exactly the components the plan would open. It confirms the whole plan, in the place of `confirm=yes`, as `confirmVisibility` does; a plan that also makes the repository public needs both. When the service is missing, the confirmation is asked at that plan, and one run creates the service closed and opens it. A plan that opens something runs only with it; without it the run ends `pending` with the line above and the exact command, and nothing is opened. In a confirmed run the security pass still runs before that ending (`gcp_deploy-setup closeOnly=yes`), and it can only close: a service opened by mistake does not wait for the confirmation of another one. A run that proposes the change says, in its answer and in the pull request, that applying it after the merge opens the component, and names the addresses.
- **Closing at once.** The trigger needs no read of the cloud: the folder's declaration does not declare public a component that the repository's copy (already read for the row `declaration`) declares public. Then `project-apply` under any confirmation (`confirm=yes`, or a `confirmVisibility` or `confirmPublic`, which confirm a plan in its place), right after its first plan and its check of the tools, and **before every other stop of the run** (a pull request waiting for the merge, a folder to fix, a visibility to confirm):
  1. reads the GCP project of the environment (`gcp_environment-describe`, by its labels);
  2. runs `gcp_deploy-setup closeOnly=yes mode=apply` with the folder's components and `public=`;
  3. says what was closed, and goes on with the run as usual (it proposes the change, or says which pull request waits).

  A project that is not found (it may not exist yet, or the active account may not see it) does not stop the run: nothing is closed there, and the answer says that the service may still be open. If the project cannot be read or a command of the pass fails, the run stops there, says that the service may still be open, and proposes nothing: running it again tries again. A run with the pass already done finds nothing to close and changes nothing. This is the only write to the cloud a run makes from a declaration that is not merged; it can only close.
- **A tenant added while its component is public**, or an address given to a component that is already public, is one more open address: the proposal says so.
- **A public component the folder's declaration no longer has** (removed or renamed) is not closed by this part (known limit, below): the plan says so in one line, for the owner, and the proposal says it in its answer and in the pull request.

## What the screen says, and what Claude Code does with it

In the run of 2026-12-03 the plan listed a mapping and a record no longer declared, with the command that removes the mapping, and Claude Code in auto mode offered by itself to run it. The tooling removes nothing, but an offer made around it is outside every allowlist. From this part on:

- A line that tells of something the tooling leaves to the owner says so in the line itself. `Not declared, still there` ends with: `For the owner, in a terminal: nothing here is run or offered by Claude Code.` The public line ends with `Nothing to do.`
- The shells of `project-plan`, `project-apply` and `project-access` gain one rule: after the answer, never run and never offer a command that changes or removes something the answer tells of.
- The hook that blocks destructive commands (section 13.1) is the guard that does not depend on the model; it comes with the removals, stage 6, item 1. Until then this is a rule of text, tested by one model scenario.

## Known limits

- **The security pass covers the declared components only**, today and after this part (it was written as "every service of the project", and the code goes over the components it is given). A component declared public and then taken out of the declaration by hand, or renamed, leaves its service open with nothing reading it. Nothing removes a component yet; the removal of a component (stage 6, item 1) closes its service first, and brings the read of the services no longer declared, as stage 5b did for the addresses.
- **A declared public service opened by hand is "as declared"**: the confirmation guards the tooling's own write, and the merged declaration is what says the service may be open.
- **The confirmation is an argument.** As with the repository's visibility, a model that adds `confirmPublic=` by itself would pass it. What holds it is the declaration (the service must be declared public in a merged file), the rule of the shells below, and, from stage 6, the hook.
- An open component that uses the database serves its `/db` check to anyone. The proposal's line says so when the component has `database`.
- Between the plan and the create of an address, a service can change: the open shape accepted by `gcp_address-setup` is exact, so a service half open is `blocked`, as today.
- Whether the people let in survive an opening and a closing is proven by hand first (above) and again by the real run.
- The names of the addresses were public already (certificate logs); now their content is.

## Build and tests

Rules are proven by scenarios in the direct mode and by unit tests. At most five model scenarios, run once: the plan with an open component as declared (nothing is offered), the orphan line (nothing is offered), `project-apply` without the confirmation, the open with the confirmation, and the close at once. `DESIGN.md` sections 6.3, 10.4, 11.1, 11.5, 12, 17 and 18, `CONTRACTS.md` and `PROVIDER-FACTS.md` are updated by the build.

## Real run

In the reference project, by the owner in Cloud Shell, one command at a time, opened and closed in the same day. No new certificate is needed, so nothing waits an hour.

1. `project-declare component=status public=yes`; `project-apply confirm=yes` proposes; the owner merges.
2. `project-apply` ends with the question; `project-apply confirmPublic=status` opens.
3. From outside, with no login: the project's address and the tenant's answer the status page; the `admin` address still answers the login's redirect.
4. `project-plan`: everything as declared, with the public line; Claude Code offers nothing.
5. `project-declare component=status public=no`; `project-apply confirm=yes` closes at once and proposes. From outside: both addresses answer the login's redirect again, before the merge.
6. The owner merges; `project-plan` is clean; `project-access list=yes` shows the people as before; the owner signs in.

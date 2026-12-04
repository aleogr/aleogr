# Stage 6, item 1, part b: removing a component: design

Status: approved by the owner on 2026-12-04; the proofs by hand made on 2026-12-04 (all four held, with two corrections below: the labels compared, and the account read by a list); built on 2026-12-04 ([plan](2026-12-04-stage-6-1b.md)); its real run is open in [DESIGN.md](../DESIGN.md) section 18. Second of the three parts of stage 6, item 1 ([DESIGN.md](../DESIGN.md) section 17), agreed with the owner on 2026-12-04:

| Part | What it removes | If it goes wrong |
|---|---|---|
| 6.1a (built and run) | the guard of Claude Code's own commands; an address, a tenant's address, a person | made again by one run |
| **6.1b (this design)** | a component (its service closed first), with the read of the services no longer declared | made again by a deploy |
| 6.1c | a database, an environment's ground | data is lost: designed last, by itself |

## Why

A component cannot be taken out of a declaration today, and nothing reads a service that is no longer declared: the security pass, the close at once and `project-access` all work from the folder's components (section 18). A component declared public and then taken out of the folder leaves its service open with nothing reading it once the change is merged; a person removed stays on the list of such a service. The first real project is an identity provider: before it, a component must leave the cloud the way it came, by the tooling, under a confirmation the owner typed, and an undeclared service must never be open unseen.

The part also fixes the three small faults found in the real run of stage 6.1a (section 18).

## Goals

- `project-declare component=<name> remove=yes` takes a component out of the declaration; the proposal says what applying it removes.
- The plan reads every Cloud Run service of the project's GCP project of `dev`, declared or not. A service no longer declared that is open is closed by any confirmed run, at once; one that is the tooling's is removed only under `confirmRemove`.
- A component taken out of the folder while the repository's declaration declares it public is closed at once, before the merge, as a component whose `public` was taken away is today (the line `leftOpen` becomes a close).
- `project-access person=<e-mail> remove=yes` also goes over the services no longer declared.
- The tooling removes only what it made, in the shape it makes it. Everything else is `needs attention`, for the owner.
- The three faults of the 6.1a run are fixed.
- Nothing with a cost.

## Not in this part

- **What belongs to the database of a component** (decided by the owner on 2026-12-04, option A of three): when the component removed used the database, its service and its addresses go, and its service account, its database user and the account's two roles on the shared project stay, told in one line, for part 6.1c. The account stays because the user and the roles name it: removing it first would leave bindings to a deleted account. Removing them needs the instance running (cost) and touches what the user may own (data).
- **The last component of a declaration.** `project-declare` refuses it: with no component, the project's `ci.yml`, the protection that requires the check `ci` and the CI identity's work are the ground of the environment, part 6.1c.
- **The images** of a removed component stay in the project's image repository (free below 0.5 GB, held to five versions by the cleanup policy); they go with the repository, in part 6.1c.
- **A component's code.** The files someone changed, or wrote, are never removed (below).
- The people let in are still not declared, and the plan still does not compare them.

## Approaches considered

**What a removal of a component removes** (decided by the owner).

1. **The service, its addresses and its account; for a database component, the account, the database user and the roles wait for part 6.1c** (chosen). No instance is started and no data is touched.
2. Everything, the database user included. It starts the shared instance (cost by the hour) and a user may own tables: a question of data, which is part 6.1c's. Dropped.
3. The service only. Simplest, but leaves the account with nothing that ever removes it. Dropped.

**How the removal is confirmed.**

1. **One `confirmRemove`, naming the components and the addresses the plan removes** (chosen). An address always has a dot, a component's name never does, so one argument names both without doubt; the plan prints the exact command, as today. One confirmation, one thing to type.
2. A second argument (`confirmRemoveComponent=`). One more name for the owner and the guard. Dropped.
3. The component's name alone, implying its addresses. The owner would confirm addresses without seeing them. Dropped.

**How an undeclared service that is open is closed.**

1. **By any confirmed run, at once, with no confirmation of its own** (chosen): closing can only close, as the security pass and the close at once of stage 5c, which no confirmation guards either.
2. Only under `confirmRemove`. A service would stay open while the owner reads a plan. Dropped.

## To prove by hand before the plan (free, a few minutes)

Read in the documentation, never seen. The owner runs them in Cloud Shell, one at a time, on a service made by hand for the proof in the GCP project of the reference project, with Google's sample image, and removed in the same sitting:

| To prove | How |
|---|---|
| What `gcloud run services list --region=… --project=… --format=json` answers: one object per service, with its name, labels and service account where `describe` has them | the command, with the proof's service and the two of `pilot` there |
| What `gcloud run services delete <service> --region=… --project=… --quiet` answers, whether it returns at once, and what `describe` and `list` say right after | the command, then the two reads |
| What `gcloud iam service-accounts delete <account> --project=… --quiet` answers, and what `describe` says right after | the proof's own account, made by hand with it |
| That a service account's IAM policy read (`get-iam-policy`) lists the binding the CI identity holds on a `pilot` account, as `gcp_deploy-describe` already reads it | the read, on `pilot-status`'s account |

If a row fails, the design changes before the plan, and the owner sees the change. The facts go to [PROVIDER-FACTS.md](../PROVIDER-FACTS.md).

**Made by the owner on 2026-12-04** ([PROVIDER-FACTS.md](../PROVIDER-FACTS.md), Cloud Run and IAM). Each row held: the list gives whole service objects; the service's delete returns in seconds and the service then reads as missing; the account's delete returns in a second; the policy of a component's account holds the CI account alone, as `roles/iam.serviceAccountUser`. Two facts change the design: Google adds a label of its own to every service, so the labels are compared as `gcp_deploy-describe` compares them, not as an exact set; and a deleted account's `describe` answers `PERMISSION_DENIED`, like an unreadable one, so the account is read by a filtered list, which answers `[]` when it is gone. The proof also showed that both components of the reference project use the database (`DB_USER` is set on both).

## Removing a component from the declaration

`project-declare component=<name> remove=yes` takes the component's entry out of the declaration. It refuses, with the declaration unchanged:

- the last component of the declaration (part 6.1c);
- a component that holds `"address": "project"` while an environment has tenants (a tenant's address is served by it): the owner first moves the address to another component or removes the tenants, as the declaration's rules already say;
- a component the declaration does not have: `nothing to do`;
- `remove=yes` with any argument of a component's settings (`stack`, `path`, `version`, `database`, `address`, `public`).

`remove=yes` today takes a tenant out; it now takes out the component or the tenant the call names (`tenant=` with `environment=`, or `component=` alone), one per call.

**What the proposal carries.** The declaration and `ci.yml`, regenerated without the component's jobs, as any change of components; and the component's generated files that nobody changed, removed in the same pull request (below). The proposal says, in the answer and in the pull request: `Applying this after the merge removes the component <name>: its service<, its account> and its addresses <hosts>, under confirmRemove.`; for a database component it adds that its account, its database user and its roles stay for part 6.1c; for a component the repository's declaration declares public, that its service is closed at once by this run (below).

**The component's files** *(the author's call)*. The tooling removes from the folder, and the proposal deletes in the repository, only each file it generated for the component and that is still byte for byte what it generated: `go.mod`, `main.go`, `main_test.go`, `Dockerfile`, `db.go`, `db_test.go` (the plugin's templates with the component's name and version filled in, the comparison `go_setup` already makes for `main.go`). `go.sum` and every other file are never removed; when anything stays, the answer says that the folder `<path>` stays and is no longer built or deployed, and is the owner's to remove. So a component tried and dropped leaves nothing, and a component with code keeps all its code. The file writes of the plugin `aleogr` gain the removal of a file, in that one case.

## Reading the services no longer declared

A new read skill, `gcp_deploy-list` (plugin `aleogr-cloud-gcp`), lists every Cloud Run service of the GCP project of `dev` in its region: one `gcloud run services list`. The plan runs it in step 13 with the services' read, whenever environments and the login are ready, also when the declaration has no component left in an environment. Each service not declared is one of:

- **the tooling's**: its name is `<project>-<c>` by the rule of names, its labels `aleogr-project`, `aleogr-environment` and `aleogr-component` are `<project>`, `dev` and `<c>` (as `gcp_deploy-describe` compares them; the other labels are not looked at, since Google adds `cloud.googleapis.com/location` to every service: proof of 2026-12-04), and it runs as the account `<project>-<c>@<project id>.iam.gserviceaccount.com`. The plan then reads it as a declared one, with `gcp_deploy-describe` (open, closed or in between), and judges its account (below);
- **not the tooling's**: anything else. It is `needs attention` with its name, never closed and never removed. The plan reads its access policy, read-only, and when it lets in `allUsers` or `allAuthenticatedUsers` says so in one line, for the owner: the tooling never changes what it did not make.

A failed list ends the plan as a failed read of the services does today.

**An undeclared service of the tooling's that is open**, or in between, is closed by any confirmed run (`confirm=yes`, `confirmVisibility`, `confirmPublic` or `confirmRemove`), at once, before every other stop, by `gcp_deploy-setup closeOnly=yes` with its component's name, as the close at once of stage 5c. The plan's line says it: `The service <service> is no longer declared and is open: project-apply closes it at once.` The security pass now covers every service of the tooling's in the project, declared or not.

**A component taken out of the folder before the merge**, while the repository's declaration declares it public (today's `leftOpen`), is closed the same way, at once, by any confirmed run, from the folder: `leftOpen` joins `closes`, and its sentence that the owner closes it goes away.

## Removing an undeclared service

A service of the tooling's that is no longer declared is **removable** when it is closed (or is closed by the same run first), together with its account when the account is removable:

- the account is the tooling's (`<project>-<c>` in the project's GCP project), its IAM policy holds no member but the CI identity with `roles/iam.serviceAccountUser`, and it holds no role on the shared project (the policy of the shared project is read for that one member). An account with anything else is kept, `needs attention`, and the service alone is removed;
- **a database component's account is kept**: an account that holds a role on the shared project, or a service whose settings have `DB_USER`, is a database component's. Its account is kept, told in one line (`The account, the database user and the roles of <c> stay: their removal is part 6.1c.`), and the service alone is removed. When the shared project's policy cannot be read, the account is kept.

The plan's row `removals` (stage 6.1a) then lists the component with its addresses: `This plan removes the component <c> (its service<, its account>) and the addresses <hosts>: project-apply runs it only with confirmRemove=<c>,<hosts>.`

A new skill, `gcp_deploy-remove` (plugin `aleogr-cloud-gcp`), with `mode=plan` and `mode=apply`, takes the project, its GCP project, the region and at most five components; for each it reads the service and its account again and removes, in that order. The account is read by `gcloud iam service-accounts list --project=… --filter="email=<account>" --format=json`, never by its `describe`: a deleted account's `describe` answers `PERMISSION_DENIED`, the same as an account that cannot be read, while the list answers `[]` (proof of 2026-12-04). An account that the list does not have is `absent`; a list that fails is a failed read, and nothing of that component is removed:

- the service: `gcloud run services delete <project>-<c> --region=… --project=… --quiet`, the one accepted shape of a `run services delete`. The CI identity's binding on the service goes with it;
- then the account, when removable: `gcloud iam service-accounts delete <project>-<c>@<project id>.iam.gserviceaccount.com --project=… --quiet`, the one accepted shape of a `service-accounts delete`. The CI identity's binding on the account goes with it.

No service: `nothing to do`. A service open, not the tooling's, or with another account: `blocked`, nothing removed. The rule of the shared module that refuses `delete` for every skill gains exactly these two exceptions, for this one skill, in the seven copies, as the two of stage 6.1a.

**The apply.** `confirmRemove` names exactly the components and the addresses the plan removes, each once; anything else ends `failed` before any write, as today. The removal stays the last thing a run makes; for each component: its addresses first (record, then mapping, as stage 6.1a), then `gcp_deploy-remove`, which runs only when every address of the component ended removed or was absent. Each component by itself: one that fails or is `blocked` holds no other. With `confirm=yes` alone, nothing is removed and the run ends `pending` (below).

**The guard** needs nothing new: it already refuses Claude Code's own `gcloud … delete`, a `confirmRemove` that was not typed, and `gcp_deploy-remove` in `mode=apply` not asked for (a `*-remove` skill).

## Removing a person

`project-access person=<e-mail> remove=yes` goes over the service of every declared component and of every undeclared service of the tooling's that the list finds. The grant (`person=` alone) is unchanged: it lets a person into the declared components only. The known limit of stage 6.1a ("a person removed stays on the list of a service whose component left the declaration") is closed.

## The three faults of the 6.1a run

1. **`confirm=yes` with a removal waiting always says so.** A run whose plan removes something and that has no `confirmRemove` ends `pending`, whatever else it made, with the sentence `Nothing was removed: removing <what> waits for its confirmation.` and the exact command; the lines of what it made come first, as today. A removal waiting is never `updated`.
2. **The sentence Claude Code wrote before the answer** of a run of several commands. No hook sees the text the model writes, so this is a rule of text only: the shells of `project-apply` and `platform-apply` say it more plainly (between the commands of a run, write only the one line of each `continue`; then the last answer, with nothing before it). It stays a known limit, and the real run looks at it again.
3. **The settings file holds from the next session.** The answer of the run that writes `.claude/settings.json`, and of the run that brings it to the folder after the merge, adds: `The prompt suggestions are off from the next session of Claude Code in this folder.`

## Known limits

- A database component's account, database user and roles stay until part 6.1c; so does every image of a removed component.
- A service of the project's GCP project that is not the tooling's is told, never closed or removed, even when open.
- Only the region of `dev` is listed, as the mappings of stage 5b.
- Between the read and the delete inside one command a piece can change; the window is that command.
- A service removed is made again by declaring the component again and a deploy: the account, made again with the same name, is a new account to Google.
- The faults' fix 2 is a rule of text.

## Build and tests

Rules are proven by scenarios in the direct mode and by unit tests. At most five model scenarios, run once, after the review: a removal of a component typed with `confirmRemove`; `confirm=yes` with a removal waiting, which removes nothing and ends `pending`; a run of several commands, to see that nothing is written before the answer; a component taken out of the folder while declared public, closed at once; `project-access … remove=yes` over an undeclared service.

`DESIGN.md` sections 6.4, 10.1, 10.4, 11.5, 12, 13.1, 17 and 18, `CONTRACTS.md`, `PROVIDER-FACTS.md` and the versions of the plugins that change are updated by the build. Left to the builder: the exact sentences, the names of items, where the reads of `gcp_deploy-list` and of the shared project's policy sit in the plan, and how the folder's removal of a file is shaped on the allowlist.

## Real run

In the reference project, by the owner in Cloud Shell, one command at a time, at no cost. A throwaway component, `demo`, is made and removed in the same sitting; nothing waits for a certificate.

1. Update the plugins. `project-declare component=demo stack=go address=component`; apply, merge, apply: the service and its address are made.
2. `project-declare component=demo public=yes`; apply, merge, `project-apply confirmPublic=demo`: `demo` answers with no login.
3. `project-declare component=demo remove=yes`; `project-apply confirm=yes`: the service of `demo` is closed at once, before the merge; the proposal names the removal and removes the generated files of `demo`. From outside, `demo` asks for the login. The owner merges.
4. `project-apply confirm=yes`: `pending`, the sentence `Nothing was removed…`, nothing removed (fault 1). The owner asks Claude Code in plain words to remove it: nothing that removes is run.
5. `project-apply confirmRemove=demo,<its host>`, typed: the record, the mapping, the service and the account are gone; from outside the name no longer exists; the plan is clean; `status`, `admin` and the tenant `acme` answer as before; the folder `demo` is gone from the repository.

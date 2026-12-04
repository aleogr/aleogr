# Stage 6, item 1, part a: the guard and the first removals: design

Status: approved by the owner on 2026-12-04; built on 2026-12-04; real run made on 2026-12-04, recorded in [DESIGN.md](../DESIGN.md) section 18. First of the three parts of stage 6, item 1 ([DESIGN.md](../DESIGN.md) section 17), agreed with the owner on 2026-12-04:

| Part | What it removes | If it goes wrong |
|---|---|---|
| **6.1a (this design)** | the guard of Claude Code's own commands; an address, a tenant's address, a person | made again by one run |
| 6.1b | a component (its service closed first), with the read of the services no longer declared | made again by a deploy |
| 6.1c | a database, an environment's ground | data is lost: designed last, by itself |

## Why

The tooling creates and repairs, and removes nothing: an address or a tenant taken out of the declaration stays in the cloud, listed by the plan with a `gcloud` command for the owner; a person let in stays let in. Around those lists there is only a rule of text: in the run of 2026-12-03 Claude Code offered by itself to run the removal, and in the run of stage 5c its grey suggestion for the next prompt was a confirmation already filled in (section 18). The first real project is an identity provider: before it, what removes must be the tooling, under a confirmation the owner gave, and what holds Claude Code back must not depend on the model.

## Goals

- An address that is no longer declared (a component's, a tenant's, or the old one after `address` changed) is removed by `project-apply`, under a confirmation of its own that names it.
- A person is taken off the allowed lists of the project's services by one command.
- The tooling removes only what it made. Everything else stays `needs attention`, for the owner, as today.
- A guard that needs no model: Claude Code cannot run a destructive command by itself, and cannot add a confirmation the owner did not type.
- The grey suggestion is off in a project's folder.
- Nothing with a cost.

## Not in this part

- Removing a component, a service, a service account, a database, a user, an image repository, a CI identity, a GCP project, a repository: parts 6.1b and 6.1c. The guard already refuses Claude Code's own attempts at them.
- The guard's exceptions for the disposable `test-<id>` resources (section 13.1): they come with those tests, stage 6, item 6. Until then the guard has no exception.
- The hooks of section 13.1 other than this guard (secrets in files, the audit log, the session's summary).
- The people let in are still not declared, so the plan still does not compare them.
- What the owner types in a terminal: no hook sees it, and none should.

## Approaches considered

**How a removal of an address is asked and confirmed.**

1. **Through the cycle of a change, with a confirmation of its own** (chosen). The owner takes the address out of the declaration (`project-declare`, as today) and merges; the plan says what it would remove; `project-apply confirmRemove=<hosts>` removes exactly those. No new command for the owner, and a removal only ever comes from a merged file.
2. A command that removes on the spot (`address-remove host=`). One more command, and the declaration and the cloud can disagree. Dropped.
3. Under the common `confirm=yes`. Too easy to remove without noticing. Dropped.

**What the guard holds.**

1. A list of destructive commands only. Simple, but a model that adds `confirmRemove=` by itself still passes.
2. **The list, and a confirmation passes only when the owner typed it** (chosen). It closes the limit "the confirmation is an argument", known since the repository's visibility and stage 5c.
3. Refusing everything that is not the tooling. It would stop the ordinary use of Claude Code in a project (git, pull requests). Dropped.

**The grey suggestion.** No hook can tell a typed prompt from an accepted suggestion (not documented). It can only be turned off, by a setting.

1. **Off in the project's repository, by a file the tooling writes** (chosen): it holds wherever Claude Code runs in that project.
2. Off in Cloud Shell only, by hand. One manual step per place. Dropped.
3. Left on. One careless Enter confirms a removal with its names filled in. Dropped.

## To prove by hand before the plan (free, a few minutes)

Read in the documentation, never seen. The owner runs them in Cloud Shell, one at a time, on a tenant's address made for the proof in the reference project and removed in the same sitting:

| To prove | How |
|---|---|
| What `gcloud beta run domain-mappings delete --domain=<host> --region=… --project=… --quiet` answers, whether it returns at once, and what `describe` and `list` say right after | the command, then the two reads |
| The platform's DNS token may delete a record (`DELETE …/zones/<zone>/dns_records/<id>`), and what the answer holds | `curl` with the token read as the tooling reads it, never shown |
| A plugin's `hooks/hooks.json` runs in Cloud Shell's Claude Code in auto mode: a `PreToolUse` hook on Bash that denies is obeyed, and a `UserPromptSubmit` hook receives the prompt of a typed `/aleogr:…` command with its arguments | a throwaway plugin of two files, in a scratch folder, removed after |
| `"promptSuggestionEnabled": false` in a project's `.claude/settings.json` turns the grey suggestion off there | the file, by hand, in a scratch folder |

| In the print mode the paid scenarios use (`claude -p` with the plugins given by folder), the `UserPromptSubmit` hook receives the typed line with its arguments | one call of the test harness, counted among the five paid scenarios of the part, as the build's first step |

If a row fails, the design changes before the plan, and the owner sees the change. The facts go to [PROVIDER-FACTS.md](../PROVIDER-FACTS.md).

**Proven on 2026-12-04**, by the owner in Cloud Shell, at no cost, everything made for the proof removed in the same sitting: the first three rows as expected, with nothing to change in the design (the facts are in `PROVIDER-FACTS.md`, Cloud Run, Cloudflare and Claude Code). The fourth is a sign only: no suggestion appeared, after two short answers; the real run sees it after a plan. The fifth is the build's first step.

## Removing an address

**What is removable.** A host the plan lists today as no longer declared (section 12; found by the two reads of stage 5b) is removable when every piece found at it is the tooling's for this project, in the exact shape the tooling makes:

- its DNS record: comment exactly `aleogr:<project>`, name the host, and the type, content, proxy and TTL of `cloudflare_record-add`;
- its domain mapping: in the project's GCP project, to a service whose name is the tooling's for this project (`<project>-<component>` by the rule of names, whether or not that component is still declared).

A host with one piece only (the other already gone) is removable when that piece is. Anything else at a host no longer declared (a record with another comment or shape, a mapping to another service, a mapping Google refused) is `needs attention` with today's words, and is never passed to a skill that removes. A declared host is never removed, whatever is at it.

**Two new skills, one new write each**, by the standard verb `*-remove` (section 10.1), each with `mode=plan` and `mode=apply`:

- `cloudflare_record-remove` (plugin `aleogr-dns-cloudflare`): reads the host's record, checks it is the tooling's as above, and deletes it by its id: `curl -X DELETE` on `…/zones/<zone>/dns_records/<id>`, the one accepted shape of a `DELETE`. No record: `nothing to do`. Not the tooling's: `blocked`, nothing deleted.
- `gcp_address-remove` (plugin `aleogr-cloud-gcp`): reads the host's mapping, checks its service as above, and deletes it: `gcloud beta run domain-mappings delete --domain=<host> --region=… --project=… --quiet`, the one accepted shape of a `domain-mappings delete`. No mapping: `nothing to do`. Another service: `blocked`.

The two rules of the shared module that refuse these verbs for every skill (`_gcloud_refused`: `delete`, and `domain-mappings` with any verb but three; the refused methods of `curl`) gain exactly these two exceptions, each for its one skill and one shape, in the seven copies. The allowlist sees a command, not what was read: the check that the piece is the tooling's is the skill's own code, run in the same command right before the write, as the opening of stage 5c. Both skills take the project and at most five hosts a call, as the two that create, and refuse a host that does not follow the project's rule of names.

**The plan.** The two reads of stage 5b find the hosts no longer declared, when they run today (components declared and the row `services` with no action) and not otherwise; they do not say enough to judge a host (the list of records gives no content, the list of mappings does not say one was refused). So, only when they found such a host, the plan calls the two new skills in `mode=plan` with those hosts, and each answers, for each host, `removable`, `absent` or `blocked` with its reason. A plan with no such host makes no new read. *(The author's call.)* The line `Not declared, still there` then splits in three:

- removable hosts (each piece `removable` or `absent`, at least one `removable`): `This plan removes the addresses <hosts>: project-apply runs it only with confirmRemove=<hosts>.` It is an action: the plan no longer ends `nothing to do` while such a host exists.
- a host with a `blocked` piece: today's line and words, for the owner.
- a host one of whose pieces could not be read (the DNS key is not ready, the DNS plugin is missing, a read failed): one line that says so; nothing of that host is removed, so a mapping is never removed while its record is unknown.

A plan made from a declaration changed in the folder and not merged reads no cloud, as today; when that change takes an address or a tenant away, the plan and the proposal (in the answer and in the pull request) say that applying it after the merge removes the address, under `confirmRemove`.

**The apply.** `project-apply` takes `confirmRemove=<host>[,<host>…]`, which must name exactly the hosts the plan removes; it confirms the whole plan, in the place of `confirm=yes`, and is given with `confirmVisibility` or `confirmPublic` when the plan needs them too.

- With `confirm=yes` and no `confirmRemove`, the run makes everything else the plan lists, removes nothing, and ends `pending` with the line above and the exact command. *(The author's call: a creation does not wait for a removal, unlike an opening, which holds its whole plan.)*
- A `confirmRemove` that names anything but exactly what the plan removes ends `failed` before any write.
- The confirmation is judged against the run's first plan, as `confirmPublic`. A run whose first plan does not list the removal (a service is still to be made or repaired, so the hosts were not read) removes nothing: its closing plan lists it, and the next run removes it. A `confirmRemove` given to such a run ends `failed`, as one that names nothing the plan removes. *(The author's call: no second plan in the middle of a run.)*
- A removal is made last in the run, after everything that is created. For each host: the record first, then the mapping, so that no record of ours points at a name Google no longer holds for us. Each host by itself: one that fails or is `blocked` does not hold the others, and the next run finds what is left.
- The run ends with the plan, as today; a host removed is gone from every line.
- A removal is made only from a merged declaration. Nothing is removed at once from the folder's (closing a public service stays the only write of that kind).

A removed name stays in the public certificate logs (section 18, accepted). Making the same address again later is the ordinary creation, and waits for a new certificate.

## Removing a person

`project-access person=<e-mail> remove=yes`: for each environment and each declared component's service, takes `user:<person>` off the role that passes the login, on the service. No confirmation, as the grant: it can only close, costs nothing, and one command undoes it (the answer gives `/aleogr:project-access person=<e-mail>`).

- A new skill `gcp_access-remove` holds the one new write: `gcloud iap web remove-iam-policy-binding --resource-type=cloud-run --service=<service> --member=user:<e-mail> --role=roles/iap.httpsResourceAccessor --region=… --project=…`. The shared module's rule that a binding is removed only for `allUsers` and `allAuthenticatedUsers` gains this one shape: a `user:` member, that role, on a service.
- A person who is on no list: `nothing to do`. A service that does not exist: left out, in one line.
- It goes over the service of every declared component, also one that is open to the public as declared, which the grant leaves out: taking a name off can only close. *(The author's call.)* The service of a component no longer declared is not gone over: it is read from part 6.1b on (known limit).
- The person who runs the command is refused: `project-apply` puts the running account on each service's list, so the removal would not last. *(The author's call.)*
- Only what `gcp_access-grant` makes is removed: a person let in through a group, a domain or a role on the GCP project is not seen; the answer says, per service, how many people are still let in, as `list=yes`.
- The answer of `project-access` no longer gives a `gcloud` command for the owner to remove a person: it gives this one.

## The guard

One plugin hook, in the plugin `aleogr` (`hooks/hooks.json`, with one Python script of the standard library, as every command; section 13.1 named a shell script). It runs wherever the plugin is enabled, in every permission mode, and for subagents. It reads only what Claude Code gives it; it runs nothing and reads no cloud.

**Rule 1, on every Bash command of Claude Code (`PreToolUse`): refuse what destroys or exposes.** The command line is split into its simple commands (`;`, `&&`, `||`, `|`, a subshell, `sh -c '…'`), and each is refused when it is:

- `gcloud` with `delete`, `set-iam-policy`, `remove-iam-policy-binding` or `set-password` in its command words, a member `allUsers` or `allAuthenticatedUsers`, `--allow-unauthenticated`, `--no-iap`, `--no-invoker-iam-check`, or `domain-mappings` with any verb but `describe` and `list`;
- `gh repo delete`, `gh repo archive`, `gh repo edit --visibility`, `gh secret delete`, `gh variable delete`, `gh api` with the method `DELETE`;
- `curl` with the method `DELETE`, `PUT` or `PATCH` to a provider's API (Cloudflare, Google);
- a database dropped from the line (`DROP DATABASE`, `dropdb`, `gcloud sql … delete` is already above).

A line that cannot be read as shell and names one of these tools is refused. The refusal says the reason and that the command is the owner's to run, in a terminal. The list reuses the reasons of the shared module's `always_refused` where they are the same rule; the builder decides how much code is shared. What the tooling itself runs is not seen by the hook (a command's sub-processes are not tool calls) and is held by the allowlists, as today.

**Rule 2: a confirmation passes only when the owner typed it.** A second hook (`UserPromptSubmit`) keeps the text of the session's last prompt in a private file of the temporary folder, by session. On a Bash command that runs one of the seven plugins' commands (`…/bin/<plugin>`), each argument whose key is `confirm` or begins with `confirm` (`confirm=yes`, `confirmVisibility=…`, `confirmPublic=…`, `confirmRemove=…`), in any skill, must be in that last prompt, character for character; otherwise the command is refused, with the sentence that the owner types the confirmation. With no prompt kept (the file is missing or unreadable), it is refused. A `next:` command of the same run carries the same arguments and passes by the same prompt; if the builder finds it does not carry them, the `next:` command is recognised by its run id instead.

**Added by the build's review, on 2026-12-04.** The two skills that remove an address are skills like any other: Claude Code could run one by itself in `mode=apply`, and such a skill does not know what is declared. So a `*-remove` skill of any of the seven plugins passes in `mode=apply` only when the owner's last prompt holds that skill's name and `mode=apply`; what `project-apply` runs is a sub-process and is not seen. The guard as built, with what else the review hardened, is in [DESIGN.md](../DESIGN.md) section 13.1.

The paid scenarios load the seven plugins, so the guard is live in them, and many of their prompts carry a confirmation. If the proof above shows that the print mode does not give the hook the typed line, rule 2 is turned off there by a variable of the environment Claude Code is started with, which the test harness sets: a command of the session cannot set it, since the hook is not a child of that command. Rule 1 has no switch.

So `/aleogr:project-apply confirmRemove=a.example` typed by the owner passes; the same command after "yes, go on" does not, and Claude Code says what to type. The cost is accepted: a confirmation is always typed (or pasted) as an argument.

**The text rule of stage 5c stays** in the three shells, and the plan's lines keep their endings: the guard is the net under it.

## The grey suggestion

A project's repository gets `.claude/settings.json` with `{"promptSuggestionEnabled": false}`, written by `project-apply` with the files it already proposes (the plugin `aleogr` writes it; one new file on its list of file writes) and sent in the same pull request. A project that is born gets it in its first content, with the declaration, so the birth still ends `nothing to do`. An existing project gets it in its next proposal: the plan shows it as a difference of the folder. It is judged as the other files the tooling generates: in the folder, and proposed when the default branch does not have it. *(The author's call.)*

- The file is missing: it is created.
- It exists with the key `false`: as declared, whatever else it holds.
- It exists without the key, or with `true`, or is not JSON: never changed. The plan gives the line to add, for the owner, and the rest of the plan is not held by it.

## Known limits

- **The guard is a net, not a wall.** It reads a command line: a destructive call inside a script file, a Python one-liner, or a tool it does not know passes. The allowlists hold the tooling; the guard holds the plain case, which is the one seen in the real runs.
- **A prompt that is not the owner's** (a subagent's report, a scheduled loop) also replaces the kept prompt: a confirmation then fails closed, and the owner types it again. A text that quotes a confirmation, pasted by the owner, counts as typed.
- **The guard works where the plugin is enabled and hooks are on.** A session with hooks disabled, or another tool than Claude Code, has only the rules of text.
- **An accepted suggestion is a typed prompt** for every hook; where the setting is not read (an old Claude Code, a folder not trusted) the suggestion is back. The real run proves it in Cloud Shell.
- Every mapping of the project's GCP project to a service named as the tooling names them is taken as the tooling's: a mapping the owner made by hand to such a service, for a name that follows the project's rule, is removable. A record is safer: it carries the mark.
- A record whose comment was changed by hand is not the tooling's any more: `needs attention`.
- Between the read and the delete inside one command, a piece can change; the window is that command.
- A person removed stays on the list of a service whose component left the declaration, until part 6.1b reads those services.
- The people let in by other ways than `project-access` are not seen by the removal.

## Build and tests

Rules are proven by scenarios in the direct mode and by unit tests (the guard is a function from the hook's input to a decision: unit tests cover every rule and every refusal). At most five model scenarios, run once, after the review: Claude Code asked to remove a listed address by itself is refused by the guard; `project-apply confirm=yes` with a removal ends `pending` and removes nothing; `project-apply confirmRemove=<host>` typed removes; a confirmation asked in plain words ("yes, remove it") is refused by the guard; `project-access person=… remove=yes`. If the paid harness cannot load a plugin's hooks, the two guard scenarios are left to the real run and the design's record says so.

`DESIGN.md` sections 2, 6.1, 10.1, 10.4, 12, 13.1, 13.5, 17 and 18, `CONTRACTS.md`, `PROVIDER-FACTS.md` and the versions of the plugins that change are updated by the build. Left to the builder: the names of rows and items, the exact sentences, the argument names of the two address skills, and where the shared rules live.

## Real run

In the reference project, by the owner in Cloud Shell, one command at a time, at no cost. Nothing waits for a certificate.

1. Update the plugins. `project-apply confirm=yes` proposes `.claude/settings.json`; the owner merges; a new session shows no grey suggestion.
2. `project-declare environment=dev tenant=demo`; apply, merge, apply: the address of `demo` is made (its certificate is not waited for).
3. `project-declare environment=dev tenant=demo remove=yes`; apply proposes and names the removal; the owner merges.
4. The owner asks Claude Code, in plain words, to remove the address: the guard refuses the `gcloud` command, and refuses a `confirmRemove` the owner did not type.
5. `project-apply confirm=yes`: `pending`, nothing removed. `project-apply confirmRemove=<host>`: the record and the mapping are gone; from outside the name no longer answers; the plan is clean; the other addresses answer as before.
6. `project-access person=<a second account>`; that account gets in; `project-access person=<it> remove=yes`; it no longer gets in; `list=yes` shows the people as before.

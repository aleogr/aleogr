# Stage 6, item 1, part c: a database and an environment's ground: design

Status: approved by the owner on 2026-12-04; the proofs by hand and the plan of 6.1c-1 come next. Last of the three parts of stage 6, item 1 ([DESIGN.md](../DESIGN.md) section 17), split in two by this design (agreed with the owner on 2026-12-04), each with its own plan, pull request and real run:

| Part | What it removes | If it goes wrong |
|---|---|---|
| 6.1a (built and run) | the guard of Claude Code's own commands; an address, a tenant's address, a person | made again by one run |
| 6.1b (built and run) | a component (its service closed first), with the read of the services no longer declared | made again by a deploy |
| **6.1c-1 (this design)** | what a component that used the database leaves (its two roles, its database user, its account), its images, and the project's database of an environment when no component uses it any more, always copied first | the data is in the copy for 30 days |
| **6.1c-2 (this design)** | an environment's ground: the four CI secrets, what of the environment lives outside its GCP project, and the GCP project itself | the GCP project can be restored for 30 days |

## Why

Today a component that used the database leaves its account, its database user and its two connection roles on the shared project ([DESIGN.md](../DESIGN.md) section 18, "What the removal of a component does not guard"), and nothing removes a database or an environment's ground (section 18, "No removal of an environment's ground…"). The tooling's rule is that it removes what it made and leaves nothing behind.

The owner's answer to "what is removed": both cases. Now, throwaway test projects, which must go quickly and completely. Later, environments with real data: the first real project is an identity provider, whose database holds its users' accounts. So a database is never deleted without a copy made first, and a removal that deletes data names the data in its confirmation.

## Goals

- A component taken out (stage 6.1b) is removed whole: its service, its addresses, and now its two roles on the shared project, its database user, its account and its images.
- A database no component of its environment declares any more is copied, then deleted.
- An environment taken out of the declaration is removed whole, its GCP project last.
- Same cycle as every removal: `project-declare … remove=yes` → `project-apply confirm=yes` proposes → the owner merges → `project-apply confirm=yes` updates the folder and shows what it would remove, with what it costs → `project-apply confirmRemove=<names>` removes.
- Nothing the tooling did not make is changed or removed: what it does not recognise is `needs attention`.

## Not in this part

- A restore command: the answer says where the copy is and how to restore it by hand (one `gcloud sql import sql` line, given as text, for the owner). A restore skill can come later if it is wanted.
- Copies kept longer than 30 days, or copies made on a schedule (backups). This is a copy before a delete, not a backup policy.
- Removing the shared platform (the instance, the shared project): it is not a project's.
- Removing the repository on GitHub. Taking an environment out leaves the code, the declaration and the repository.
- Other environments than `dev` (none is built yet).
- Taking `"database": true` off a component that stays declared (`project-declare component=<c> database=no`) while an environment is declared: refused in this part, with a sentence that says to take the component out instead (call of mine, after the builder check: the component keeps its account and would need its three settings removed, a new write on the service, and a confirmation of a fourth kind).
  - Changed by the plan of 6.1c-1 ([plan](2026-12-04-stage-6-1c-1.md), approved by the owner on 2026-12-04): `database=no` is not refused. A component still declared that loses `"database": true` has its access removed (its two roles and its database user, under `confirmRemove=<c>`); its account and its service stay, as its running service's, and so do the service's three database settings: no new write on the service.

## Approaches considered

The deletes of a database user and of a database need the shared instance running, and it is normally stopped.

| | How | For | Against |
|---|---|---|---|
| **A (chosen by the owner, with the copy)** | The removal's own `confirmRemove` starts the instance when a user or a database must be deleted and it is stopped; the plan states the cost first, as for a creation. Before a database is deleted it is exported to a bucket of the shared project, kept 30 days. The instance then runs until the night stop. | One run removes everything; nothing is left behind. Real data is kept 30 days, as Google keeps a deleted GCP project. | Each removal that touches the database waits about twelve minutes for the start and costs about R$ 0.06 an hour until the night stop; the copy is a new piece to prove by hand. |
| B | Never start the instance to remove: cut the access at once (roles, account); the user and the database wait for a run that finds the instance running for another reason. | No added cost. | Leftovers, shown by every plan until then; more states to read and to test. |
| C | A component's removal never starts the instance and leaves its user, harmless with its account gone; a database's or an environment's removal starts it, with the copy. | A component's removal stays cheap. | One user left per removed component, until its environment is removed. |

## Facts to prove by hand before the plan

Cost: the proof starts the shared instance once, about twelve minutes, then about R$ 0.06 an hour until it is stopped by hand at the end of the proof (the owner runs the stop); the bucket and a few kilobytes of copy cost nothing measurable. A throwaway GCP project is made and deleted in the same proof, at no cost. Everything made only for the proof is removed the same day ([CLAUDE.md](../../CLAUDE.md)). Each fact goes to [`PROVIDER-FACTS.md`](../PROVIDER-FACTS.md).

1. A bucket in the shared project with uniform access, public access prevention, a lifecycle rule that deletes objects older than 30 days, and the instance's own service account allowed to write objects in it (the least role that lets `gcloud sql export sql` write; the documentation names `roles/storage.objectAdmin`, to try `roles/storage.objectCreator` first).
2. `gcloud sql export sql aleogr-shared gs://<bucket>/<path>.sql.gz --database=<db>` on a throwaway database: what it returns, how long it takes, that the object is there, and that `gcloud sql import sql` brings it back into a new database.
3. Deleting an IAM service-account user (`gcloud sql users delete <name> --instance=aleogr-shared`): the answer when the user exists, when it does not, and when it owns a table in a database that stays (expected: refused, PostgreSQL's "objects depend on it").
4. Deleting a database (`gcloud sql databases delete <db> --instance=aleogr-shared`), and what `gcloud sql databases list` and `gcloud sql users list` answer on a stopped instance (expected: refused, so the plan cannot know whether a database exists while the instance is stopped).
5. Removing one member from the two roles on the shared project (`gcloud projects remove-iam-policy-binding`, `--condition=None`) and reading it back.
6. Deleting a component's images (`gcloud artifacts packages delete <component> --repository=<project> --location=<region>`): its answer, and its answer when the package does not exist.
7. Deleting a repository's Actions secret (`gh api -X DELETE repos/<owner>/<repo>/actions/secrets/<name>`): its answer, and when the secret does not exist.
8. The enabled APIs and the buckets of the `pilot` GCP project (a read, free): which APIs Google enabled by itself beside the tooling's list, and whether any bucket exists that the tooling did not make. This fixes the lists of the check before a GCP project is deleted (6.1c-2).
9. Deleting a throwaway GCP project (`gcloud projects delete <id> --quiet`): its state afterwards (`DELETE_REQUESTED`), whether `gcloud projects list` with the labels' filter still finds it, and whether `gcloud projects undelete` brings it back with its services and accounts.

**Proved by hand on 2026-12-04** (all nine; facts in [`PROVIDER-FACTS.md`](../PROVIDER-FACTS.md); everything made for the proof removed the same day, the instance stopped again after about fifteen minutes). What they change for the plan:

- **The copy needs `roles/storage.objectCreator` only; bringing it back needs `roles/storage.objectViewer` too** (the import failed with HTTP 412 without it). The plan settles whether the bucket carries both roles, or the restore line given to the owner grants the read first.
- **A new bucket's policy holds four `legacy…` bindings of the project's basic roles**, so "exactly the instance's account, nothing else" becomes "the instance's account, plus those four as Google's". The bucket also gets a **7-day soft delete** nobody asked for: a copy is recoverable up to 37 days unless the plan turns it off.
- **`gcloud sql databases delete` answers success for a database that does not exist**, so the removal's reading comes from `databases list`, never from that answer. A user that does not exist is an error (`role "<name>" does not exist`), and the removal of a role absent from the policy too (`Policy binding … not found!`): each removal reads first and removes only what it found.
- **A user owning objects in a database that stays was not set up** (the tooling's users can create nothing); any refusal of a user's deletion is `needs attention` with Google's text, as step 5 below already says.
- **With the instance stopped, both `databases list` and `users list` are refused** (HTTP 400, "instance is not running"), as expected.
- **The start took 4.5 minutes this time** (9 and 11.5 before): the cost line keeps "about twelve minutes" as the upper bound.
- **For 6.1c-2: `gcloud projects list` leaves out a project being deleted**; it is found with `lifecycleState:DELETE_REQUESTED` in the filter, and `undelete` brings it back whole. **Google enables about 25 services in a new project by itself** (35 in `pilot`), and `pilot` has no bucket: the check before deleting a project cannot treat an unknown enabled service as someone else's work.
- Deleting a package (`Deleted package [<c>].`; `NOT_FOUND` when absent) and an Actions secret (HTTP 204; 404 with `{}` when absent) answered as expected.

## 6.1c-1: what a database component leaves, its images, and the database

### Reading what is left

A component that used the database leaves, once its service is gone, three pieces a plan cannot reach through the service any more: the account `<project>-<c>` in the environment's GCP project, its two roles on the shared project, and its database user on the instance. So the plan reads them directly:

- **The two roles**, from the shared project's policy (readable while the instance is stopped): every member of `roles/cloudsql.client` or `roles/cloudsql.instanceUser` of the form `serviceAccount:<project>-<c>@<projectId>.iam.gserviceaccount.com`, with `<projectId>` the environment's GCP project and `<c>` a name the declaration does not hold. These are the tooling's by their name; a member of that GCP project with another name is `needs attention`.
- **The accounts**, from the list of the environment's GCP project's accounts: an account `<project>-<c>` with no service of the same name and `<c>` not declared is the tooling's leftover; 6.1b's conditions on its policy hold as they are.
- **What makes the plan start the instance** (call of mine, after the builder check): a role of such an account still on the shared project, or such an account still in the GCP project. The account is deleted only after its user is deleted or read as absent (step 6 below), so as long as a user may exist, its account is still there to say so, and a run cut between two steps is found again by the next plan.
- **The users and the database**, from the instance, only while it runs (fact 4): users `<project>-<c>@<projectId>.iam` of the type `CLOUD_IAM_SERVICE_ACCOUNT`, and the database `<project>_<environment>`. While the instance is stopped, the plan says it did not read them and what the removal would start.

Proposal of mine: the row `removals` counts these as `1 component no longer declared` like 6.1b's, its line naming the pieces (`its roles, its database user, its account, its images`), so the owner meets one confirmation, `confirmRemove=<c>`, for a component whatever it used.

### The database no longer used

The database `<project>_<environment>` is removed when the environment is still declared and no component of it declares `"database": true` (the merged declaration). The proposal that takes out the last such component, or that takes `"database": true` off it, says so in the answer and in the pull request: `Applying this after the merge removes the database <db>, after a copy kept 30 days, under confirmRemove.`

**The confirmation names the database** (proposal of mine, agreed with the owner): `confirmRemove=<db>` among the other names, for example `confirmRemove=demo,pilot_dev`. A name with `_` is a database, one with a dot an address, one that starts with `env:` an environment (6.1c-2), any other a component (a component name holds no `_`, no dot and no `:`). Like the others it must be exactly what the plan removes.

While the instance is stopped the plan cannot read whether the database exists (fact 4). It then lists the database as removed `if it exists`, with the start's cost line, so the confirmation is the same either way; once started, a database that is absent is said as absent and nothing else changes. To be settled in the plan: whether a plan may skip the start altogether when nothing of the project is on the instance (no role left on the shared project and no component that ever declared the database in the folder's history). Default: no skip, the start is said and confirmed.

### The order of a removal

Inside `project-apply confirmRemove=…`, after 6.1b's steps for each component (addresses, then the service):

1. the component's two roles on the shared project (the access is cut first, while nothing else has changed);
2. if a user or the database is to be deleted and the instance is stopped: the night stop read, then the start, under the same gates as a creation's start (DESIGN section 6.4), `confirmRemove` standing for `confirm=yes` for this start only;
3. if the database is removed: its copy (`gcloud sql export sql`), read back as an object in the bucket; **if the copy fails or cannot be read back, the database is not deleted**, the run stops `failed` and says why;
4. the database;
5. each user (after the database, so that a user owning objects only in that database can go); a user refused because it owns objects in a database that stays is kept and `needs attention`, with a line that names the database and the user, and its account is kept with it;
6. each account whose user was deleted or read as absent (6.1b's `gcp_deploy-remove`, which now accepts an account whose service is gone and whose roles on the shared project are gone);
7. each component's images (`gcloud artifacts packages delete`).

The answer of the database's removal says where the copy is, until when it is kept, and how to bring it back: one `gcloud sql import sql` line given as text for the owner.

### New pieces

Each write is one exact shape on its skill's allowlist, in the seven copies of the shared module, as every write since 6.1a.

| Skill | Plugin | Writes |
|---|---|---|
| `gcp-cloud-sql_copies-setup` (platform) | `aleogr-db-gcp-cloud-sql` | the bucket `<shared project id>-aleogr-copies` in the instance's region, its lifecycle rule, the instance's account on it; made by `platform-apply`, a new row of `platform-plan`. Its policy is checked as every policy the tooling makes: exactly the instance's account with the one role of fact 1, nothing else on the bucket (the shared project's own owners reach it through the project, as they reach the instance); anything more is `needs attention` and no copy is written to it |
| `gcp-cloud-sql_access-remove` | `aleogr-db-gcp-cloud-sql` | the two roles of one account on the shared project; the user on the instance |
| `gcp-cloud-sql_database-remove` | `aleogr-db-gcp-cloud-sql` | the copy, then the database |
| `gcp-artifact-registry_images-remove` | `aleogr-registry-gcp-artifact-registry` | one component's package |
| `gcp_deploy-remove` (changed) | `aleogr-cloud-gcp` | an account whose service is already gone, when its roles are gone |

Names are proposals; the plan may settle them. The bucket's name holds the shared project's id, which is never written in a versioned file: it is built at run time, as the instance's connection name is.

### Cost, said before

- In the plan, when a removal needs the instance and it is stopped: the line `project-apply starts the shared instance (about twelve minutes); it then runs, charged by the hour, until the night stop.`, the same as a creation's.
- The copy: nothing measurable for a small database; the line under the removal says it is kept 30 days.

## 6.1c-2: an environment's ground

### Taking it out

`project-declare environment=<env> remove=yes` takes the environment out of the local declaration, with its tenants and every component's `address` and `public` of it. Components stay declared: their code and the declaration stay in the repository.

Correction to what was said in the conversation of 2026-12-04 (where the environment went only after its components and database): a declaration cannot lose its last component (6.1b), so an environment is taken out with its components still declared, and its removal removes what each of them has in the environment.

### What is removed, in order

Under `project-apply confirmRemove=env:<env>,<db>` (the database named when it exists or may exist, as above), after the proposal is merged (which takes the deploy jobs out of `ci.yml`):

1. every open service of the environment closed at once (6.1b's close), before anything else;
2. every address of the environment: the record, then the mapping (6.1a);
3. every component's two roles on the shared project, the copy and the database, the users (6.1c-1);
4. the repository's four CI secrets (`github_variables-remove`, new: one exact `DELETE` shape, only the four names the tooling sets);
5. the GCP project itself (`gcp_environment-remove`, new), which takes with it the services, the accounts, the image repository, the CI identity's pool, provider and account, the logins and the APIs. Proposal of mine: the project is deleted whole instead of piece by piece, because everything in it is the environment's.

**The GCP project is deleted only when everything in it is the tooling's**, read right before: the project's labels are the declaration's; **its enabled APIs are only the tooling's list (`project.services`, and the Cloud SQL Admin API) and those Google enables by itself (fact 8)**, so a kind of resource the tooling never makes (Secret Manager, Firestore, Compute Engine disks…) cannot exist unseen; its buckets are none, or only Google's own of fact 8; its services are the tooling's (6.1b's read); its accounts are the tooling's (`<project>-<c>`, the CI account) or Google's own default ones; its image repository is `<project>`; its pool holds only the provider `github`. Call of mine, after the builder check: a fixed list of reads, not Cloud Asset Inventory (another API, with its own cost and setup). Anything else stops the step, nothing of the project removed, `needs attention`, with the line naming what was not recognised. Steps 1 to 4 have then run; the plan of the next run shows the project as still there.

The answer says that Google keeps the project 30 days and that `gcloud projects undelete <id>` brings it back in that time (as text, for the owner); a new environment later gets a new id. A plan finds no project of the environment any more (fact 8 decides how the labels' search sees a project being deleted).

### The confirmation

`confirmRemove=env:<env>` stands for the environment and every piece of it in the list above, which the plan names in full before. A database is always named apart. Like every confirmation, the names must be exactly the plan's `removes`.

## Known limits (to carry to section 18)

- A copy is kept 30 days and then deleted by the bucket's rule; a removal that should be undone after that cannot be.
- A user that owns objects in a database that stays is kept, `needs attention`.
- Between the read and the delete inside one command a piece can change; the window is that command.
- A GCP project deleted keeps its id for 30 days; ids are never reused, so an environment made again has another id and its CI secrets are set again.
- Removing an environment takes several commands of one run (the start, the copy, the project's delete); the run's continuation covers them, at most eight commands.

## Build and tests

- Free first: the direct-mode scenarios and unit tests of every new gate: each removal absent, with another value, and with the gated call not made; the database not deleted when the copy fails or is not read back; the start under `confirmRemove` only when a user or the database is to be deleted; the project not deleted when something in it is not recognised.
- At most five model scenarios per part, run once after the review: chosen in each plan.
- One review per part, at its end.

## Real runs

- **6.1c-1**, in the reference project: a throwaway component `demo` with `"database": true` is declared, deployed and removed. The instance is started once (by the creation of `demo`'s user; the removal on the same day finds it running), so the run costs about twelve minutes and about R$ 0.06 an hour until the night stop. The database of `pilot` stays (its two components use it), so the database's removal is seen by hand in the proof and in the real run of 6.1c-2.
- **6.1c-2**, in a throwaway project made for the run, with one component that uses the database: its environment taken out removes its address, the component's roles and user, the copy and the database, the CI secrets and the GCP project. The cost: one start of the instance, as above. The throwaway repository on GitHub is removed by hand at the end.
- Before each real run, its cost is said and nothing is done before the owner's yes.

## Left to the builder

- The exact sentences and the rows' words, in the tooling's style.
- The names of the new skills and of the bucket.
- How the plan's `removes` orders databases, components, environments and hosts.

# Roadmap

What is done, what is being done now and what is left. The operator follows the
work here.

**How it is kept**: every pull request that finishes or starts a step changes
its status in the same pull request. A step is `Done` only after it was checked
(the "Done when" column) and, when it is code, merged by the operator. At most
one step is `Doing` at a time. New steps found along the way are added here
before work on them starts.

| Status | Meaning |
|---|---|
| Done | Finished and checked |
| Doing | Being worked on now |
| To do | Not started |
| Waiting | Depends on the operator or on a step before it |

## Summary

| Phase | Content | Status |
|---|---|---|
| 0 | Design | Done |
| 1 | Delivery 1, **See**: login and read-only dashboard | Done |
| 2 | Delivery 2, **Create**: wizard and "initialize environment" | Done on 30 December 2026: accepted by the operator, with the three corrections the acceptance asked for |
| 3 | Delivery 3, **Change and remove** | Doing |
| — | Reserved: built when a real project needs it | Reserved |

## Phase 0: design

| # | Step | Done when | Status |
|---|---|---|---|
| 0.1 | Record the decisions, names, labels and the project file | Decisions 1 to 54 are in `docs/`, the example passes the schema | Done |
| 0.2 | Working agreements in `CLAUDE.md` | The file is in the repository | Done |
| 0.3 | Review of the design under the flexibility premise | The six points were answered and recorded | Done |
| 0.4 | The operator merges the design pull request | The pull request is merged | Done |
| 0.5 | Layout of the screens, in a conversation of its own | The layout of the delivery 1 screens is recorded in `docs/` | Done |

## Phase 1: delivery 1, See

Login and a read-only dashboard. Nothing is written anywhere outside the
console's own environment.

Steps 1.27 to 1.30 were added with the plan (step 1.1); a number says when a
step entered the roadmap, the tables say the order.

**Order changed with the operator (2026-12-15):** steps 1.23, 1.24 and 1.31
come right after the login, before the connections. Each connection needs the
real vendor to send the browser back to the console, so the console must have
an address first; that way every connection is checked for real when it is
built. Steps 1.25 (`aleogr.dev`) and 1.26 (acceptance) stay last.

### The plan and its cost

Approved by the operator. The amounts are expectations stated from memory;
step 1.2 checks each one against the vendor's documentation, and nothing is
created in the cloud before the operator sees the checked amount and says yes.

| Block | Steps | Expected cost |
|---|---|---|
| A. Preparation | 1.2, 1.3 | None |
| B. Foundation | 1.4 to 1.7 | None: development container and tests on pull requests |
| C. Login | 1.8 to 1.11, 1.27 | None |
| D. Connections | 1.12 to 1.15, 1.28, 1.29 | None |
| E. Dashboard | 1.30, 1.16 to 1.22 | None |
| F. Hosting and acceptance | 1.23 to 1.26, 1.31 to 1.38 | Close to none per month if the service fits the free tier: the service sleeps when unused; stored images and a few secrets may cost cents |

### 1.A Preparation

| # | Step | Done when | Status |
|---|---|---|---|
| 1.1 | Plan of delivery 1, step by step, with what each step costs | The operator approved the plan; this roadmap is adjusted to it | Done |
| 1.2 | Check the facts delivery 1 depends on: free tier and price of the hosting, name limits of the cloud, reading costs with borrowed access (item 6), Material Design 3 libraries (item 8) | Each fact has its source written in `docs/`, or a free test result | Done |
| 1.3 | Family contracts on paper for repository, cloud and DNS, read-only part, with the check of how AWS would fit | Contracts recorded in `docs/` and approved | Done |

### 1.B Foundation

| # | Step | Done when | Status |
|---|---|---|---|
| 1.4 | Repository skeleton: `web/` (TypeScript, React) and `api/` (Go), one service serving both | It builds and runs locally; a test proves the service answers | Done |
| 1.5 | Development container (`.devcontainer/`) | The project opens and builds inside it | Done |
| 1.6 | Automatic tests on every pull request (`.github/workflows/`) | A pull request shows the tests running and passing | Done |
| 1.7 | Screen base: Material Design 3 library chosen, themes light, dark and system, every text from translation files (English) | Theme switch works and is remembered; no text is written directly in a screen | Done |

### 1.C Login

| # | Step | Done when | Status |
|---|---|---|---|
| 1.8 | Public presentation at `/`, discreet, with the "Sign in" menu and the messages of a refused sign-in | The page opens without login; the menu opens and closes | Done |
| 1.9 | Login with OpenID Connect, built against a stand-in doorkeeper (the real one is checked in step 1.31) | Login works against the stand-in; tests cover the refusals | Done |
| 1.10 | Only the allowed identity enters, compared by the account's internal number | Another account is refused; the number is in the service configuration, never in the repository | Done |
| 1.11 | Session and `/console` only after login | Without a session, `/console` and the API refuse | Done |
| 1.27 | Preferences screen: theme, language, sign out | A choice takes effect at once and is remembered in the browser; sign out ends the session | Done |

### 1.D Connections, read-only

| # | Step | Done when | Status |
|---|---|---|---|
| 1.12 | Connection with the repository vendor (GitHub): list repositories, read `.aleogr/project.json`, validate it with the schema | A project file is read and validated; an invalid one shows why | Done |
| 1.13 | Connection with the cloud vendor (Google Cloud): find what belongs to the console by labels; read services, jobs, databases and their state | Resources are read live, grouped by project, environment and component | Done |
| 1.14 | Connection with the DNS vendor (Cloudflare): read every record; the token lives in a secret vault | Records are read and grouped by what they do | Done |
| 1.15 | Reading costs per environment and of the shared platform, if step 1.2 showed it is possible | Costs show, with their delay stated; or the step is moved to a later delivery, with the reason | Done |
| 1.28 | Costs screen, only if step 1.2 showed costs can be read | The totals on screen match the sum of the parts | Done |
| 1.29 | Connections screen: each connection, its access, its last error, connect and disconnect | Each borrowed connection can be authorized and ended from the screen; the one kept in the secret store shows its state and where it is changed; a stored token never shows | Done |

### 1.E Dashboard

The screens follow [layout.md](layout.md). Step 1.30 comes first: every
screen of the dashboard sits inside the frame.

| # | Step | Done when | Status |
|---|---|---|---|
| 1.30 | The frame of the console: side navigation, top bar with the path and the reading time, connection warning | Every place of the navigation opens; the path leads back; on a phone the navigation becomes a panel | Done |
| 1.16 | Projects and environments, with test projects apart | Every project found is listed with its environments | Done |
| 1.17 | Status specific to each resource and environment: the system always, tenants apart | The status shown matches the vendor's console | Done |
| 1.18 | Version of each component in each environment | The version shown matches what is running | Done |
| 1.19 | Every property of a resource available; secret values never shown | Any property the vendor returns can be seen; a test proves secrets are hidden | Done |
| 1.20 | Not managed: boxes, loose resources, repositories without a project file and DNS records that the console does not manage are shown and marked as never touched | A resource without the labels shows, marked; a repository without a project file shows | Done |
| 1.21 | DNS records grouped and explained | Project addresses, e-mail and domain proofs show in separate groups | Done |
| 1.22 | The shared platform: instance on or stopped, and its cost | The state matches the vendor's console | Done |

### 1.F Hosting and acceptance

| # | Step | Done when | Status |
|---|---|---|---|
| 1.23 | The console's production environment, set up by hand with guidance, after the operator saw the cost and said yes | The service runs in its own project | Done |
| 1.31 | A real sign-in with Google, end to end, on the hosted console (the operator creates the credential, with guidance; no cost) | The operator signs in with Google and lands on `/console`; the secret is in the service configuration only | Done |
| 1.24 | Publication by workflow on merge | A merge publishes the new version with no manual step | Done |
| 1.25 | `aleogr.dev` points to the service | The address opens the public presentation with a valid certificate | Done |
| 1.26 | Acceptance by the operator | The operator logged in at `aleogr.dev/console`, saw the real state and said it is right | Done: accepted by the operator on 29 December 2026 |
| 1.32 | Adjustments to the frame asked for at the acceptance: the navigation collapses, the top bar switches light and dark, the page has the mark as its icon, the product name leads to the Overview | Each of the four is seen on the hosted console | Done |
| 1.33 | The Overview shows the environments of a project as cards, not as a table (asked for at the acceptance): the cards wrap and stretch to fill the block, each up to half of it; the four items of the summary go four in a row, two and two, then one | No window width shows a sideways scroll bar on the Overview; seen on the hosted console | Done |
| 1.34 | Four more adjustments asked for at the acceptance: the tables of the Domain screen fold on a narrow window instead of scrolling sideways (name, type and "managed" side by side, the content on a line below, the rest left for the screen of the record); the note on the Costs screen about amounts not all counted is a warning (yellow), not an error (red); the explained fields of a resource and of a DNS record are a list instead of a table, after a long value squeezed the sentence beside it; on the Domain screen, what a record is for is a tip on its name instead of a column | The four are seen on the hosted console | Done |
| 1.35 | The tables of the Shared platform screen fold on a narrow window instead of scrolling sideways, as the ones of the Domain screen do (asked for at the acceptance) | No window width shows a sideways scroll bar on the screen, seen in screenshots with made-up data; the real platform only exists from step 2.5 on | Done |
| 1.36 | A project whose deletion was asked at the vendor is no longer shown as a box: Google keeps listing it for 30 days, and the console counted it as existing (found when the boxes of the previous project were cleaned) | The "Not managed" screen of the hosted console shows only the boxes that exist | Done |
| 1.37 | What was not read in a box is said plainly: a service not switched on in the box and a part read in every region but one are not shown as failures, and the vendor's long message is left out (asked for at the acceptance) | The two sentences were seen on the "Not managed" screen of the hosted console | Done |
| 1.38 | The Costs screen counts a month as the vendor's own report does, from midnight to midnight in the vendor's time zone and not in UTC, so that the two show the same amounts (asked for at the acceptance) | A whole month on the Costs screen of the hosted console shows the same amounts as the vendor's report | Done, seen live on 29 December 2026 |

## Phase 2: delivery 2, Create

The console starts to write: it creates a project from scratch and brings an
environment to life. Every task is followed on screen and kept in a history.

**Started before the acceptance of delivery 1, by decision of the operator
(2026-12-16):** step 1.26 waits for the vendor to finish counting a month of
costs, which does not depend on the work, so the two go on side by side. The
acceptance came on 29 December 2026, after the Costs screen agreed with the
vendor's report (step 1.38).

Steps 2.12 to 2.16 were added with the plan (step 2.2) and step 2.17 with the
acceptance; a number says when a
step entered the roadmap, the tables say the order.

### The plan and its cost

Approved by the operator on 16 December 2026. The amounts
are expectations stated from memory; step 2.12 checks each one against the
vendor's documentation, and nothing that costs money is created before the
operator sees the checked amount and says yes.

| Block | Steps | Expected cost |
|---|---|---|
| A. Preparation | 2.2, 2.12, 2.1, 2.4, 2.13 | None. The test of step 2.1 uses one small service that sleeps when unused and one free rule |
| B. Ground for writing | 2.14, 2.3 | None: the notebook uses free storage (decision 8) |
| C. Create | 2.6, 2.8, 2.5, 2.7 | The shared platform is the one thing with a monthly cost: the smallest database instance, charged while it is on, and its disk, charged always; checked in step 2.12: about 9 US dollars a month always on (instance and 10 GB of disk); the automatic shutdown saves close to nothing while the instance has a public address, so it has none (decision 62, read at the start of step 2.5): stopped, it is expected to cost only its disk, about 1.70 US dollars a month, which the first bill confirms. A test project's repository, services, jobs and addresses are expected to fit the free amounts |
| D. Use | 2.10, 2.9, 2.11 | None beyond block C |
| E. Acceptance | 2.15, 2.16, 2.17 | None |

What is created in the cloud for the checks belongs to a test project
(`test: true`), and is removed at the end with a stop before
each removal, or kept if the operator wants it.

### 2.A Preparation

| # | Step | Done when | Status |
|---|---|---|---|
| 2.2 | Plan of delivery 2, step by step, with what each step costs | The operator approved the plan; this roadmap is adjusted to it | Done |
| 2.12 | Check the facts delivery 2 depends on: price of the shared database instance on and stopped, of its disk and backups, of scheduled jobs, of the backup bucket and of the spending alert (items 4 and 7 to verify); allowed names of services; the smallest write access each vendor accepts; where the notebook lives; how a static site is hosted | Each fact has its source written in `docs/facts.md`, or a free test result | Done |
| 2.1 | Free test of the Cloudflare rule in front of services protected by login (items 1 to 3 to verify); talk again if it does not work | The test result is written in `docs/facts.md`; the operator chose how addresses and guest lists are built | Done |
| 2.4 | Write part of the family contracts, on paper, with the check of how AWS would fit | Contracts recorded in `docs/families.md` and approved | Done |
| 2.13 | Layout of the delivery 2 screens, in a conversation of its own: the wizard, tasks and history, and the actions inside Environment, Tenant and Shared platform | The layout is recorded in `docs/layout.md` | Done |

### 2.B Ground for writing

| # | Step | Done when | Status |
|---|---|---|---|
| 2.14 | Connections that can write: each vendor is asked for write access only when a task needs it, the smallest it accepts; the Connections screen says which access each one has | A connection is raised to write and lowered again from the screen; without it, an action explains what is missing | Done |
| 2.3 | The notebook and the tasks: a task goes on with the tab closed, shows each step as it happens and stays in the history; the Tasks screen | A long test task is followed to the end with the tab closed and reopened; erasing the notebook loses nothing about the projects | Done |

### 2.C Create

| # | Step | Done when | Status |
|---|---|---|---|
| 2.6 | The wizard: create a project from scratch (repository, project file, components) | A test project is created by the wizard; its file passes the schema and shows on the Overview | Done |
| 2.8 | The automation of a project: reusable workflows here, and the first files and the tests in the repository of each project (decision 61; composite actions and devcontainer features of our own wait until needed) | The repository the wizard created builds and tests itself on a pull request | Done |
| 2.5 | The shared platform, created by the operator on its own screen (decisions 26 and 62): the box, the private network, the instance with no public address, its automatic shutdown, the backup bucket, the spending alert, and the buttons that turn the instance on and off; after the comparison of decision 15 (adopt what exists or recreate) and after the operator sees the cost and says yes | The Shared platform screen shows the instance on and stopped, who uses it and the cost, matching the vendor's console | Done |
| 2.7 | "Initialize environment": box, services, jobs, static sites, database, addresses, labels | The `dev` environment of the test project answers at its address; everything created carries the labels and shows as managed | Done, checked live part by part; the last piece on 29 December 2026 |

Step 2.7 is built in five parts, approved by the operator on 18 December
2026, each ending in a pull request and a live check on the test project.
Started beside step 2.5, which was done on 19 December 2026, when the first
automatic shutdown was seen.

| Part | What it brings | Expected cost |
|---|---|---|
| A. On paper | The decisions still open (where boxes sit, who puts the newest version to run, how many doors an environment has, what sends the copies of a database to the bucket) and the facts behind them, read on the vendors' pages | None |
| B. The box of the environment | "Initialize" creates the box with its labels, switches the vendor's services on, and creates the image registry and each service, closed, with a placeholder image | None |
| C. The real version | The automation of the project publishes the image and puts it to run, with no stored key | None |
| D. The address | The door: the address of the environment, closed with a guest list, leading to the service | None; it asks for a second Cloudflare token, made by the operator |
| E. Database, jobs and sites | The database of the environment in the shared instance, the copies to the bucket, scheduled jobs and a static site | None beyond the shared instance while it is on |

Parts A, B, C and D are done: part B was checked live on the test project on
18 December 2026, and parts C and D on 19 December 2026 (see
`docs/facts.md`). In part D, "Initialize" makes the address of a closed
environment under the console's domain, and puts on its guest list the first
guest the operator names on the page, or nobody: the guest signed in with a
code and saw the page, and from outside the address refused. The Environment
screen and the Overview show the address as a link once its door stands, and
the Domain screen shows its record as managed by the console.

Part E is built in four pieces, approved by the operator on 19 December
2026, each ending in a pull request and a live check on the test project:

| Piece | What it brings | Expected cost | Status |
|---|---|---|---|
| E1. Site and job | "Initialize" makes each static site (a small service, decision 57) and each job, made and not started; the door leads to the site; the automation publishes the version of a site and of a job | None | Done, checked live on 19 December 2026 |
| E2. The schedule of a job | The job starts by itself at the time the project file tells | None up to the third schedule of the billing account; then 0.10 US dollars a month each | Done, checked live on 20 and 21 December 2026 |
| E3. The database | The database of the environment in the shared instance, the box attached to the private network, the service reaching it | The instance on during the check: 0.0105 US dollars an hour | Done, checked live on 28 December 2026 |
| E4. The nightly copy | Shortly before the automatic shutdown, a copy of each database goes to the backup bucket (decision 66) | None within the free amounts | Done, checked live on 29 December 2026 |

The schedules count: the billing account has three free ones. The automatic
shutdown holds the first; the nightly copy and the job of the test project
take the other two. The next scheduled job of any project is charged, and
the console says so before it creates one.

The test project's file gains a static site, a job and a database, by pull
requests in its repository, before each piece is checked live.

### 2.D Use

| # | Step | Done when | Status |
|---|---|---|---|
| 2.10 | Promotion: all components or one alone, with confirmation where the environment asks | A version goes from `dev` to `uat` by the button; the version shown matches what is running | Done on 30 December 2026: a version went from `dev` to `uat` by the button, and both screens say the same |
| 2.9 | Guest lists per environment (per tenant: with the tenants, in step 2.11) | A guest opens the closed address and someone outside the list does not | Done on 30 December 2026: a guest opened the `uat`, someone outside the list got no code, and a guest taken off was out in about a minute |
| 2.11 | Tenants in the shared model | A tenant's address opens the same program; its status shows apart | Done on 30 December 2026: a guest of a tenant opened the program at its address, and got no code at the address of the `uat` nor at the one of another tenant; its screen shows its status apart |

Step 2.10 is built in four pieces, approved by the operator on 29 December
2026, each ending in a pull request and a live check on the test project:

| Piece | What it brings | Expected cost | Status |
|---|---|---|---|
| P1. On paper | Where a promoted version lives (decision 68) and the facts behind it, read on the vendor's pages | None | Done |
| P2. The `uat` of the test project | `uat` written in the project file and made by "Initialize", with nothing published to it by itself | None, with no schedule in it: a fourth schedule of the billing account costs 0.10 US dollars a month | Done on 30 December 2026. "Add environment" (the dashed card of the Overview and the dashed block of the Project screen, both leading to the screen that adds it) proposed the `uat` in a pull request: four steps, the environment alone, the rest of the file byte for byte. After the merge, "Initialize" made it in 22 steps and under four minutes, with nothing for the automation of the project (no trust in the repository, no publishing account): box, registry, site, service and job with the vendor's sample and no version, its database in the shared instance, its address closed. The job's schedule was taken out of the project file first, so the environment is free. Not seen: the template `dev` added to a project, a project with both templates left |
| P3. The button | "Promote from dev" on the environment that receives: the box with each component and its two versions, "Before it starts", and the task that lets the environment read the registry, changes the version and reads it back | None | Done on 30 December 2026. The version goes by its exact digest, and a label keeps its name, so both screens say the same. An environment that receives by promotion no longer gets an image registry of its own, which nothing would use |
| P4. The live check | A version goes from `dev` to `uat` by the button | None | Done on 30 December 2026. The service, the site and the job took the version of `dev` in 7 steps and 31 seconds, at no cost, with the shared instance stopped. The `uat` screen showed that version in the header and in the three components, all fine, each image read back from the registry of `dev` by its exact digest, the variables of the database as they were. Not seen: the page of the `uat` opened by a guest, because its guest list was born empty (left for step 2.9, by the operator's choice); the job running with the promoted version; one component promoted alone; a second promotion over a version; a version that does not come up; the environment's own confirmation (automatic tests only) |

Step 2.9 is built in four pieces, approved by the operator on 30 December
2026. The guest list of a tenant goes with step 2.11: there is no tenant to
check it on before.

| Piece | What it brings | Expected cost | Status |
|---|---|---|---|
| G1. On paper | What the vendor allows, with the sources, and the change it asks of the layout: the last sign-in of a guest in place of the date they were added | None | Done |
| G2. See and add | The part "Guests" on the screen of a closed environment: each guest, the seats in use, "Add guest" | None, up to 50 guests in all | Done. Adding is one step in place and no task, so the e-mail never passes by the notebook. Rules made at the vendor that are not one e-mail are counted and said. Without the permission of G3, the list shows and the last sign-ins and seats are said as not read. On 30 December 2026 the operator went on the list of the `uat` of the test project by the screen |
| G3. Remove | "Remove", with a confirmation: off the list, signed out, and the seat given back when no other list has them. The operator adds two permissions to the second token | None | Done. What could not be done after the list is said by name, and asked again only that is done. An emptied list left at the vendor never brings back who was on it |
| G4. The live check | The operator goes on the list of the `uat` of the test project and opens its page; someone outside the list tries and does not | None | Done. On 30 December 2026 the operator opened the page of the `uat`, in the version promoted in step 2.10 and with the name of its own database; with an e-mail outside the list, no code arrived. With the two permissions added to the token, the last sign-in and the seats showed. Taken off the list with the page open, the guest met the sign-in page at the next reload, about a minute later at most; the seat stayed while the list of `dev` had them, and came back when they left that one too. Not seen: a removal that stops in the middle, a list of several people, a rule made at the vendor |

Step 2.11 is built in five pieces, approved by the operator on 30 December
2026:

| Piece | What it brings | Expected cost | Status |
|---|---|---|---|
| T1. On paper | What the vendors allow, with the sources; how many tenants an environment takes (decision 69); how the lists of the environment and of a tenant stand together | None | Done |
| T2. "Add tenant" | The form on the Environment screen, and the task that proposes the tenant in the project file, for the operator to merge | None | Done. On 30 December 2026 the operator added a tenant to the `uat` of the test project: the pull request changed only the project file, and once merged the tenant showed in the table with its address not made yet. Not seen live: a name refused, a full environment, the access refused at GitHub, a phone |
| T3. The address | The task that makes the closed address of a tenant the file has and the cloud does not; "Initialize" takes care of the tenants too | None | Done. On 30 December 2026 the task made the address of a tenant in the `uat` of the test project in 20 seconds, the trust at Google widened included; from outside, the address answered with the sign-in page, as the ones of `uat` and `dev` still did; a guest of the `uat` signed in at it and opened the program. A second tenant followed in the same `uat` in 18 seconds, and the first went on opening. Not seen live: "Initialize again" with tenants, two tenants made at the same moment, a refusal, a stop in the middle, a phone |
| T4. The Tenant screen | Its address, the status of each resource for it, and "Guests of this tenant" | None | Done. On 30 December 2026 the operator saw it for a tenant of the test project: the services fine, the database stopped, the address fine and closed, and the guests of the `uat` counted apart. A guest taken off the `uat` met the sign-in page at the address of the tenant too; put on the list of the tenant alone, the same guest came in. "Make the address" went from a button to a text under the address, chosen by the operator among three sketches. Not seen live: a guest taken off the list of a tenant, a status other than fine or stopped, a phone |
| T5. The live check | A tenant in the `uat` of the test project: its guest opens its address, and opens neither the address of the environment nor the one of another tenant | None, with the shared instance stopped | Done. On 30 December 2026, with two tenants in the `uat` of the test project, a guest on the list of the first alone opened the program at its address; at the address of the `uat` and at the one of the second tenant the sign-in page asked for a code, and none arrived. Not seen: a guest of the second tenant, the program answering from its database at the address of a tenant |

### 2.E Acceptance

| # | Step | Done when | Status |
|---|---|---|---|
| 2.15 | What the checks left in the cloud: kept or removed, with a stop before each removal | The operator decided for each item; nothing unknown is left. Among them: the `default` network the vendor makes by itself in a box where Compute Engine is switched on, seen in the shared platform's box in step 2.5 | Done on 30 December 2026: each item was decided, three were removed, and the two environments of the project that stays went on running |
| 2.16 | Acceptance by the operator | The operator created a project from scratch at `aleogr.dev/console`, saw it running and said it is right | Done on 30 December 2026, at no cost. It asked for the three corrections of step 2.17 before delivery 3 |
| 2.17 | What the acceptance found: "Initialize" waits for a permission that is still arriving in a box it has just made; a stopped task that had a guest asks for the guest again and can end; reading again shows that it reads | The task left stopped by the acceptance ends with "Continue"; the operator sees the sign of reading again. The wait is checked by the tests, and seen live at the next box that is made | Done on 30 December 2026, at no cost. The stopped task ended with "Continue", its 15 steps done, with the guest named again; "Reading…" was seen in place of the time. Not seen live: the wait for a permission, which only a new box can show |

What the operator decided in step 2.15, on 30 December 2026, after the screens
Overview and "Not managed" were read against the notes of each step:

| What was left | Decision |
|---|---|
| The schedule of the job of the test project's `dev`, no longer in the project file | Removed by hand. The job stays; one of the three free schedules is free again |
| The empty image registry of the test project's `uat`, made before decision 68 was built | Removed by hand, after it was seen empty |
| The four `default` networks: one in the box of each environment, of the shared platform and of the console itself | Kept: nothing the console makes uses them, and every new box is born with one. A rule of the organization that skips them exists; it is proposed in the plan of delivery 3 |
| The first test project, with two environments, two tenants and one guest | Kept until delivery 3, which needs something real to remove (step 3.5). Since then only its `dev` is left, used to check step 3.2 |
| The second test project, made in step 2.6: only a repository, with nothing in the cloud | Removed by hand at GitHub, which can bring it back for 90 days |

What the acceptance showed (step 2.16), with a new project of one service and
one closed environment:

| Part | What was seen |
|---|---|
| "New project" | 5 steps in 13 s. The tests, the development container and the first files of the service were written by the wizard itself, for the first time live, and its tests passed at their first run |
| "Initialize" | The first run stopped at the image registry, 38 s after it started: the vendor refused the account in the box made seconds before. Started again from the environment, with the same box, it ended in 1 min 33 s, 15 steps, with nothing else changed |
| Publication | The proposal was opened in 12 s; merged by the operator, the first version ran 1 min 50 s later, at the first try |
| The address | The operator opened it and saw the program. No code was asked: the browser had signed in at another address a while before, and the guest was on the list of this one. From outside, with no session, it leads to the sign-in page |

## Phase 3: delivery 3, Change and remove

The console removes and changes what it made, and launches a first real
project on its own domain.

Steps 3.7 to 3.13 were added with the plan (step 3.1); a number says when a
step entered the roadmap, the tables say the order.

### The plan and its cost

The order was agreed with the operator on 30 December 2026: remove first,
because the test projects are there to be removed and each cleaning is still
done by hand; change next; launch last. The amounts are expectations; step 3.7
checks each one against the vendor's documentation, and nothing that costs
money is created before the operator sees the checked amount and says yes.

| Block | Steps | Expected cost |
|---|---|---|
| A. Preparation | 3.1, 3.7, 3.8, 3.9 | None |
| B. Remove | 3.10, 3.5 | None. Checking the removal of a database takes the shared instance on for some minutes, about one US cent, shown before |
| C. Change | 3.2, 3.4 | None to build. The automatic start costs the hours the instance stays on; the amount is shown before it is enabled, and it is born disabled |
| D. Launch | 3.11, 3.3 | None: a static site with no database, on a domain the operator already owns, is expected to fit the free amounts |
| E. Acceptance | 3.12, 3.13 | None |

**The first real project** is a personal page of the operator: one line of
plain text, a static site with no database, on a domain the operator already
owns, whose DNS is at the vendor the console already speaks with. That domain
receives the operator's e-mail: its records were made outside the console and
are never touched.

Left out of what is proved live, until a project asks for it: a database of
the environment's own and tenants on a project's own domain.

### 3.A Preparation

| # | Step | Done when | Status |
|---|---|---|---|
| 3.1 | Plan of delivery 3, step by step, with what each step costs | The operator approved the plan; this roadmap is adjusted to it | Done: approved on 30 December 2026 |
| 3.7 | Check the facts delivery 3 depends on: how each vendor removes each thing the console makes, what stays behind, for how long, and whether it can be brought back; how an open address reaches a closed service with no guest; a second domain at the DNS vendor and the access it asks for; the cost of an open address that robots visit; the schedule that starts the instance; the rule that skips the `default` networks | Each fact has its source written in `docs/facts.md`, or a free test result | Done on 30 December 2026: read on the vendors' pages; what they do not say is listed in `docs/facts.md` with the step that settles it |
| 3.8 | The part of the family contracts that removes and changes, and the open door, on paper, with the check of how AWS would fit | Contracts recorded in `docs/families.md` and approved | Done on 31 December 2026: decisions 70 to 77 and the part that removes, changes and opens; the AWS check was done from memory, as before |
| 3.9 | Layout of the delivery 3 screens: removing with its confirmation, changing, launching, the automatic start, and giving up a stopped task | The layout is recorded in `docs/layout.md` | Done on 31 December 2026: approved screen by screen, from sketches; decision 78 came out of it |

### 3.B Remove

| # | Step | Done when | Status |
|---|---|---|---|
| 3.10 | What the checks of delivery 2 left to correct: the task of the shared platform waits for a permission that is still arriving, as "Initialize" does; the time a task shows does not count the time it was stopped; what asks for no action leaves "Needs attention"; the rule that skips the `default` networks (step 2.15), set by the operator by hand if they agree | Each one was seen in the hosted console, or is covered by a test and said so | Done on 31 December 2026, at no cost. Seen in the hosted console: what asks for no action is said under the status of the system. Covered by the tests only: the wait for a permission (the platform is already there), the time left out of a task that was stopped (kept from now on, not for older tasks), and the list of secrets, the last line taken out of "Needs attention". The operator decided to leave the `default` networks as they are, with no rule: the console makes no virtual machine, so nothing sits in them |
| 3.5 | Remove a tenant, a component, an environment, a project, with confirmation before each removal. What is removed, what stays and what is lost for good is shown before. Before the first database is erased, a copy is brought back once, to prove that it serves (decision 74), with the amount shown first. With it, one task at a time per environment (decision 75), giving up a stopped task, and a project file that accepts an empty list of environments | A tenant, a component, an environment and a test project are removed from the console; nothing of them is left that the screen did not say would be | Done on 2 January 2027, in the five parts below |

Step 3.5 is built in five parts, approved by the operator on 31 December 2026,
each with its own pull request. Every removal in the cloud waits for the
operator, who presses the button.

| Part | What it builds | How it is checked | Status |
|---|---|---|---|
| R1. Safety | One task at a time per environment, and giving up a stopped task. A task about a whole project, or about the shared platform, holds all of it; one that only uses the shared instance does not hold the platform, so that a task stopped because the instance is off does not prevent turning it on. A task that shows no step for a day was lost, and holds nothing | By the tests, if no task stops until then | Done on 31 December 2026. Seen in the hosted console with the test task: "Give up" asks, ends the task and takes it off what needs the operator. The refusal of a second task is covered by the tests only |
| R2. Tenant | A tenant leaves the project file, then its address and guest list go. One that left the file goes on showing, with "Finish the removal", until nothing of it is left | One of the tenants of the test project | Done on 31 December 2026. Seen in the hosted console: a tenant left the file by a pull request and then the cloud; its address, the name in the DNS and its guest list are gone, the other tenant and the environment go on. The task stopped once, on an empty answer of the vendor read as a failure (corrected since), and "Continue" finished it. Its guest kept the seat, being on the list of another project; a seat given back by a removal is covered by the tests only |
| R3. Component | A component leaves the project file and the workflows, in one pull request, then every environment at once: its path at the address, its schedule, its way into the database, its identity and, last, its program. One that left the file goes on showing, with "Finish the removal". Refused for the only component, and for the only one that answers at the address | One component of the test project | Done on 2 January 2027. Seen in the hosted console: a component with a path of its own left the file and the workflows by a pull request, and then both environments in one task of 9 steps, in 47 seconds; its path at the address of `dev` answers "not found", and the main page goes on opening. The first reading of what it had stopped with no reason shown (corrected since: the reason arrives at the screen, and a region where the project has nothing no longer stops the reading). Covered by the tests only: a component with a schedule, one that uses the database, the refusals, and "Continue" after a stop. The addresses of `uat` were read back by the task and not opened by a guest |
| R4. Environment without database, and project | An environment leaves the project file with the workflow that publishes to it, then the cloud: the addresses, the guest lists, the door, the box and, when it was the last one, the folder of the project. What is in the way is told before the first step, with what to do; an environment with a database waits for R5. Then the project file and the automation leave the repository, which stays. A project file may have no environment while that happens | The second test project, whole | Done on 2 January 2027. Seen in the hosted console: the only environment left the file by a pull request, with the workflow that published to it, and then the cloud in one task of 8 steps, in 26 seconds; a second pull request took the project file and the tests workflow out, and the project left the Overview. The repository stays, with its code, and the folder is gone from the list of the vendor. The task stopped once, at the last step: the list of boxes of the vendor still had the one just removed (corrected since), and "Continue" finished it. Covered by the tests only: an environment with tenants, one with others beside it, what is in the way, and a folder that stays |
| R5. Environment with database | The fresh copy, then the address, the database, its users, the network and the box. With it, what an environment outside its own box was given is taken back: the line of the shared network, and the one that let it read the registry its versions came from | The `uat` of the test project, after a copy was brought back once. About one US cent, shown again before | Done on 2 January 2027, with the instance on for 45 minutes, about one US cent. First a copy was brought back into a database made for the test, and was equal; the database of the test project was empty, so a table of three made-up rows was put in it before. Seen in the hosted console: `uat`, with a tenant in it, left the file by a pull request, and then the cloud in one task of 16 steps, in 2 min 47 s, with no stop. Read at the vendor afterwards: the database, its users and the attachment to the network are gone, the copy made by the task has the three rows, and `dev` goes on answering with its database. Covered by the tests only: the instance turned on and stopped again by the task itself, and the vendor saying that something is still in use |

### 3.C Change

| # | Step | Done when | Status |
|---|---|---|---|
| 3.2 | Change a project: components, environments, properties, by pull request to the project file. With it, any environment by name and properties in place of the `uat` template (decision 71), `uat` leaving the names the console treats apart, the rule of which names a project, a tenant or a component may not take, and the clean alias made at the vendor, today only written in the file | A component is added, an environment with a name the operator made up is added, the clean alias opens the environment it points to, a property is changed from the screen, and the environment runs as the file says | Done on 2 January 2027 |
| 3.4 | Shared instance: optional schedule to turn on (the buttons came with step 2.5) | The schedule is enabled with its cost shown before, the instance starts by itself once, and the schedule is disabled again | Done on 2 January 2027 |

Step 3.2 is built in five parts, approved by the operator on 2 January 2027,
in this order, each with its pull request and its check:

| Part | What it does | Checked when |
|---|---|---|
| M1 | An environment named and described by the operator, in the wizard and in a project that exists; the names that are kept (decision 79) | An environment with a made-up name enters the project file |
| M2 | "Change" an environment: where its versions come from, and whether each asks for a yes | A property changes from the screen |
| M3 | "Add component", and "Change" a component, in the project file | A component enters the project file |
| M4 | What the file asks and the cloud does not have yet is said, and "Apply the change" makes it | The new component runs in the environment |
| M5 | The clean alias, made at the vendor | It opens the environment it points to |

M1 and M2 are done, seen in the hosted console: an environment with a made-up
name was added from the screen, and then changed to ask for a yes before each
promotion; the pull request changed one line. M3 is done, seen there too: a
static site was added from the screen in 9 seconds, its pull request passed
its tests and was merged; the form that changes a component gave a job a
schedule in the file, in 8 seconds, and took it out again. M4 is done, seen
there too: the new static site was made in `dev` in 39 seconds, without
touching the rest, and after its publication the page opened at the address;
the schedule of the job was made in 36 seconds and taken out in 17, the job
staying. No cost in any of them. Not seen live: a component that enters or
leaves the database, a change of address of a component that is there, and a
refusal. M5 is done, seen there too: the clean alias was marked for `dev` by
a pull request of one line and made in 16 seconds; it opened the same pages
as the address of `dev`, a path included, and a guest signed in at one
entered the other without signing in again, while someone outside the list
got the sign-in page. It was then taken off in 12 seconds: its name no
longer exists and `dev` went on answering. No cost. Covered by the tests
only: the alias moving from one environment to another, and leaving with its
environment.

### 3.D Launch

| # | Step | Done when | Status |
|---|---|---|---|
| 3.11 | The first real project, created by the operator with the wizard and seen at a closed address | The page answers at its closed address | Done on 2 January 2027 |
| 3.3 | Launch a project: an open environment on its own domain, costs shown before, with the rules of `prd` and of the clean alias (decision 78) | Anyone opens the page at the project's own domain, with a valid certificate; the records of that domain made outside the console are the same as before | Done on 2 January 2027 |

Step 3.11 is done, seen in the cloud: the wizard made the project in 14
seconds and "Initialize" made `dev` in 2 minutes and 28 seconds; the page was
merged, the console proposed the publication, and at its merge the page
opened at the closed address, for a guest only. No cost. Once the Automation
part could not be read, and read well minutes later; it did not say why, and
now it does, with a way to read again.

Step 3.3 goes in four parts, approved by the operator on 2 January 2027, with
the cost: none to build, none expected for the first project, and at worst
about $65 a month, plus what is sent and the visits past the free ones.

| Part | What | Status |
|---|---|---|
| L1 | "Launch", the page of the parts, and `prd` in the project file | Done on 2 January 2027, seen in the cloud: the task took 8 seconds, and nothing was made outside the repository |
| L2 | The box of `prd` and its first version, promoted | Done on 2 January 2027, seen in the cloud: the box took 1 minute and 3 seconds and the promotion 14 seconds; the ceiling of instances stayed after the promotion, and a call from outside was refused |
| L3 | The address on the project's own domain, still closed | Done on 2 January 2027, seen in the cloud: a task of 9 steps, in 53 seconds; the certificate was valid in under two minutes, the e-mail records of the domain were read equal from outside, who is not on the guest list met the sign-in page, and the operator, on it, saw the page |
| L4 | Open to everyone, and closing again | Done on 2 January 2027, seen in the cloud: opened in 24 seconds (10 steps), closed in 17 (4 steps) and opened again in 26. Read from outside, with no login: the page answers anyone, the clean alias leads to it, `dev` goes on closed, and the records of the domain are equal; closed, the page asks for the login, the alias does not answer and the service refuses |
| L5 | What the first launch showed: a visit without `https` is sent to the same place with it, and the task keeps the cost that was seen | Done on 2 January 2027, seen in the cloud, after the address was closed and opened once more |

### 3.E Acceptance

| # | Step | Done when | Status |
|---|---|---|---|
| 3.12 | What the checks left in the cloud: kept or removed, with a stop before each removal | The operator decided about each item; nothing unknown is left | Doing |
| 3.13 | Acceptance by the operator | The operator changed, launched and removed a project at `aleogr.dev/console` and said it is right | To do |

## Reserved

Each has its place in the design and is built when a real project needs it.

| Item | Decision |
|---|---|
| Portuguese as the first additional language | 39 |
| Dedicated tenant: own services, own database, own version | 45 |
| "Any name" tenants, for products where the customer signs up alone | 35 |
| A database only for one component | 52 |
| One shared instance per region | 26 |
| Native projects: the app component, distribution and device fleet families | 54 |
| Other vendors in each family (AWS, Azure, GitLab…) | 10 |
| The shared platform no longer tied to one cloud (step 3.6 until the plan of delivery 3): one per cloud on its screen, the place, the role that is missing and the way to give it said by the representative, and its tasks written against the cloud contract instead of calling Google's representative. Before the first second cloud | 10, 26 |
| A project's own domain with tenants; a database instance of the environment's own, which the console does not make yet: an open environment that needs one is refused | 18, 29 |
| The operator's own login provider in place of the provisional one | 5 |

## Apart from the roadmap

| Task | Note |
|---|---|
| What the previous project left in the cloud | Done on 16 December 2026, with a stop before each removal: the boxes, the pilot's DNS records and, last, the old shared box. The four empty folders were removed by the operator on 18 December 2026, one at a time and from the inside out, after decision 63 |

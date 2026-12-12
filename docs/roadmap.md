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
| 0 | Design | Doing |
| 1 | Delivery 1, **See**: login and read-only dashboard | To do |
| 2 | Delivery 2, **Create**: wizard and "initialize environment" | To do |
| 3 | Delivery 3, **Change and remove** | To do |
| — | Reserved: built when a real project needs it | Reserved |

## Phase 0: design

| # | Step | Done when | Status |
|---|---|---|---|
| 0.1 | Record the decisions, names, labels and the project file | Decisions 1 to 54 are in `docs/`, the example passes the schema | Done |
| 0.2 | Working agreements in `CLAUDE.md` | The file is in the repository | Done |
| 0.3 | Review of the design under the flexibility premise | The six points were answered and recorded | Done |
| 0.4 | The operator merges the design pull request | The pull request is merged | Waiting |
| 0.5 | Layout of the screens, in a conversation of its own | The layout of the delivery 1 screens is recorded in `docs/` | To do |

## Phase 1: delivery 1, See

Login and a read-only dashboard. Nothing is written anywhere outside the
console's own environment.

### 1.A Preparation

| # | Step | Done when | Status |
|---|---|---|---|
| 1.1 | Plan of delivery 1, step by step, with what each step costs | The operator approved the plan; this roadmap is adjusted to it | To do |
| 1.2 | Check the facts delivery 1 depends on: free tier and price of the hosting, name limits of the cloud, reading costs with borrowed access (item 6), Material Design 3 libraries (item 8) | Each fact has its source written in `docs/`, or a free test result | To do |
| 1.3 | Family contracts on paper for repository, cloud and DNS, read-only part, with the check of how AWS would fit | Contracts recorded in `docs/` and approved | To do |

### 1.B Foundation

| # | Step | Done when | Status |
|---|---|---|---|
| 1.4 | Repository skeleton: `web/` (TypeScript, React) and `api/` (Go), one service serving both | It builds and runs locally; a test proves the service answers | To do |
| 1.5 | Development container (`.devcontainer/`) | The project opens and builds inside it | To do |
| 1.6 | Automatic tests on every pull request (`.github/workflows/`) | A pull request shows the tests running and passing | To do |
| 1.7 | Screen base: Material Design 3 library chosen, themes light, dark and system, every text from translation files (English) | Theme switch works and is remembered; no text is written directly in a screen | To do |

### 1.C Login

| # | Step | Done when | Status |
|---|---|---|---|
| 1.8 | Public presentation at `/` | The page opens without login | To do |
| 1.9 | Login with OpenID Connect (Google as provisional provider) | Login works; tests cover the refusals | To do |
| 1.10 | Only the allowed identity enters, compared by the account's internal number | Another account is refused; the number is in the service configuration, never in the repository | To do |
| 1.11 | Session and `/console` only after login | Without a session, `/console` and the API refuse | To do |

### 1.D Connections, read-only

| # | Step | Done when | Status |
|---|---|---|---|
| 1.12 | Connection with the repository vendor (GitHub): list repositories, read `.aleogr/project.json`, validate it with the schema | A project file is read and validated; an invalid one shows why | To do |
| 1.13 | Connection with the cloud vendor (Google Cloud): find what belongs to the console by labels; read services, jobs, databases and their state | Resources are read live, grouped by project, environment and component | To do |
| 1.14 | Connection with the DNS vendor (Cloudflare): read every record; the token lives in a secret vault | Records are read and grouped by what they do | To do |
| 1.15 | Reading costs per environment and of the shared platform, if step 1.2 showed it is possible | Costs show, with their delay stated; or the step is moved to a later delivery, with the reason | To do |

### 1.E Dashboard

Depends on the layout (step 0.5).

| # | Step | Done when | Status |
|---|---|---|---|
| 1.16 | Projects and environments, with test projects apart | Every project found is listed with its environments | Waiting |
| 1.17 | Status specific to each resource and environment: the system always, tenants apart | The status shown matches the vendor's console | Waiting |
| 1.18 | Version of each component in each environment | The version shown matches what is running | Waiting |
| 1.19 | Every property of a resource available; secret values never shown | Any property the vendor returns can be seen; a test proves secrets are hidden | Waiting |
| 1.20 | Resources made outside the console are shown and marked as never touched | A resource without the labels shows, marked | Waiting |
| 1.21 | DNS records grouped and explained | Project addresses, e-mail and domain proofs show in separate groups | Waiting |
| 1.22 | The shared platform: instance on or stopped, and its cost | The state matches the vendor's console | Waiting |

### 1.F Hosting and acceptance

| # | Step | Done when | Status |
|---|---|---|---|
| 1.23 | The console's production environment, set up by hand with guidance, after the operator saw the cost and said yes | The service runs in its own project | To do |
| 1.24 | Publication by workflow on merge | A merge publishes the new version with no manual step | To do |
| 1.25 | `aleogr.dev` points to the service | The address opens the public presentation with a valid certificate | To do |
| 1.26 | Acceptance by the operator | The operator logged in at `aleogr.dev/console`, saw the real state and said it is right | To do |

## Phase 2: delivery 2, Create

Detailed when delivery 1 is accepted.

| # | Step | Status |
|---|---|---|
| 2.1 | Free test of the Cloudflare rule in front of services protected by login (items 1 to 3 to verify); talk again if it does not work | To do |
| 2.2 | Plan of delivery 2 | To do |
| 2.3 | The notebook: task progress and history | To do |
| 2.4 | Write part of the family contracts | To do |
| 2.5 | The shared platform, created with the first project | To do |
| 2.6 | The wizard: create a project from scratch (repository, project file, components) | To do |
| 2.7 | "Initialize environment": box, services, jobs, static sites, database, addresses, labels | To do |
| 2.8 | Composite actions, reusable workflows and devcontainer features for the projects | To do |
| 2.9 | Guest lists per environment; per tenant if the test allows | To do |
| 2.10 | Promotion: all components or one alone, with confirmation where the environment asks | To do |
| 2.11 | Tenants in the shared model | To do |

## Phase 3: delivery 3, Change and remove

Detailed when delivery 2 is accepted.

| # | Step | Status |
|---|---|---|
| 3.1 | Plan of delivery 3 | To do |
| 3.2 | Change a project: components, environments, properties, by pull request to the project file | To do |
| 3.3 | Launch a project: environment on its own domain, costs shown before | To do |
| 3.4 | Shared instance: button to turn on, optional schedule | To do |
| 3.5 | Remove a tenant, a component, an environment, a project, with confirmation before each removal | To do |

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
| The operator's own login provider in place of the provisional one | 5 |

## Apart from the roadmap

| Task | Note |
|---|---|
| What the previous project left in the cloud | A separate task, with a stop before each removal (open point 3) |

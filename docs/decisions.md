# Design decisions

The decisions below were approved by the operator. A change to any of them
is agreed with the operator first and then recorded here.

## Product

| # | Decision | Why / details |
|---|---|---|
| 1 | **A web console at `aleogr.dev`, used only by the operator.** | Overview of all projects and environments, a wizard to create from scratch, screens to change and remove. Only one person ever enters the console: there is one allowed identity, no list of people, no roles, and no place reserved for them (confirmed in the flexibility review). |
| 2 | **Clean start.** New code in this repository. | The previous project (`aleogr-backup`) is memory only: its rules and lessons are consulted, nothing is copied. |
| 3 | **One application (SPA).** Public presentation at the root, the console under a path after login. | Fewer pieces, one look, one address. Search visibility does not matter. |
| 4 | **One small service behind it, which sleeps when unused.** | Holds the rules, finishes long tasks even with the tab closed, keeps the Cloudflare token. |

## Access

| # | Decision | Why / details |
|---|---|---|
| 5 | **Login with the open standard (OpenID Connect).** | A ready-made provider is the provisional doorkeeper now. When the operator's own IAM exists, it is swapped by configuration. |
| 6 | **Identity is separate from connections.** Each vendor is a connection the operator authorizes. | Access is borrowed while the session lasts; no strong key is stored. The one exception is the Cloudflare token, kept in a secret store: the operator puts it there and the console only reads it, so that connection is not started or ended from the screen (agreed in step 1.14). A borrowed access is kept in the operator's browser, in a cookie the service seals with its own key: neither the browser nor the screen can read it, nothing is stored at the service, and it stops counting when the session ends or the operator signs out. Each vendor is asked for the smallest access that lets the console read; where a vendor has no read-only access for a service, the smallest one it accepts is asked, never the full access to the cloud. A long task that must go on with the tab closed (delivery 2) takes the access with it when it starts. How it keeps it is decision 60. |
| 38 | **The provisional doorkeeper is Google** ("Sign in with Google"). | It speaks the full open standard, is free and adds no new piece. The single allowed identity is kept in the service configuration by the account's internal subject number, never by e-mail and never in the repository. Signing in with Google gives no access to Google Cloud: that remains a separate connection. |

## Data

| # | Decision | Why / details |
|---|---|---|
| 7 | **No database of its own.** Configuration lives in each project's repository; state is read live. | Zero cost when idle, nothing to watch, nothing to lose. If the dashboard gets slow, a temporary summary. |
| 8 | **An erasable notebook** for task progress and history. | Arrives with delivery 2, when tasks exist. Free storage, nothing to switch on. Erasing it loses nothing about the projects. |

## Engine

| # | Decision | Why / details |
|---|---|---|
| 9 | **APIs directly.** No terminal program underneath. | Faster (many queries at once), structured errors, a light service. |
| 10 | **Families with a contract.** Each vendor is a module that fulfils its family's contract. | Before closing each contract, check on paper how AWS would fit, so it is not born shaped like Google Cloud. The family map comes from section 9 of the previous project's design document. |
| 11 | **No Terraform.** Each representative is written natively. | It would cover only the infrastructure families and bring a second way of working, a state file and a terminal program. A representative may use it internally later without anything else changing. |

## Technique and cost

| # | Decision | Why / details |
|---|---|---|
| 12 | **Service in Go, screen in TypeScript with React.** | Go is the language of the operator's projects. |
| 13 | **A single Cloud Run service** serves the screen and the API, in its own cloud project. DNS at Cloudflare. | One deployment, free tier, a container that runs the same on any cloud. The console's first environment is assembled by hand, with guidance. |
| 14 | **Minimum cost.** A shared platform with one database instance split among the environments that choose it, stopped when unused. | With the templates, `dev` and `uat` use the shared one and `prd` has its own. |
| 15 | **Names and the shared platform are redesigned without looking at what exists.** | Only afterwards compare: if the current shared platform fits, adopt it; if not, recreate it. Settled by the operator on 16 December 2026: the old shared box was removed, with nothing in it worth keeping, and the console creates the new platform (roadmap step 2.5). |
| 55 | **`aleogr.dev` reaches the service through a Cloudflare Worker.** | Chosen by the operator among the ways in [facts.md](facts.md): it is the one whose free amount is written by the vendor (100 thousand requests a day), and the vendor warns of no slowness in it. The load balancer costs about US$ 18 a month; Cloud Run domain mapping is in preview, with a warning of latency and no stated price; Firebase Hosting needs billing and lets only one cookie through. The Worker only changes where a visit goes; it lives in `edge/`. The address the cloud gave the service stays open: the Worker reaches the service through it. |
| 56 | **A closed address is closed in two places: the guest list at Cloudflare, in front of the Worker, and a service that accepts only the Worker.** | Chosen by the operator after the free test of roadmap step 2.1, written in [facts.md](facts.md). Cloudflare Access (free plan, up to 50 guests) stops whoever is not on the list before the Worker runs. The service requires authentication, so its own address from the cloud answers nobody else. The Worker proves itself to Google with the guest's token from Cloudflare, which Google trusts by federation: no key and no secret is stored. Guests sign in with a one-time code sent by e-mail; signing in with Google can be added later. The lists of decision 47 live at Cloudflare. The console itself keeps its own login (decision 5) and is not behind Access. Kept as reserve: the list alone, with the service open at its cloud address, and Google's own sign-in on the service. |
| 57 | **A static site is hosted as a small service in the box of its environment.** | Chosen by the operator in roadmap step 2.4, among the ways in [facts.md](facts.md). The service only hands out the files; it is created with the environment, in the same box as the project's other components, with the same labels, and is removed with them. It is closed, versioned and promoted exactly as a service (decisions 51 and 56), so nothing new is built for sites, and it costs nothing within the free amounts of the cloud. The price is a slower first visit after the service has slept. Keeping the files at Cloudflare stays possible later for a launched project that needs the speed. |
| 58 | **Nothing is created loose: every item has an owner.** | Asked by the operator in roadmap step 2.4. An item belongs to the console itself, to one environment of one project, or to the shared platform. It is created in the owner's place and carries the owner's mark from birth; what helps the console itself lives in the console's box. Where a vendor has no boxes or labels, the mark goes in a tag or in the description ([families.md](families.md)). |
| 59 | **Writing to GitHub goes through a second GitHub App.** | Chosen by the operator in roadmap step 2.14, from what the vendor says ([facts.md](facts.md)): the permissions of a GitHub App are fixed where it is registered, and nothing is chosen at the moment of authorizing. So one app that could write would give every connection the power to write, including the ones meant only to read. The first app stays as it is and only reads. A second app, registered by the operator, has the permissions to write; raising the access is authorizing it, and lowering is ending its token, which leaves the reading untouched. Each app is installed on its own. |
| 60 | **A queue wakes the service for each step of a task, and the task carries its access sealed in the notebook.** | Chosen by the operator in roadmap step 2.3, from what the vendor says ([facts.md](facts.md)): the service stops working as soon as it answers, so a task cannot simply go on inside it. A queue of the cloud (Cloud Tasks, free for this use) calls the service once per step; the tab may be closed. The notebook (decision 8) is the free Firestore database of the console's own project. This is the one exception to "nothing is stored at the service" of decision 6: while a task runs, the access it took is kept in its notebook entry, sealed with the service's key, and erased when the task ends or stops. Only the access itself is kept, never what renews it, so what is stored stops working by itself within hours. A stopped task takes the access again from the operator's browser when it is continued. |
| 61 | **The automation of a project is reusable workflows of this repository, pointed to by an exact commit.** | Approved by the operator in roadmap step 2.8; it closes open point 1. The first pieces test a component in Go (service or job) and a static site, and build the image of each without publishing ([automation.md](automation.md)). A project points to them by a full commit, as the vendor recommends, and only a task of the console moves that point, by a pull request. Composite actions wait until two workflows share steps. The image of a static site (decision 57) holds its files, handed out by a small server: of the ways in [facts.md](facts.md) it is the one that is built, published and promoted exactly as a service, with no beta command and no bucket. The development container of a project uses the official pieces for Go; no feature of ours is published until there is something of ours to install, since each published feature asks for a manual step at the vendor. |
| 62 | **The shared database instance has no public address; the services reach it by a private network of the shared platform, shared with each environment's box.** | Chosen by the operator at the start of roadmap step 2.5, from what the vendor says ([facts.md](facts.md)). A public address is charged while the instance is stopped, nearly as much as the instance running, so the shutdown of decision 14 would save close to nothing. A private address has no charge, and a service or a job reaches it with no fixed cost only through a network shared between boxes of the same organization. The price: the platform holds a network, each environment that chooses the shared instance is attached to it when it is initialized, and the programs connect to the private address. If the first creation shows that the smallest machine does not accept this, the choice comes back to the operator. |
| 63 | **Each project has a folder in the cloud, and the boxes of its environments sit inside it.** | Chosen by the operator on 18 December 2026, in roadmap step 2.7, from what the vendor says ([facts.md](facts.md)): a box may sit in a folder, a shared network reaches boxes of any folder when the role to share is held at the organization, and folders cost nothing. The folder is named after the project and is made with its first environment; the console's own box and the shared platform stay outside any folder. A test project has its folder like any other: "apart" is how the console shows it. Creating folders asks a role the operator gives by hand, once, as for sharing a network. |
| 64 | **In an environment that always takes the newest version, the project's own automation puts it to run when a pull request is merged.** | Chosen by the operator on 18 December 2026, in roadmap step 2.7, from what the vendors say ([facts.md](facts.md)). The workflow tests, builds the image, publishes it and puts it to run, with no stored key: it proves who it is with a token signed by the repository's vendor and acts as an account of the environment's box that can only publish there. "Initialize environment" creates what that takes. It does not depend on the console being open; the console reads the running version live. Promoting to another environment stays a button of the console (decision 33). |
| 65 | **One door per environment.** | Chosen by the operator on 18 December 2026, in roadmap step 2.7, from what the vendor says ([facts.md](facts.md)): a door serves many addresses and the free plan has 100 doors. Every address of the environment (the main one, a component with its own hostname, each tenant) goes through the same door, which knows where each one leads. A change to one environment touches no other; a mistake in a door affects the addresses of that environment only. The guest list of a tenant (decision 47) sits in front of the same door, on the tenant's address. |
| 66 | **A copy of each database goes to the backup bucket every night, by itself.** | Chosen by the operator on 18 December 2026, in roadmap step 2.7, from what the vendor says ([facts.md](facts.md)): the vendor has no schedule for these copies, and the instance takes one copy at a time. Shortly before the automatic shutdown, a small piece of the shared platform goes through the databases of the instance and sends one copy of each to the bucket of decision 26, one after the other, each under its own name. It depends on neither the operator nor the console being open, and one environment can be given back its data without touching the others. A night when the instance stayed stopped has no copy, and nothing changed that day. The exact way and its cost are checked against the vendor's documentation before it is built (part E of step 2.7); if it is not free, the operator sees the amount first. |
| 67 | **A program enters the database of its environment as itself, with no password.** | Chosen by the operator on 20 December 2026, in roadmap step 2.7 (part E), from what the vendor says ([facts.md](facts.md)). The other way, a user with a password kept in a secret, is charged past the six secrets a billing account has free, and the console's own already take them. Each service or job that uses the database is a user of it under the identity it runs as; the vendor confirms who it is, by a pass that lasts an hour, over an encrypted connection. No password exists, so none is stored, shown or rotated. The price: the program asks for the pass and gives it where a password would go, and the shared instance has this way of signing in switched on. A limit of the shared instance, with either way: a user of one database is not kept from the others by the vendor's interface; that takes statements inside the database, which the console does not reach. |
| 68 | **A promoted version runs from the registry of the environment it comes from.** | Chosen by the operator on 29 December 2026, in roadmap step 2.10, from what the vendor says ([facts.md](facts.md)). The image is not copied: the environment that receives is allowed to read the registry of the one that gives, and its services, jobs and static sites take the same image, named by its exact digest, so what runs is what was tested. The vendor keeps its own copy of an image while a version that uses it serves. The other way, a copy in the registry of the environment that receives, has no call at the vendor: it takes a tool running somewhere and one more trust with no key. The weak side: an image erased from the registry it came from cannot be put to run again later. |
| 16 | **First delivery: login and a read-only dashboard.** | The simplest option. Proves login, connections and hosting without writing anywhere. |

## What the console shows

| # | Decision | Why / details |
|---|---|---|
| 17 | **Every DNS record is shown as it is at the provider**, grouped by what it does. | The console explains each record (project addresses, e-mail, domain proofs) and only changes the ones it created. Records made outside are shown and never touched. |
| 37 | **The console lives at `aleogr.dev/console`.** | It is the name vendors themselves give to this kind of screen. |

## Interface and completeness

| # | Decision | Why / details |
|---|---|---|
| 39 | **The interface is in English by default and is built ready for other languages.** | Every text on screen comes from translation files from the first delivery on; nothing is written directly in the screens. The operator can choose the language. Portuguese is the first additional language, added later. The choice is kept in the browser. |
| 40 | **Three themes: light, dark and system.** | The operator can choose; system is the default and follows the device. The choice is kept in the browser. |
| 41 | *Withdrawn.* | Was a layout decision. The layout is recorded in [layout.md](layout.md). |
| 42 | **The console is complete: anything relevant to administering the platform and the projects that a vendor's API can provide is shown, organized, in an appropriate place.** | It is a premise, not a closed list: not everything can be foreseen now, and each delivery adds more. When choosing what a screen shows, the default is to show it. |
| 43 | **Every property of a resource is available.** | For any resource the console shows, the operator can see the fields the console chose and explains and, besides them, every other property the vendor's API returns. This is what guarantees completeness without foreseeing everything. Secret values (passwords, tokens, secret contents) are never shown, even when an API returns them; the console only shows that they exist. |
| 44 | *Withdrawn.* | Was a layout decision. The layout is recorded in [layout.md](layout.md). |

## Environments, names and labels

Patterns and examples are in [naming.md](naming.md).

| # | Decision | Why / details |
|---|---|---|
| 18 | **Environments are a free list per project: each has a name and its own properties. `dev`, `uat` and `prd` are ready-made templates.** | The properties: how it receives versions (always the newest, or promoted from which environment, with or without its own confirmation), database (shared instance or its own), access (closed or open), address (under `aleogr.dev` or on its own domain), whether the clean alias points to it, and its tenants. The templates: `dev` gathers the day's work and always runs the newest version; `uat` (User Acceptance Testing) is where guests use and validate the product; `prd` is for real customers, open, on its own domain, with its own database. An extra environment (a demo, a training one) is created in the console, with its cost shown first. Automatic temporary copies stay out of the design. |
| 19 | **Short project name: 3 to 14 characters, lowercase letters and digits only, starting with a letter, no hyphen, never changes.** Free display name. | The short name goes into resources. It starts with a letter because service and database names must. `shared` and `aleogr` are reserved. Component, tenant and environment names follow the same rule. Project, component and tenant are never `dev`, `uat` or `prd`. Project name plus environment name have at most 17 characters together, because the name of the box in the cloud is limited to 30. The display name appears only on screens and can change at will. |
| 20 | **A hyphen separates everything; underscore only in database names.** | Google and DNS do not accept underscores; PostgreSQL is awkward with hyphens. |
| 21 | **Every environment box carries a random 4-character suffix.** | Google does not allow reusing the name of a removed box for 30 days: rebuilding an environment needs a new name. |
| 22 | **The console recognizes what is its own by labels:** `aleogr-project`, `aleogr-environment`, `aleogr-component`, `aleogr-managed=true`. | Without the labels a resource is "made outside" and is never touched. |
| 23 | **Addresses have a single level under `aleogr.dev`; the component goes in the path or, with its own hostname, in front of the name.** | One level allows Cloudflare's free proxy. By path: `loja-uat.aleogr.dev/api`. Own hostname: `api-loja-uat.aleogr.dev`, still a single level. The clean alias (`loja.aleogr.dev`) points to the environment marked for it; if that environment is on its own domain, the alias redirects to the domain. With the templates: it points to `uat` until launch and to `prd` afterwards. |
| 24 | **Two phases, Incubation and Launched, told by having or not an open environment on its own domain.** There is no phase field. | Launching is an operation of the console, with costs shown first: it creates the environment from the `prd` template, with its own database and domain, and points the domain. It is born with an empty database. Nothing is removed: the other environments stay. |
| 25 | **An environment on the shared instance is offline while the instance is stopped.** | Nights and weekends. It is for demonstrating, not for real customers. The console makes this visible. |
| 26 | **One shared platform per cloud, created by the operator on the Shared platform screen before the first environment that uses it.** | Changed with the operator on 18 December 2026, in roadmap step 2.5: before, it was created with the first project on that cloud. Holds the database instance, the automatic shutdown, the backup bucket (30 days) and the spending alert. Named `aleogr-shared-<suffix>`, labelled `aleogr-project=shared`. The domain at Cloudflare and the console itself are outside it. The platform has one database instance per cloud, in one region; an environment in another region can still choose it, and the console warns that the program is far from the database and that the data stays in the instance's region. Reserved, not built: one shared instance per region used, created when the first environment of that region asks for it, with the cost shown before. The instance's name already carries its region (`aleogr-shared-<region>`), so a second one needs no renaming. |
| 27 | **The instance is started by a button on the dashboard, with an optional automatic schedule.** | The schedule starts disabled; the monthly cost is shown before enabling it. Shutdown at night and on weekends is always automatic. |
| 28 | **A component's address is `main`, `path`, `host` or `none`.** | `main`: the project address. `path`: the project address plus `/<component>`, made by a Cloudflare rule the console creates (free up to 100 thousand requests a day on the account; then US$ 5 a month). `host`: its own hostname, `api-loja-uat.aleogr.dev`; on the project's own domain, `api.loja.com.br`. `none`: no address. Components by path share cookies on the same address; anything sensitive, or anything a third party must call on a hostname of its own, uses `host`. `host` is also the way out if the Cloudflare rule does not work. A tenant cannot have the name of a component of the project, because both go in front of the name. With a tenant: `acme-api-loja-uat.aleogr.dev`; on the project's own domain, to define during construction. |
| 29 | **Tenant in front, on a single level:** `acme-loja-uat.aleogr.dev`; launched, `acme.loja.com.br`. | A tenant is one more address for the same program and reaches the components at its own address (`acme-loja-uat.aleogr.dev/api`). Different code per tenant is out of the design: that is another project. A tenant with its own running instance or its own database is reserved, not built: see decision 45. |
| 32 | **Everything under `aleogr.dev` is closed, with a guest list.** Open: only an environment on its own domain. | The reason is cost: robots find any public address and every visit wakes the service. Exceptions: a component marked public (for example an API that receives payment notifications) and the console's public presentation. |
| 33 | **The version running in each environment stays out of the file; promoting is a button.** | The version belongs to each component within the environment. Promoting takes all components together or a single component alone, chosen at that moment; when all are on the same version, that is the version of the environment. Each environment says in the file how it receives versions: always the newest, or promoted from which environment, with or without its own confirmation. With the templates: `dev` always runs the newest, `uat` receives from `dev`, and `prd` receives from `uat` and asks for its own confirmation. |

## The project file

Field by field in [project-config.md](project-config.md).

| # | Decision | Why / details |
|---|---|---|
| 30 | **The file keeps only what the operator chose.** | What is calculated (resource names, addresses) is written nowhere. What is born in the cloud (suffix, running or stopped) lives there. |
| 31 | **The file writes every choice, including accepted defaults and every "no".** | Accepting a default is a choice made that day. Changing a default of the console only applies to new projects. |
| 34 | **The file names the vendor of each family used, spelled out, and the choice is per project.** | Repository, cloud, database, image registry and, for each environment on its own domain, the DNS of that domain. A project has one cloud for all its environments, so that tests and production never run on different clouds; the region is chosen per environment (tests in a cheap region, production near the customers or in the country the data must stay in). The shared database instance lives in one region; the console warns when an environment in another region chooses it. The DNS of `aleogr.dev` belongs to the console and is not in the file. |
| 45 | **Two tenant models, shared and dedicated, for services and for the database. Shared is built now; dedicated is reserved.** | Shared: the tenant is one more address for the same services and its data lives in the environment's database. Dedicated: the same code running as the tenant's own instance, or the tenant's own database. The file, the names and the `aleogr-tenant` label already have the place for dedicated, but only shared is accepted until a real project needs it. Versions are a choice per tenant: it follows the system, or it has its own. A shared tenant always follows the system, because the program is one. A tenant has its own version only with dedicated services and a dedicated database: two versions of the program on the same database only work while every database change stays compatible with the older version. A tenant with its own version receives versions only when the operator promotes to it (all components or one alone), from the same source as its environment and with the same confirmation. To define when it is built: whether a dedicated database is a database in the same instance or an instance of its own, and whether a tenant can change model after it is created. |
| 46 | **Status is always specific: of that resource, in that environment; in an environment with tenants, of that resource, of that tenant, in that environment.** | What has status is the resource (service, database, address), and it is always stated together with whom the resource serves. There is always the status of the system: environment and resource ("the api of uat", the address `loja.com.br`), whether tenants exist or not. In an environment with tenants there is, apart from it, the status per tenant: environment, tenant and resource ("the api of acme in prd", the address `acme.loja.com.br`). In the shared model the same service appears once for each tenant, with the same status; in the dedicated model each tenant has its own. Having tenants is seen per environment: a project may have tenants in `prd` and none in `dev`. Any summary (of a tenant, of an environment) is only a way of showing these statuses and is part of the layout, which is open. |
| 47 | **The guest list is per environment and, apart from it, per tenant.** | Each closed environment has the list of the system: whoever is on it opens every address of that environment, including the tenants'. In an environment with tenants, each tenant also has its own list: a guest of `acme` opens `acme-loja-uat.aleogr.dev` and does not open `beta-loja-uat.aleogr.dev` nor the address of the system. The lists live in the cloud, never in the project file or in a repository. |
| 48 | **Costs are per environment; the shared platform apart, not split; per tenant only what is dedicated.** | The cloud bills per box, and each environment is a box. The shared database instance is a cost of the platform and is not divided among projects, because it is not possible to say exactly how much belongs to each. The `prd` instance is a cost of the project's `prd`. A shared tenant has no separable cost; a dedicated one (reserved) will have the cost of its own resources. |
| 49 | **Variables and secrets belong to each component within the environment.** | The api of `uat` has its own, the web of `uat` has its own, and the same component has different values in `dev`, `uat` and `prd`. It is how the cloud keeps them, and a component does not see a secret it does not need. A shared tenant has no variables or secrets in the console: what is specific to a customer is data of the program and lives in the project's database. The service of a dedicated tenant (reserved) will have its own. The console shows the name of each secret and never its value. |
| 50 | **Premise: the greatest flexibility.** It is not yet known which systems will be created; the design supports different scenarios whenever possible. | When in doubt between two forms, choose the one that leaves room for more scenarios. When building everything now is expensive, use "reserve now, build later": the file, the names and the labels are born with the place, and construction waits for a real project (as with the dedicated tenant and the "any name" mark). Flexibility does not override minimum cost nor the rule of showing the amount before spending. |
| 51 | **A component has a kind: service, job or static site.** | Service: a program that waits for requests or for work, with or without an address. Job: a program that runs, finishes and stops; it starts by a schedule or on demand, and has no address. Static site: only files, with no program behind it; it always has an address. All three follow the same rules for names, labels, versions and promotion. The status of a job is the result of its last run. How a static site is hosted: decision 57. To define during construction: whether a job's schedule can differ per environment. |
| 52 | **The database is optional per project; a database of its own for one component is reserved.** | A project says whether it has a database. Without one, no environment gets a database, nothing is created and nothing is charged for it; adding one later is an operation of the console, with the cost shown before. With one, each environment has one database, shared by the components that use it; each component says whether it uses it. Reserved, not built: a component with a database only for itself, separate from the others. The file and the names already have its place (`<project>_<environment>_<component>_<suffix>`). |
| 53 | **The visual language follows Material Design 3.** | It sets how buttons, colors, type, spacing and messages look; it does not decide the layout, which stays open. Light and dark schemes come from it (decision 40). Elements of Material 3 Expressive enter only where they help to find the main action; which ones is decided in the layout conversation. The library is chosen during construction, after checking the current state of each one; if none fits, the rules are followed with components of our own. Material 3 has no data table specification, so tables are designed by us in the same style, in a compact density. |
| 54 | **Native projects are reserved: a fourth kind of component, the app, and two new families.** | An app is built and delivered to where it runs (Windows, Linux, Android, iOS, firmware of a device) instead of running in the cloud. It lives in the same project as the services behind it and follows the same rules for names, labels, versions and promotion. What is an environment for a hosted component is a distribution channel for an app: publishing is building the package, promoting is moving the same package to the next channel, the guest list is the list of testers, and the status is the result of the last build, the situation at the store and the version in each channel. New families, reserved: distribution (release pages, stores, remote update services) and device fleet (where devices register and receive firmware; shows how many devices run each version). Signing certificates are secrets: the console shows their expiry date and warns before it, never the content. Out of reach: writing firmware to a device plugged into a computer, testing on physical devices, and store review times. Reserved, not built: the three deliveries stay web, and construction waits for the first real project, which says which target and which store come first; store accounts and build machines that cost money are shown before. The file does not accept the kind `app` yet. |
| 35 | **Tenants are a list per environment.** | Each entry says the tenant's name and its model for services and for the database. A test tenant should not exist in production, and a real customer need not exist in the test environments. Reserved for later, only in an environment on its own domain: an "any name" mark, for products where the customer signs up alone. |
| 36 | **The file is `.aleogr/project.json`, in JSON, with keys in English.** | Repository block: visibility (private by default; public asks for its own confirmation), description, extra topics and 5 settings. A `test` key at the top for test projects. No free-text note. A project has one repository, with all its components inside, each in its own folder; a component in a separate repository is out of the design, with no reserved place (confirmed in the flexibility review). The folder of a component is a free choice, written in the file; the default is the component's name, and `.` is the root of the repository. Two components never share a folder, and one is never inside another's. The guest list never goes in the file. |

## Families

The console knows only each family's contract. The wizard offers, in each one,
the available representatives. **Bold** ones are built first; the others arrive
when a real project needs them.

| Family | Representatives |
|---|---|
| Repository | **github**, gitlab, bitbucket |
| Cloud | **gcp**, aws, azure |
| DNS | **cloudflare**, aws-route53, gcp-cloud-dns |
| Door: what stands in front of an address and holds its guest list (added in roadmap step 2.4) | **cloudflare**, aws-cloudfront |
| Database | **gcp-cloud-sql**, aws-rds, azure-sql |
| Image registry | **gcp-artifact-registry**, ghcr, aws-ecr |
| Language | **go**, typescript, python, java |
| Distribution (reserved, decision 54) | github-releases, google-play, apple-app-store, microsoft-store, remote update services |
| Device fleet (reserved, decision 54) | To choose with the first real project |
| Secrets, storage, cache, CDN, hosting, monitoring, e-mail, SMS, payments… | As needed |

## Deliveries

| # | Name | Content |
|---|---|---|
| 1 | **See** | Login and a read-only dashboard with every project and environment. |
| 2 | **Create** | The wizard and the "initialize environment" button. Task progress and history arrive here. |
| 3 | **Change and remove** | Change what exists and remove, with confirmation before each removal. |

## To verify during construction

Stated from memory or not yet proven. Check each one before building on it.

1. Delivery 2 **starts** with a free test: the Cloudflare rule in front of
   Cloud Run services protected by login. Also check whether it removes the
   need to map the hostname to Cloud Run (and the wait of about one hour for
   the certificate) and whether it can apply to the path only. If it does not
   work, talk again before building. **Checked in step 2.1: it works, and the
   hostname is given to the Worker, not mapped to Cloud Run; the certificate
   was ready within minutes. The path-only rule was not tested; see
   [facts.md](facts.md) and decision 56.**
2. How login to closed environments works with the rule in front.
   Also whether access can be blocked per tenant address when one service
   answers all tenants; if it cannot, the guest list per tenant stays reserved,
   like the dedicated tenant. **Checked in step 2.1 for the login: a one-time
   code by e-mail, then the Worker is let in by Google without a key. The list
   per tenant address was not tested: it is designed on paper in step 2.9
   before anything is built.**
3. Cloudflare's free certificate covers `*.domain` (one level). **Checked:
   confirmed; see [facts.md](facts.md).**
4. Cloud Run publishes a test revision of a service at no cost while idle. **Checked:
   true with zero minimum instances; see [facts.md](facts.md).**
5. Merging by rebase on GitHub loses the commit signature. **Checked:
   confirmed; see [facts.md](facts.md).**
6. Whether the cloud lets costs be read with borrowed access, and with what
   delay. **Checked: possible through the billing export, with about a day of
   delay; see [facts.md](facts.md).**
7. A scheduled job costs nothing while it is not running. **Checked: true for
   the job, false for its schedule, which costs past the third of the billing
   account; see [facts.md](facts.md).**
8. Which web libraries implement Material Design 3 today, how complete and
   maintained each one is, and whether any brings Material 3 Expressive.
   **Checked: see [facts.md](facts.md); the choice is made in step 1.7.**

## Open points

1. *Closed.* Which pieces of automation come first: decision 61.
2. *Closed.* What the previous project left in the cloud was removed, with a
   stop before each removal. The four empty folders were removed on 18
   December 2026; where boxes sit is decision 63.
3. The console's own box was assembled by hand and carries no labels, so the
   console shows it as not managed. Whether and how it is marked as the
   console's own (decision 58).

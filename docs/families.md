# Family contracts

What the console asks of each family, whatever the vendor (decision 10). This
file has the **reading part**, built in delivery 1, and the **writing part**,
for delivery 2 (roadmap step 2.4): what the console may create and change.
The **part that removes, changes and opens** is for delivery 3 (step 3.8).

A contract is on paper here: what is asked and what comes back, in plain
words. The code follows it. Before each contract was closed, it was checked
against how AWS would fit, so that it is not born shaped like the first vendor.

Status: approved by the operator, the reading part in delivery 1 and the
writing part in roadmap step 2.4.

## What every family has in common

### The connection

Every representative answers the same questions about its connection. This is
what the Connections screen shows.

| Asked | Comes back |
|---|---|
| Status | Connected, expired or not connected |
| Account | The name of the account or organization the access belongs to |
| How the access is kept | Borrowed for the session, or a token in the secret store |
| Since when, until when | Two moments; "until" may be "with the session" or "no end" |
| What the console can do with it | The list of permissions, in plain words |
| Last error | What failed and when, or nothing |
| Connect, disconnect | The two actions; they change the access of the console and nothing at the vendor |

### Every item that comes back

| Part | What it is |
|---|---|
| Identifier | The vendor's own, kept as it is; the console never builds or guesses one |
| Link | The address of the item in the vendor's console |
| Explained fields | The fields the contract names, with the same meaning for every vendor |
| Every other property | Everything else the vendor returned, as it came (decision 43) |
| Managed | Yes or no. The representative answers; the console never works it out by itself |
| Read at | When it was read |

Secret values never leave the representative: it removes them before
answering, and a test proves it (decision 43). Where it took a value out it
leaves one fixed word, the same for every vendor, and the screen writes
"Value never shown" there. Besides the values of variables and what a
scheduled job sends, it takes out any value whose name says it is a password,
a key or a token. A reference to where a secret is kept is not a value, and
stays.

### Status in common words

The vendor's own word is always shown. Beside it, the representative gives one
of five common words, so that screens can sort and count.

| Common word | Meaning |
|---|---|
| Fine | Working as expected |
| Needs attention | Failing, or not as configured |
| Stopped | Exists and is off on purpose |
| Absent | Expected and not found |
| Unknown | The vendor did not say, or could not be asked |

### Errors in common words

| Error | Meaning |
|---|---|
| Not connected | There is no access |
| Expired | The access ended |
| Refused | The access does not allow this |
| Not found | The item does not exist |
| Too many calls | The vendor asked to slow down |
| Vendor unavailable | The vendor did not answer |

### What a representative can do

Not every vendor has everything. Each representative declares what it can do
(for example: releases, proxy, costs). A screen shows a column or a part only
when the representative can fill it.

### Reading only

Every operation above this line and in the three family sections that follow
only reads. Where the vendor cannot limit the access to reading (see
[facts.md](facts.md)), reading only is guaranteed by the reading operations
having no way to write and by tests. The operations that write are apart, in
"The writing part".

## Repository family

Representative built first: `github`.

| Asked | Comes back |
|---|---|
| List the repositories | For each: name, owner, visibility, last change, whether it has a project file |
| Read the project file of a repository | The content of `.aleogr/project.json` and the point in history it was read from; or "no file" |
| List the versions of a repository | Tags, and releases where the vendor has them (a declared ability) |

- **Managed** means: the repository has a project file. Without one it shows
  on Not managed.
- **Access (`github`)**: a GitHub App with "Contents: read" and "Metadata:
  read", installed by the operator on the repositories chosen. The access
  token lasts eight hours and is renewed while the session lasts. Only what
  the app is installed on is seen; the Connections screen says so.
- **Reading the file (`github`)**: from the newest point of the repository's
  main line. Knowing which repositories have a file costs one call per
  repository.

**How AWS would fit (CodeCommit).** Listing repositories, reading a file and
listing tags fit. There are no releases: that is why releases are a declared
ability and not part of the contract. Access is not borrowed by a consent
screen but by assuming a role for a time: that is why "how the access is kept"
is a sentence the representative writes, not a fixed list.

## Cloud family

Representative built first: `gcp`.

| Asked | Comes back |
|---|---|
| List the boxes | For each: identifier, name, where it sits in the vendor's hierarchy, labels, status |
| List the resources of a box | For each: kind, name, region, status, labels, and the fields of its kind |
| Read one resource | The same, with every other property |
| Read the costs of a period (a declared ability) | Per box: the amount, the currency and up to when the vendor has counted |

Kinds the contract names: service, job, scheduled job, static site, database
instance, storage bucket, secret, image registry, and "other" (shown with its
vendor's kind).

Fields by kind:

| Kind | Fields |
|---|---|
| Service, job | Version running, addresses, whether it is open or closed, names of variables and of secrets (never values), last deployment |
| Scheduled job | What it runs, when, last run and its result |
| Database instance | Engine and its version, on or stopped, size, which boxes use it |
| Secret | Name, versions and their state; never a value |

- **A box** is where resources and billing live: a project in `gcp`. Its
  identifier is whatever the vendor gives; the console asks nothing of its
  length or shape.
- **Labels** are pairs of key and value. **Managed** means: the item carries
  `aleogr-managed=true` (see [naming.md](naming.md)).
- **Regions**: the representative reads every region the box uses and says
  which regions it read.
- **Access (`gcp`)**: borrowed from the operator, with the smallest scope
  each service accepts, as tested ([facts.md](facts.md)): read-only for
  projects, storage, image registries and Cloud Run; for Cloud SQL and Cloud
  Scheduler the vendor has no read-only scope, and the one asked can write.
  The full access to the cloud is never asked. The connection has no account
  name: no identity is asked with this access.
- **What could not be read** comes beside what could, never as an empty list:
  what it is and why (`not granted`, `turned off` in that box, `some regions`
  when only the regions named were not read, or one of the common error
  words). A box that fails does not hide the others.
- **Secrets (`gcp`)** are not listed in delivery 1: the vendor only lists
  them with the full access. The names of the secrets a service uses come
  with the service.
- **Scheduled jobs (`gcp`)** carry no labels at the vendor, so they are never
  marked as managed. How the console recognizes the ones it makes is settled
  when it first makes one (delivery 2).
- **Grouping**: a box belongs to the project and environment its labels say;
  the box with project `shared` is the platform. A resource belongs to the
  component its label says, or to the environment as a whole. A managed box
  without those labels is shown as mislabelled; everything without the mark
  is shown apart, as not managed.
- **Costs**: asked for a period, by the time of the usage. A month starts and
  ends when the vendor's own report of costs says it does, in the time zone
  the representative names, so that the screen and that report show the same
  amounts. Each amount comes
  in its own currency, never added to another, as what was charged, the
  credits and the two together. A cost may belong to no box (the vendor does
  not tie everything to one). The answer says up to when the vendor had
  counted; the console states the delay beside every amount.
- **Costs, grouped**: per project and environment, as the boxes are; the
  shared platform apart, never split (decision 48); then the mislabelled
  boxes, the boxes made outside that spent something, and what belongs to no
  box the access sees. The total is the sum of those lines.
- **Costs (`gcp`)**: read from the billing export, if the operator turned it
  on and told the console where it is; otherwise the representative declares
  it cannot read costs. One question is asked per reading, with a ceiling on
  what the vendor may charge for it; nothing is written.

**How AWS would fit.** A box is an account, and the hierarchy is the
organization's units instead of folders: that is why the contract says "where
it sits in the vendor's hierarchy" and not "folder". Labels are tags, with
other limits and characters: the limits live in each representative, and
[naming.md](naming.md) keeps to what both accept. Resources are read region by
region: that is why the answer says which regions were read. Services have
more than one home (containers, functions): each maps to the kind "service"
with its vendor's kind beside it. Costs come from a cost service of its own,
which may charge per call: reading costs stays a declared ability, and its own
cost is shown to the operator before it is turned on.

## DNS family

Representative built first: `cloudflare`.

| Asked | Comes back |
|---|---|
| List the records of a domain | For each: name, type, content, how long it may be cached, and what the console understood it is for |
| Read one record | The same, with every other property |

- **What it is for** is one of: project address, e-mail, domain proof, other.
  The representative gives the type and content; the grouping is done by the
  console, the same for every vendor.
- **Proxy** (on or off) is a declared ability: `cloudflare` has it.
- **Managed** is answered by the representative, because vendors differ in
  where a mark can live. For `cloudflare` on its free plan the only place is
  the comment of the record (100 characters). A record is managed when its
  comment starts with `aleogr-managed`, followed by what the labels would say:

  ```
  aleogr-managed project=loja environment=uat component=api
  ```

  Any other comment, or none, means not managed. The console writes this
  comment only from delivery 2 on; in delivery 1 it only reads it.
- **Access (`cloudflare`)**: a token with "DNS Read" and "Zone Read", and
  nothing that writes, for every domain of the account (chosen by the operator
  on 2 January 2027, so that a launch on a new domain asks for no change of
  the token; only reading justifies it), kept in the secret store, never
  shown. The operator puts it there; the console
  only reads it. This connection has no "connect" or "disconnect": it is
  changed at the store and ended at the vendor. Its status may also be
  "unknown", when the vendor did not answer whether the token still counts.
- **The domain** is told by the vendor, from the identifier in the settings;
  the reading permission is enough for it.
- **How the purpose is understood**, by name, type and content only. E-mail:
  MX records, SPF, DMARC, DKIM and the like. Domain proof: certificate
  challenges, verification texts, and text or alias records whose name starts
  with an underscore. Project address: A, AAAA and CNAME records of the
  domain itself or under it, at any level, unless a part of the name starts
  with an underscore. The console's own addresses have one level
  ([naming.md](naming.md)); a deeper one, made outside it, is an address all
  the same and says so. Anything else is "other". Each record says in one
  sentence why it was understood so.

**How AWS would fit (Route 53).** Listing records fits. A record there has no
comment and no tag of its own: that is why "managed" is an answer of the
representative and not "read the comment". A Route 53 representative would
keep its mark elsewhere (for example a companion text record) and still answer
yes or no. There is no proxy: that is why proxy is a declared ability.

## The writing part

For delivery 2. It adds operations to the three families above and one
family, the door.

### What every write has in common

| Rule | Meaning |
|---|---|
| Only inside a task | A write never happens while a screen is read. It is one step of a task the operator started (roadmap step 2.3), and the task shows it as it happens |
| Said before | Before a task starts, the console shows everything it will create or change, where, and what it costs. Anything with a cost waits for the operator's yes (hard rule) |
| Everything has an owner | Each item belongs to the console itself, to one environment of one project, or to the shared platform. It is created in the owner's place (its box, its repository, its address) and carries the owner's mark from the moment it is born. Nothing is created loose |
| Marked at birth | The mark goes in the same call that creates the item, where the vendor allows; otherwise in the very next step, and the task is not done until the mark is read back |
| Never the unmarked | An operation that changes takes only an item the representative answers "managed" for. On anything else it stops with "made outside" and changes nothing |
| Safe to repeat | Asked twice, a create does not make two. If the item exists and is the console's, the operation goes on from what is there; if it exists and is not, it stops with "made outside" |
| No undoing by itself | A task that fails stops where it is and shows what it made. Running it again continues. Nothing is removed automatically: removals belong to delivery 3 and each asks for confirmation |
| The smallest access | Each operation says which access it needs. The connection is raised to it only when a task needs it (step 2.14), and the Connections screen says which access is held |
| Comes back as it is read | A write answers with the item as the reading part describes it, read again from the vendor, not as it was asked |
| Secrets go one way | A secret value may be written by the console and is never read back, shown or kept in the notebook |

**The mark where there are no labels.** Some items cannot carry labels. There
the mark is the same sentence as on a DNS record, in the item's description:

```
aleogr-managed project=loja environment=uat component=api
```

Two more errors, in common words, besides those of the reading part:

| Error | Meaning |
|---|---|
| Made outside | The item exists and does not carry the mark; nothing was changed |
| Limit reached | The vendor's quota or plan does not allow one more |

The only removals in delivery 2 are taking a guest off a list and what a
change needs to replace (an old version of a secret is disabled, not deleted).

### Repository family, writing

| Asked | Needs | Comes back |
|---|---|---|
| Create a repository | Owner, name, visibility, description, topics, settings; optionally a template | The repository |
| Write files to the main line | Only on a repository with no history yet: the project file and the first files | The point in history written |
| Make a branch | A name; it starts at the newest point of the main line. One already there is left as it is | Nothing |
| Write files to a branch | The files and one sentence; one point of history. A file already there with that content is left out; never forced, so a branch that moved meanwhile refuses | The files written and the newest point |
| Propose a change | A branch, a title and a text | A pull request; the operator merges it, never the console. One already open from that branch is answered as it is |
| Set a variable for the automation (a declared ability) | Name and value | The name |
| Set a secret for the automation (a declared ability) | Name and value; never read back | The name |

The reading part gained what the proposal needs: every file of a branch with
the identifier git has for its content (so a file is compared without being
read), one file at a point of history, and the branches that start with a
prefix. A list the vendor cuts short is said, and nothing is proposed from it.

- **A proposal is three calls** of the contract, each safe to repeat: the
  branch, the files, the pull request. The branch of a proposal of the console
  is `aleogr/automation-<task>`: one per task, so no proposal writes over
  another.
- **Managed** stays "has a project file": a repository is the console's from
  the commit that brings the file.
- **The first files** are the project file and the README, one point of
  history each (the vendor writes to a repository with nothing in it only file
  by file), then the automation and the first files of each component, in one
  point; only files that are not there are written to the main line.
- **After the first files**, every change to the project file or to the
  workflows goes by a pull request (decision 33 keeps versions out of the
  file, so promoting does not need one).
- **Access (`github`)**: a second GitHub App (decision 59), registered by
  the operator with the permissions to write; the first app keeps only
  reading. Its permissions: "Repository creation" to create, "Contents" to
  write, "Workflows" for files under `.github/workflows`, "Pull requests",
  and "Variables" and "Secrets". "Administration" is not asked in delivery 2;
  protecting the main line needs it and waits.
- **Not confirmed**: whether the app reaches a repository it has just created
  when it is not installed on all repositories; the first project created by
  the wizard shows it (step 2.6). When it does not, the task stops after
  creating, says so, and Continue goes on from the repository it made.
- **What the first representative leaves out** (`github`, step 2.6): topics
  (setting them asks for "Administration") and creating in an organization;
  the task says so before it starts and creates nothing.
- **The first files** are written one after the other, the project file
  first: the repository is the console's from its first point of history, and
  a task that stopped between two files goes on from the one that is there.
- **The access raised for a task**: a screen raises it when the task starts
  and the task gives it back at the vendor when it ends or stops; Continue
  raises it again. An access the operator raised by hand on Connections stays
  until the operator lowers it. The browser forgets a given-back access the
  next time it uses it. Google Cloud, where giving back ends the reading too,
  is not given back by a task yet (settled with its first task, step 2.5).

**How AWS would fit (CodeCommit).** Creating a repository, writing files and
proposing a change fit: it has pull requests. It has no templates, no topics
and no settings like these: a representative fills what it has and says what
it left out. Variables and secrets for the automation live in another service
there, which is why they are a declared ability.

### Cloud family, writing

| Asked | Needs | Comes back |
|---|---|---|
| Create the place of a project | The project, and where in the hierarchy its place sits | The place: where the boxes of the environments of that project are created (decision 63) |
| Create a box | Its name, its labels, where it sits in the hierarchy, and who pays | The box, ready to receive the kinds of resource the task will make |
| Create or change a service | Box, name, region, labels, the image and its version, variables, references to secrets, whether it is open or closed, and the private network it plugs into, if any | The service |
| Create or change a job | The same, without address | The job |
| Create or change the schedule of a job | The job, when, the time zone | The scheduled job |
| Let the automation of a project in | The box, the repository by the vendor's own numbers, its main line, the registry and the services of the environment | An account that may only write to that registry and put a version to run in those services, and the trust that lets only that repository act as it. No key exists (decision 64) |
| Put a version to run | A service or job, and the version | The service or job, with the version running |
| Run a job now | The job | The run and its result |
| Create a secret, add a version to it | Box, name, labels; the value | The secret, never the value |
| Create an image registry | Box, name, region, labels | The registry |
| Create a storage bucket | Box, name, region, labels, how long objects are kept | The bucket |
| Let one door into a closed service | The service, and what the door shows to prove itself (who signs it and for whom) | What the door must present to get in |
| Create a private network | Box, name, the regions it serves, and whether it reaches the vendor's managed databases | The network, with one place per region where programs plug in |
| Share a network with a box | The network, and the box whose services and jobs will use it | The box, attached; its services and jobs may plug into the network |
| Create a database instance | Box, name, region, size, labels, and the private network it sits in (no public address) or that it has a public address | The instance; always with its cost approved before |
| Start or stop a database instance | The instance | The instance |
| Create or change the automatic shutdown of a database instance | The instance, when, the time zone | The shutdown |
| Create a database and its user in an instance | Instance, names | The database. The user is the identity the program runs as, with no password (decision 67) |
| Create a spending alert | Box, amount | The alert |

- **The place of a project (`gcp`)** is a folder right under the
  organization, named after the project. The vendor keeps neither labels nor
  a description on a folder ([facts.md](facts.md)): it is recognized by its
  name, by where it sits and by the labelled boxes inside it. A folder of
  that name holding a box the console did not make for that project was made
  outside, and stops the task. Creating a folder needs a role the owner of
  the organization does not have by default: as for sharing a network, the
  operator gives it by hand, once, and a task that needs it says so before
  it creates anything. In AWS the place is an organizational unit.
- **A service runs as an identity of its own (`gcp`)**, named after the
  service and created with it, which may do nothing until a part of the
  environment gives it something (a secret, the database). The vendor's
  default identity, shared by every service of a box, is never used. The
  identity carries the mark in its description.
- **A placeholder first (`gcp`)**: a service is created running the vendor's
  own sample image, closed, until the project publishes its first version
  (decision 64). A service that is already there is left running what it
  runs: putting a version to run is another call.
- **A static site** (decision 57) is asked as a static site. `gcp` has no free
  place of its own for one, so its representative makes a small service that
  only hands out the files, and answers "service" with the vendor's kind
  beside it; the console knows it is a site from the project file.
- **A job is made and not started.** It runs when its schedule or someone
  asks, is tried once, and a failure is said, not hidden by another try. It
  holds the vendor's sample until the project publishes its first version;
  publishing changes the version and starts nothing.
- **Closed is the default.** A service is born closed and is opened only when
  the project file says the component or the environment is open.
- **Never kept awake.** A service is created with no instance kept running
  while idle ([facts.md](facts.md)): that is what keeps a sleeping
  environment free.
- **Letting one door in (`gcp`)**: a workload identity pool with one provider
  that trusts the door's tokens, and a service account that can only call that
  service (decision 56). These three carry no labels: the pool and the account
  carry the mark in their description.
- **Letting the automation in (`gcp`)**: a workload identity pool with one
  provider that trusts the tokens of the repository's vendor, under a
  condition on the numbers of the repository and of its owner and on the main
  line; and a service account with one role on each thing it is for (the
  registry, each service, the identity each service runs as), never on the
  box. A trust found with another condition stops the task: the console does
  not change who is let in. Pool and account carry the mark in their
  description.
- **Scheduled jobs (`gcp`)** carry no labels either: the mark goes in the
  description. This settles what the reading part left open.
- **The schedule of a job** is made when the environment is initialized,
  from the time the project file tells, read in UTC. For `gcp` it is one
  scheduled call to the vendor's own "run" of that job, made in the name of
  a service account of the environment's box that may only start the jobs
  of that environment; no program of ours sits in between. A schedule found
  with another time is changed to the one of the file; one without the mark
  stops the task.
- **A schedule may be charged** past the free ones the vendor gives a
  billing account, running or not ([facts.md](facts.md)). Before the plan
  is shown the console counts the schedules in every box it reads and says,
  for each new one, whether it is free or what it costs a month; when it
  cannot count, it says "up to". It counts again before making one, and
  stops when there are more than were shown and a schedule would be charged
  that the plan said was free.
- **A private network (decision 62)** belongs to the shared platform and
  exists so that the shared database instance has no public address. A
  service or job plugs into it only when its environment uses that instance.
  Sharing is asked once per box, when the environment is initialized, and is
  safe to repeat.
- **The database of an environment in the shared instance** is made when
  the environment is initialized, only while the instance is on: a task
  that finds it stopped stops and says so, and is continued after the
  operator turns it on. The vendor keeps no labels on a database: it is
  known by its name ([naming.md](naming.md)).
- **Who uses the database enters as itself (decision 67).** Each service
  or job whose component uses the database is a user of the instance under
  the identity it runs as, with no password; it is plugged into the private
  network and told, by three variables that are no secret, where the
  database is, its name and its user. Its version and everything else stay
  as they are. A program that does not use the database is neither a user
  nor plugged in.
- **One region for now.** The network of the shared platform has a place in
  the region of the instance only, and a program plugs in from the same
  region: an environment in another region that chooses the shared instance
  is refused before anything is made, until the platform gains a place per
  region (reserved with decision 26).
- **Sharing a network (`gcp`)** needs a role that the owner of the
  organization does not have by default ([facts.md](facts.md)). The console
  never changes who may do what in the organization: the operator gives the
  role by hand, once, with guidance, and a task that needs it says so before
  it starts.
- **Networks (`gcp`)** carry no labels: the mark goes in the description, as
  for scheduled jobs. Stated from memory; checked at the first creation.
- **The automatic shutdown** is a resource of the shared platform's box, with
  the mark, and shows on the Shared platform screen (decisions 26 and 27).
  For `gcp` it is one scheduled call, every night, to the vendor's own
  "stop", made in the name of a service account of that box that can do
  nothing else; no program of ours sits in between ([facts.md](facts.md)).
  One call a night also keeps the weekend, because nothing turns the
  instance on by itself.
- **Copies of the databases.** The instance keeps its own daily backups. The
  backup bucket of decision 26 is created with the platform, with the rule
  that erases after 30 days. A copy of each database is sent to it every
  night, shortly before the automatic shutdown, by a small piece of the
  platform, because the vendor has no schedule for it (decision 66): a
  workflow of the vendor, started by a schedule, in the name of a service
  account that may only read the instance, list its databases and ask for
  a copy of each ([facts.md](facts.md)). The operator creates it on the
  Shared platform screen, with the plan shown first.
- **Names taken for 30 days (`gcp`)**: a removed box, pool or provider keeps
  its name for 30 days. Boxes already carry a random suffix (decision 21);
  pools and providers are named after the box, so they inherit it.
- **Access (`gcp`)**: borrowed for the task, by the narrowest scope each call
  accepts: `cloudplatformprojects` for a box, `cloud-billing` to tie it to who
  pays, `service.management` to switch a service on, `iam` for the pool, the
  provider and the service account, `sqlservice.admin` for the database,
  `cloud-scheduler` for schedules. Services, jobs, secrets, registries and who
  may call a service accept only `cloud-platform`, the full access: it is
  asked when a task needs it and given back when the task ends, by ending the
  connection and connecting again with the reading scopes.

**How AWS would fit.** Creating an account inside the organization is the
create-a-box; it is slower and closing one takes 90 days, so the suffix and
"safe to repeat" matter even more. Services and jobs map to more than one
product; the representative picks and says which. "Let one door in" fits as a
role the door assumes with its signed token, the same shape as here. A
database instance, a bucket, a secret and a spending alert all exist under
other names. A private network shared with other boxes fits: the account that
owns it shares its subnets with accounts of the same organization, and a
database there has a private address by default ([facts.md](facts.md)). The
automatic shutdown fits as a schedule that calls the vendor's own "stop". Tags can be given at creation for most kinds, not all: that is
why "marked at birth" allows the next step.

### DNS family, writing

| Asked | Needs | Comes back |
|---|---|---|
| Create a record | Name, type, content, how long it may be cached, proxy where there is one, and the owner | The record, with the mark |
| Change a record | A managed record and the new content | The record |

- The mark is written with the record (for `cloudflare`, its comment).
- The record of an address that has a door is made by the door, not here; the
  DNS family writes the records that have none, such as a proof of domain.
- **Access (`cloudflare`)**: a second token, "DNS Write" for the one domain,
  made by the operator and kept in the secret store like the first.

**How AWS would fit (Route 53).** Creating and changing records fit; there
they are one operation that says "make it so". The mark lives elsewhere, as
said in the reading part.

### Door family

New in delivery 2. The door is what stands in front of an address: it sends
each visit to the right service and, when the address is closed, lets only
the guests through (decisions 55 and 56).

Representative built first: `cloudflare`.

| Asked | Needs | Comes back |
|---|---|---|
| List the doors | — | For each: its addresses, where each one leads, open or closed, how many guests, managed or not |
| Read one door | The door | The same, with every other property |
| Open a door for an address | The address, the service it leads to, the paths that lead to other services, open or closed, the owner | The door, and what it shows to prove itself to a closed service |
| Change where a door leads | A managed door and the new destinations | The door |
| Read a guest list | The address | The guests, and the last sign-in of each; never, when they did not come in yet |
| Put a guest on a list | The address, the guest's e-mail | The list |
| Take a guest off a list | The address, the guest's e-mail | The list; the guest is signed out, and their seat is freed when no other list has them |
| Read the seats | — | How many are used and how many the plan has |

- **A guest list** belongs to an address: the list of an environment covers
  every address of it, and each tenant address has its own beside it
  (decision 47). Lists live at the door's vendor, never in a file.
- **A guest's e-mail** is personal data of someone else: it is shown only on
  the list's own screen, never in a log or a repository, and never in the
  notebook, save sealed, like an access, while the task that puts it on the
  list is running; it is forgotten when that task ends or stops (agreed
  with the operator on 19 December 2026). A stopped task asks for it again
  before "Continue" (step 2.17).
- **Components by path** (decision 28) are destinations of the same door.
  The door takes the path of the component off before it hands the visit
  on: a visit to `/api/orders` reaches the component as `/orders`, so a
  component answers the same at the main address, at a path or at a
  hostname of its own, and does not have to know where it stands. The path
  taken off goes in the header `X-Forwarded-Prefix`. A component at a path
  is a folder of the address: the bare path (`/help`) is sent to the one
  with the slash (`/help/`), and the links inside its pages are written
  without a leading slash, so they stay under its path. A redirect the
  component itself answers goes on as it came (agreed with the operator on
  19 December 2026, after the first static site at a path answered "not
  found").
- **Door (`cloudflare`)**: a Worker with the address as its custom domain,
  which also makes the DNS record and the certificate; an Access application
  for the address and a policy with the guests' e-mails. A Worker may have
  many addresses and an application up to 50, so one door serves a whole
  environment (decision 65).
- **Managed (`cloudflare`)**: the Worker and the application each carry the
  tag `aleogrmanaged` (tags of an application take only letters and digits,
  up to 35), and both are named after the environment, `aleogr-<environment>-<project>`:
  the name says the owner. One of that name without the tag was made outside
  and is never touched. The DNS record of the address is made by the vendor
  and carries no mark of its own: the console shows it as managed when it is
  the address of a Worker with the name and the tag, and takes the project
  and the environment from that name. The list of Workers returns their tags
  (the vendor's API reference, read on 19 December 2026).
- **Tenants (`cloudflare`)**: each tenant address is one more address of the
  door of its environment, with an application of its own, named
  `aleogr-<environment>-<project>-<tenant>` and with the same tag. Two
  policies stand at it: the one of the environment, the same one that stands
  at the environment's address, and the one of the tenant, named as its
  application. Whoever is on either gets in; a guest of the tenant is on no
  other application. So the environment's policy stands at every address of
  the environment or at none: made with the first guest, it goes to all;
  erased with the last one, it leaves all first.
- **What the closed services trust**: the signature of each list, by name.
  With a tenant, the console adds the list of the tenant to the trust of the
  environment, and only a list it made for that environment. It is the one
  case in which it changes who a trust lets in; anything else it finds there
  is left alone, and said. At most 10 lists (decision 69).
- **What stands stays**: the program of a door is sent whole each time, and
  the address of a tenant already at the door goes on answering, whoever
  asked for the change. Taking one off comes with the removals (phase 3).
- **A tenant leads where its environment leads**: the door keeps the places
  once, for the environment, and each tenant address only points to it. The
  setting where a door keeps them holds 5 KB. The program reads which address
  was visited in `X-Forwarded-Host`, which the door always writes itself.
- **Limits (`cloudflare`, free plans)**: 50 guests in all, 100 Workers, 100
  custom domains per domain, 500 applications and 500 policies.
- **Access (`cloudflare`)**: a token made by the operator, kept in the secret
  store: "Workers Scripts Write", "Access: Apps and Policies Write" and the
  reading of the Zero Trust organization (where the guests sign in, which
  the closed services are told to trust). Taking a guest
  off a list asks for two more (step 2.9): "Access: Users Write", for the
  last sign-in and the seats, and "Access: Organizations, Identity
  Providers, and Groups Revoke", to sign one guest out. Without them the
  list is still read and changed, and the console says what it could not do.
- **Taking a guest off (`cloudflare`)**: off the list first, then signed out,
  then the seat, so that a stop in the middle never leaves the door open.
  Only that guest is signed out, everywhere: one who is on another list
  signs in again there. When the last guest leaves, the policy is taken off
  the application and erased, which is how a list is born: nobody enters.
- **Born closed**: "Initialize" makes the guest list with nobody on it, so
  nobody enters until a guest is added. The Worker's own address at the
  vendor is switched off: it would go around the list.

**How AWS would fit.** A distribution in front of the service with a function
at the edge is the door; the guest list would live in a user directory of its
own, which has a free amount and then a price per guest: the seats and their
cost stay something the representative declares. A load balancer that signs
visitors in exists too, with a fixed monthly cost, which is why the contract
asks for a door and not for a kind of product.

## The part that removes, changes and opens

For delivery 3 (roadmap step 3.8). It adds operations to the families above;
no family is new. The rules of the writing part hold here too.

### What every removal has in common

| Rule | Meaning |
|---|---|
| The file first | What is removed leaves the project file by a pull request, and only then the cloud (decision 73). A removal in the cloud takes only what the file no longer names |
| Said before | What goes, what stays, what is lost for good and until when each thing can be brought back. The name is typed to confirm (decision 75) |
| Refused when something depends on it | An environment another one takes its versions from is not removed (decision 70). The console looks at the file and at what runs |
| Read again right before | The cloud is read again as the task starts; anything different from what was shown stops it before the first removal (decision 75) |
| Never the unmarked | A representative removes only what it answers "managed" for, and of that owner. A box holding anything else is refused as a whole (decision 72) |
| Safe to repeat | Removing what is already gone is done, not an error: that is what lets "Continue" go on |
| Gone means read as gone | A step ends when the vendor no longer lists the item, or says it is marked for removal, not when it accepts the call |
| One task at a time | A task holds its environment, or the project or the shared platform when it touches them, until it ends. A stopped task goes on holding it, until it is continued or the operator gives it up |

One more error, in common words:

| Error | Meaning |
|---|---|
| In use | The vendor refuses because something still depends on the item; nothing was removed, and the answer names what, when the vendor says it |

### Repository family, removing and changing

| Asked | Needs | Comes back |
|---|---|---|
| Take files out of a branch | The files and one sentence; in the same point of history as the files that change | The files taken out and the newest point |

- **A change is a proposal** like the ones of delivery 2: a branch, the
  files, the pull request. The operator merges it.
- **What leaves the file leaves the workflows** in the same pull request, so
  that nothing is published to what is being removed (decision 73).
- **The repository is kept** (decision 76): the last pull request of a
  project takes out the project file and the console's workflows. Archiving
  and removing are not asked of this family.
- **Access**: the same as to write.

**How AWS would fit (CodeCommit).** Files can be taken out in the same call
that writes others. Nothing else is asked.

### Cloud family, removing and changing

| Asked | Needs | Comes back |
|---|---|---|
| What stands in the way of removing a box | The box and its owner | Everything in it that is not of that owner, each with its link; and the kinds the representative cannot see |
| Remove a box | A managed box, with nothing in the way | Marked for removal, and until when it can be brought back |
| Remove the place of a project | A managed place with no box left in it | Nothing |
| Remove a service, a job, the schedule of a job | The item | Nothing |
| Take back what a program was given | The program, and what it was given: the database, the network, the automation, the door's way in | Nothing |
| Take a box off the shared network | The box | Nothing |
| Copy a database now | The database, the bucket | The copy: where it is, its size, and until when it is kept |
| Bring a copy back | The copy, and an empty database to receive it | The database |
| Remove a database and its users | The database, and a copy of it made by this same task (decision 74) | Nothing |
| Remove a database instance | An instance of one environment, never the shared one | Nothing |
| Change a service or a job | What changes; a variable or a reference taken off is named | The service or job, in the version it was in |
| Open or close a service | The service | The service, open or closed |
| Put a ceiling on a service | The service, and how many instances at most | The service |
| Create, change or remove the automatic start of a database instance | The instance, when, the time zone | The start |

- **An environment leaves in the order of decision 75**: the copy, the
  address and the guest list, the database and then its users, the network,
  and the box, which takes the rest with it. The place of the project goes
  when its last box is gone.
- **What stands in the way (`gcp`)**: every resource the representative reads
  in the box without the marks of that environment. The network named
  `default` is listed and does not count (decision 72). The kinds not read
  (virtual machines, for one) are said on the screen.
- **The place of a project (`gcp`)** has no mark, because the vendor gives none
  to a folder: it goes only when it held the box just removed, carries the
  name of the project, sits right under the organization, and nothing active
  is left in it. Otherwise it stays, and that is not an error.
- **A removed box (`gcp`)** can be brought back for 30 days, at the vendor,
  by the operator; it does not come back with its database, its address or
  its guests. The console does not offer to bring it back.
- **The network (`gcp`)**: the console detaches the box, and then takes off
  the permission it gave on the part of the network; the vendor warns that
  taking the permission first delays the release of the addresses
  ([facts.md](facts.md)). It asks for the detaching before a box is removed;
  the role is the one that shares it. Programs still plugged in hold both the
  network and the database, so in an environment that uses them the programs
  go right before the database, which the removal of the box would do anyway.
  While the vendor says that something is still in use, the task asks again.
- **The database** needs the instance on: a task that finds it stopped says
  what turning it on costs and asks, before anything is removed, and stops it
  again once the database and its users are gone. A copy more than a day old
  does not serve for erasing: the task stops and asks for a new removal.
- **A component that leaves** takes its service or job, its schedule, its
  path or hostname at the door and what it was given. Its images stay in the
  registry of the environment, and its data stays in the database, which
  belongs to the environment. Its user of the database is removed when it owns
  nothing there; when it does, or when the shared instance is stopped (it is
  not turned on for this), it stays, and the screen says so: it belonged to an
  identity that no longer exists, and nobody enters with it. The address is
  not left leading nowhere: the only component that answers there is refused.
- **A tenant that leaves** (shared model, decision 45) is an address, a guest
  list and that list's place in what the closed services trust. Its data is
  the program's, in the database of the environment: the console neither sees
  nor erases it, and the screen says so.
- **What cannot change** is removed and made again: the kind of a component,
  the region of an environment, the vendor. The screen offers no change that
  is one of these. A name does not change (decision 19).
- **Open** is only for a launched environment (decision 77), with a ceiling
  always given together: a service is never open without one. `gcp` turns off
  the check of who calls. Its own address at the vendor then answers too.
- **The automatic start (`gcp`)** is one scheduled call, as the shutdown is.
  It is created when switched on and removed when switched off, because a
  paused schedule is charged the same ([facts.md](facts.md)). It acts as the
  account of the shutdown, which may already change whether the instance is
  on, and does nothing else: switching it on gives no permission to anyone.
- **Access (`gcp`)**: `cloud-platform`, borrowed for the task and given back
  at its end.

**How AWS would fit.** Closing an account is "remove a box": it stays 90 days
as suspended, and there is a limit of how many are closed in a month, which is
"limit reached". Detaching from the network turns around: the owner stops
sharing after what plugs into it is gone, so the order inside a representative
is its own. A database inside an instance is not an item of the vendor's
interface there: a representative makes, copies and removes it by a small
program next to it, which is why the contract asks for "a copy that can be
brought back" and not for a kind of file. A bucket has to be emptied before
it is removed. Opening a service, a ceiling and a schedule that starts an
instance all exist.

### DNS family, removing

| Asked | Needs | Comes back |
|---|---|---|
| Remove a record | A managed record | Nothing |
| Which domains the access reaches | — | Each domain, and whether it can be written |

- **Which domains the access reaches** is asked of the vendor with the
  reading token, and is what a launch offers; one the vendor does not answer
  for yet is shown and cannot be chosen. It asks for one permission more, to
  read the list of domains ([facts.md](facts.md)).
- **A project's own domain** is one more domain of the same vendor's account.
  The operator adds it to the token, by hand, once. Records made outside the
  console on it, e-mail above all, are never touched: they are read before and
  after a launch, and both readings have to be the same.
- The record of an address with a door leaves with the door's address.
- **Something already at the domain**: while a record answers at the domain
  itself and the console did not make it, the address of a launch is refused
  before anything is made. How many the other records are and a mark of them
  are kept for the second reading, never what they say.
- **Access (`cloudflare`)**: "DNS Write", for each domain by name.

**How AWS would fit (Route 53).** Removing a record asks for its exact
content, which the representative reads first. Each domain is a zone of its
own with a small price a month, declared before.

### Door family, removing and opening

| Asked | Needs | Comes back |
|---|---|---|
| Take an address off a door | A managed door and the address | The door |
| Remove a door | A managed door with no address left | Nothing |
| Remove a guest list | A managed list | Nothing; the seats that no other list uses are freed |
| Open an address with no guest list | The address, an open service to lead to, the owner | The door |
| Lead an address to another | The address, and where it sends the visitor | The door |

- **The order when closing**: the address stops answering first, then its
  guest list goes. The other way round there would be a moment with an address
  and no list.
- **An open address** is asked in words of its own and never comes from a list
  that is missing: a closed address whose list is not found is refused.
- **Open and close (`cloudflare`)**: the guest list stays, with who is on it,
  and a policy of its own lets everyone by; closing takes that policy off, so
  the same guests are asked again and what the services trust does not change.
  The door is told which addresses are open, and hands a visit there on with
  no pass: one alone, the list or the door, opens nothing. Opening tells the
  door first and the list last; closing, the list first.
- **Open and close (`gcp`)**: only the services the address leads to answer
  anyone, and only with the ceiling whose cost was shown; the others go on
  refusing. Closing makes every service of the environment check again. When
  the project file changes where an open address leads, "Apply the change"
  opens and closes the services with it.
- **Always `https`**: the door sends a visit without it to the same place with
  it, and hands nothing of it on. A door that stands takes what changed in the
  console the next time a task writes it.
- **Never open under the console's domain**: an open address sits on the
  project's own domain ([naming.md](naming.md)).
- **The clean alias** (decision 23) is one more address of the door of the
  environment it points to, behind the same guest list. When that environment
  is on its own domain, it sends the visitor there. Moving it takes it off one
  door and puts it on the other; meanwhile it does not answer. It leaves with
  its environment. The guest list closes it before the door answers at it, and
  writing the door again, for a tenant or a path, keeps it. Where it only
  sends the visitor to the project's domain it has no guest list, and no
  service is woken by it; it stops answering when the address closes, and
  "Apply the change" gives it back to the environment the file marks.
- **The domain itself (`cloudflare`)**, with nothing in front of it, may be an
  address of a Worker, beside the e-mail records of that name.
- **Access (`cloudflare`)**: the same token as to write. Nothing is added to it
  for a project's domain: giving a Worker an address asks for no permission of
  the domain ([facts.md](facts.md)). Which domain it is, and its records, are
  read with the reading token.

**How AWS would fit.** A distribution is switched off and waited for before
it is removed, some minutes: "gone means read as gone" already covers it. An
open address is the plain case there. The domain itself, with nothing in
front, asks for the DNS of the same vendor.

### Seen only at the first time

What the vendors do not say and the first removal or launch shows is listed in
[facts.md](facts.md): the record of an address taken off a door, detaching a
box whose services reached the network directly, a database removed with open
connections, and a door at the root of a domain made outside the console.

## Stated from memory about AWS

The AWS side of these checks was done from memory, which is enough to shape
the contracts and not enough to build on. Each is checked against the vendor's
documentation when an AWS representative is built:

1. CodeCommit has no releases, and whether it still accepts new customers.
2. Tags on AWS: their limits and allowed characters.
3. A Route 53 record has no comment or tag of its own.
4. Reading costs on AWS is charged per call.
5. Access on AWS is given by assuming a role, with no consent screen.
6. CodeCommit has pull requests and has no templates or topics.
7. Closing an AWS account takes 90 days; not every kind of resource accepts
   tags in the call that creates it.
8. A role can be assumed with a token signed by an outside issuer.
9. A user directory for guests has a free amount and then a price per guest;
   a load balancer that signs visitors in has a fixed monthly cost.
10. How many accounts may be closed in a month, and that a closed one stays
    suspended for 90 days.
11. A database inside an instance is made and removed by a program that signs
    in to it, not by the vendor's interface.
12. A distribution has to be switched off before it is removed; a bucket has
    to be empty.
13. A DNS zone has a price a month, and removing a record asks for its exact
    content.

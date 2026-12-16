# Family contracts

What the console asks of each family, whatever the vendor (decision 10). This
is the **reading part**, enough for delivery 1. The writing part is added in
delivery 2 (roadmap step 2.4).

A contract is on paper here: what is asked and what comes back, in plain
words. The code follows it. Before each contract was closed, it was checked
against how AWS would fit, so that it is not born shaped like the first vendor.

Status: approved by the operator.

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

In delivery 1 no contract has an operation that creates, changes or removes.
Where the vendor cannot limit the access to reading (see
[facts.md](facts.md)), reading only is guaranteed by the representative having
no such operation and by tests.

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
- **Costs**: asked for a period, by the time of the usage. Each amount comes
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
- **Access (`cloudflare`)**: a token with "DNS Read" for the one domain, kept
  in the secret store, never shown. The operator puts it there; the console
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

## Stated from memory about AWS

The AWS side of these checks was done from memory, which is enough to shape
the contracts and not enough to build on. Each is checked against the vendor's
documentation when an AWS representative is built:

1. CodeCommit has no releases, and whether it still accepts new customers.
2. Tags on AWS: their limits and allowed characters.
3. A Route 53 record has no comment or tag of its own.
4. Reading costs on AWS is charged per call.
5. Access on AWS is given by assuming a role, with no consent screen.

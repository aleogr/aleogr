# web

The screen (TypeScript, React): the public presentation and the console.

```
npm install
npm test
npm run build
```

`npm run build` writes `dist/`, which the service in `api/` serves.
`npm run dev` runs the screen on its own port and sends `/api` to the service
on port `8080`.

## Screens

| Path | Screen |
|---|---|
| `/` | The public presentation, with the sign-in |
| `/console` and the places of the navigation | Inside the frame (layout, "The frame"): side navigation, top bar with the path, the reading time, read again and Preferences, and the warning of a connection that is down. Shared platform opens and says it arrives with the next step |
| `/console` | Overview (layout, screen 3): the summary line (connections, shared platform, not managed, cost of the month), what needs attention, one block per project with one row per environment, and the test projects apart and below |
| `/console/projects/{project}` | Project (layout, screen 4): the names, the phase, the repository and whether the file is valid; what needs attention in it; one table with a column for each environment, in the order versions travel, a row for each property and, below a band, a row for each component with its status and version in each environment; then the rest of the project file as name and value pairs and the whole file as it was read |
| `/console/projects/{project}/{environment}` | Environment (layout, screen 5): what the project file says, what needs attention, the status of the system as a count, then each resource with its own status and the vendor's word: the ones of the whole environment, the ones of each component, the tenants apart, and what was made outside in the same box |
| `/console/costs` | Costs (layout, screen 11): a month and the month before it, side by side. A summary (usage, credits, to pay), the shared platform, each project with its environments, and what is not managed, each with a total row. `?month=2026-10` chooses the month; links lead to the earlier and the later one |
| `/console/projects/{project}/{environment}/resource?box=…&id=…` and `/console/not-managed/resource?box=…&id=…` | Resource (layout, screen 7): the name, kind, status, whom it serves and the mark of the console; the fields the console explains, each in one sentence; the variables and secrets by name; every label with its meaning; and every other property the vendor returned, folded, with a filter, also as the vendor returned it. The path says where the resource sits; the box and the vendor's own name say which it is |
| `/console/not-managed` | Not managed (layout, screen 10): how many boxes, resources, repositories and DNS records the console does not manage; each box without the labels as a folded block with its resources; the resources without the labels inside boxes of the console, with where they are; the repositories without a project file, with visibility and last change; and the count of DNS records, with the way to Domain. A resource leads to its screen; a box and a repository lead to the vendor. A part with nothing is absent |
| `/console/domain` | Domain (layout, screen 9): the domain, the DNS provider and how many records are and are not managed; what needs attention; then the records grouped by what they do: domain proofs, e-mail, project addresses (with a filter by project) and, last, what the console could not classify. Each record leads to its screen |
| `/console/domain/record?id=…&name=…` | The Resource screen of a DNS record (layout, screen 7), under Domain: what it is for, whom it serves, the mark of the console, the explained fields (type, content, proxy, cache time), the labels read from its mark, and everything the provider returned |
| `/console/connections` | Connections (layout, screen 12): each vendor's state, access and last error; connect and disconnect for the borrowed ones |
| `/console/preferences` | Preferences: theme, language, sign out |

On the Overview, some things wait for their steps, and the screen says only
what it knows:

- "Version" is the version when every program of the system runs the same
  one; otherwise "Mixed" and how many. What is dedicated to a tenant does
  not count.
- "Tenants" is how many the project file lists and, apart, the status of
  what is dedicated to them. In the shared model nothing is: a tenant is one
  more address for the same services, and addresses are records on the
  Domain screen.
- "Shared platform" says created or not; on or stopped arrives with step 1.22.
- "Not managed" counts boxes and resources in the cloud, as the layout asks;
  repositories without a project file and DNS records are counted on the Not
  managed screen.
- The block of a project folds and opens; folded, it shows how many
  environments it has and how many are in the cloud.

On Environment, some things wait for their steps too:

- The names of tenants are not links on the Project screen either.

How a version is written: it is the tag of the image the program runs, as the
cloud tells it. A tag that is a whole commit is cut to its first seven
characters; an image named by its content shows the first twelve of that
name. The whole name of the image is on the Environment screen, beside the
resource. A resource that runs no program (a database, a schedule) tells no
version. On the Project screen the whole file is shown as the service read
it, indented again: comments and spacing of the original are at the link.
- A resource leads to its own screen, which has the link to its page at the
  vendor. Each component lists its variables and secrets by name.
- The value of a variable is not shown: the cloud family gives names only
  (docs/families.md). The layout says a variable shows its value; this
  difference waits for the operator.
- On Domain, "Needs attention" compares the records with the projects and
  the cloud: an environment that is in the cloud whose address under this
  domain has no record, and a record of the console for an environment that
  is not in the cloud. When the projects or the cloud were not read, the
  screen says the comparison was not made. The sentence of "What it is for"
  comes from the service, in English, and is not in the translation file
  yet. A record that is not managed shows no project and no environment,
  even when its name looks like the address of one.
- On Not managed, a source that was not read says so and never counts as
  nothing: "Everything is managed" shows only when the cloud, the repositories
  and the DNS were all read. The DNS records lead to Domain. A box whose labels contradict themselves is not listed
  here: it is on no screen yet.
- The main address with its certificate and the clean alias are DNS: the
  Domain screen lists their records, and the Environment screen does not
  show them yet. The notice of the shared instance stopped arrives
  with step 1.22.
- The names of tenants are not links: the Tenant screen does not exist yet.

How statuses are counted: one resource that needs attention is enough for
the summary to ask for attention; otherwise the summary says how many run,
and a stopped resource beside running ones is a normal state; a status the
vendor did not tell is counted apart as not known, with no sign.

On Costs, three things differ from the layout, each for a reason:

- The summary has no "how much of the spending alert is used": nothing reads
  the alert yet.
- The shared platform has one row per box, not per part (instance, backup
  bucket): the vendor's export is read per box.
- "Not managed" also holds the costs of boxes the account does not see any
  more and the costs tied to no box, and boxes with the console's mark but
  without project or environment get a part of their own; otherwise the
  parts would not add up to the total.

The amount of a line is what is paid; when credits took from it, the usage
before credits shows under it. Amounts are rounded to cents on screen and
added before rounding.

On Connections, the sentences that say what an access sees, the names of its
permissions and the words of a last error come from the service as they are,
in English; every other text comes from the translation file.

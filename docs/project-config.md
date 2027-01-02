# The project file

Each project keeps its configuration in its own repository, at
`.aleogr/project.json`. The wizard writes it; changes go through pull requests.

- Schema: [project.schema.json](project.schema.json)
- Complete fictitious example: [project.example.json](project.example.json)

## What goes in and what stays out

| In the file | Out of the file | Where the rest lives |
|---|---|---|
| Everything the operator chose, including accepted defaults and every "no" | Anything calculated: resource names, addresses under `aleogr.dev` | Calculated from the rules in [naming.md](naming.md) |
| | Anything born in the cloud: the suffix, running or stopped | In the cloud (labels and services) |
| | The version running in each environment | Read live from the cloud |
| | The guest list | In the cloud, never in a repository |
| | The phase (Incubation or Launched) | Told by having an open environment on its own domain or not, as its door stands: until anyone opens it, the project is in Incubation |
| | The DNS of `aleogr.dev` | Belongs to the console |
| | Free-text notes | Nowhere |

## Fields

### Top level

| Key | Type | Meaning |
|---|---|---|
| `version` | `1` | Version of the file format |
| `name` | short name | Project name used in resources. Never changes |
| `displayName` | text | Name shown on screens |
| `test` | boolean | `true` for a test project; shown apart on the screens |
| `repo` | object | The repository family |
| `cloud` | object | The cloud family: `provider`. One cloud for all environments; the region is per environment |
| `database` | object or `null` | The database family: `provider`. `null` when the project has no database |
| `registry` | object | The image registry family: `provider` |
| `components` | list | The programs and sites of the project, at least one |
| `environments` | list | The environments of the project, each with a free name and its own properties |

### `repo`

| Key | Values | Default | Meaning |
|---|---|---|---|
| `provider` | `github` | | Repository vendor |
| `owner` | text | | Account or organization that owns the repository |
| `name` | text | | Repository name |
| `visibility` | `private`, `public` | `private` | `public` asks for its own confirmation |
| `description` | text | | Repository description |
| `topics` | list of text | `[]` | Extra topics |
| `settings.merge` | `squash`, `mergeCommit`, `rebase` | `squash` | The single merge method allowed |
| `settings.deleteBranchOnMerge` | boolean | | Delete the branch after merging |
| `settings.issues` | boolean | | Issues enabled |
| `settings.wiki` | boolean | | Wiki enabled |
| `settings.projects` | boolean | | Projects enabled |

### `components[]`

Every component has `name`, `kind` and `path`. The other keys depend on the
kind. A fourth kind, `app` (a native application or firmware, built and
delivered instead of hosted), is reserved and not accepted yet; see decision 54.

| Key | Kinds | Values | Meaning |
|---|---|---|---|
| `name` | all | short name | Component name; unique in the project |
| `kind` | all | `service`, `job`, `static` | Service: waits for requests or for work. Job: runs, finishes and stops. Static: a site made only of files |
| `path` | all | folder | The component's folder in the repository, relative to the root, such as `api` or `services/api`; `.` is the root. The default is the component's name |
| `stack` | service, job | `go` | Language |
| `version` | service, job | text | Language version, for example `1.27` |
| `address` | service, static | `main`, `path`, `host`, `none` | How it is reached; see [naming.md](naming.md). A static site cannot be `none` |
| `public` | service, static | boolean | `true` opens it to anyone in every environment |
| `database` | service, job | `project`, `none` | `project`: uses the project's database. `none`: uses no database. A database of its own for one component is reserved |
| `schedule` | job | cron expression or `null` | When it starts by itself, in UTC; `null` when it only runs on demand |

### `environments[]`

`dev` and `prd` are ready-made templates (decision 71); the file
always writes every property.

| Key | Values | Meaning |
|---|---|---|
| `name` | short name | Environment name; unique in the project |
| `region` | text | The region of the project's cloud where this environment runs |
| `versions.source` | `latest`, `promoted` | `latest`: always runs the newest version. `promoted`: receives a version when the operator promotes it |
| `versions.from` | environment name | Only with `promoted`: the environment the version comes from |
| `versions.confirm` | boolean | Only with `promoted`: `true` asks for its own confirmation |
| `database` | object or `null` | `null` when the project has no database |
| `database.instance` | `shared`, `own` | `shared`: in the shared instance, which stops at night and on weekends. `own`: its own instance, always on |
| `access` | `closed`, `open` | `closed`: only guests. `open`: anyone |
| `instances` | `1`, `2`, `3` | Only with `open`, and then always: how many instances each service may have at most (decision 77); put on each service when it is made |
| `address.kind` | `aleogr`, `own` | Under `aleogr.dev`, or on the project's own domain |
| `address.domain` | hostname | Only with `own`: the domain |
| `address.dns.provider` | `cloudflare` | Only with `own`: who hosts the DNS of that domain |
| `alias` | boolean | `true`: the clean alias (`<project>.aleogr.dev`) points to this environment |
| `tenants` | list | The tenants of this environment |
| `tenants[].name` | short name | Tenant name |
| `tenants[].services` | `shared` | One more address for the project's services. A dedicated mode is reserved |
| `tenants[].database` | `shared`, `none` | `shared`: data in the environment's database. `none`: the project has no database. A dedicated mode is reserved |
| `tenants[].versions` | `system` | Runs the version of the environment. A mode with its own version is reserved; it will require dedicated services and a dedicated database |

## Rules the schema enforces

- Short names: 3 to 14 characters, lowercase letters and digits, starting
  with a letter. Project, component and tenant are never `dev` or
  `prd`. Project and environment are never `shared` or `aleogr`, and an
  environment is never `remove`.
- Every key is required: the file writes every choice. Only `instances`
  depends on another: an open environment has it, a closed one does not.
- No unknown keys.
- `path`: a relative folder, with no `..`, no hidden folder, and no slash at
  the start or the end; or `.` alone.
- At least one environment when the project is made. The list may become empty
  only while the project is being removed: its last environment leaves the file
  before the file leaves the repository.
- `versions`: `latest` alone, or `promoted` with `from` and `confirm`.
- `address`: `aleogr` alone, or `own` with `domain` and `dns`.
- Open access only with an address of kind `own`.
- Without a database (`database: null`): every component has `database: "none"`,
  every environment has `database: null` and every tenant has
  `database: "none"`. With a database: every environment has its `database`
  block and every tenant has `database: "shared"`.

## Rules the schema cannot express

The console checks these itself, on a file the schema accepts:

- Component names are unique within the project.
- Environment names are unique within the project.
- Tenant names are unique within an environment.
- Two components never share a folder, and one component's folder is never
  inside another's.
- At most one component has `address: "main"`.
- A tenant does not have the name of a component of the project.
- An environment does not have the name of the project, nor of a component or
  a tenant of the project (decision 79).
- Project name plus environment name have at most 17 characters together.
- `versions.from` names another environment of the project, and the chain has
  no loop.
- At most one environment has `alias: true`.
- No two environments share the same own domain.
- `instances` only with open access.
- `prd` has `versions.source: "promoted"` with `confirm: true` (decision 78).
  From roadmap step 3.3 on, it is also the one with `alias: true`.

## Provider values

The lists in the schema grow as modules are built. Today they hold only the
first representative of each family; see the family table in
[decisions.md](decisions.md).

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
| | The phase (Incubation or Launched) | Told by having `prd` or not |
| | The DNS of `aleogr.dev` | Belongs to the console |
| | Free-text notes | Nowhere |

## Fields

### Top level

| Key | Type | Meaning |
|---|---|---|
| `version` | `1` | Version of the file format |
| `name` | short name | Project name used in resources. Never changes |
| `displayName` | text | Name shown on screens |
| `test` | boolean | `true` for a test project; shown apart and created in the test area |
| `repo` | object | The repository family |
| `cloud` | object | The cloud family: `provider` and `region`. One cloud for all environments |
| `database` | object | The database family: `provider` |
| `registry` | object | The image registry family: `provider` |
| `components` | list | The programs of the project, at least one |
| `environments` | object | `dev`, `uat` and `prd`, each present only if the project has it |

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

| Key | Values | Meaning |
|---|---|---|
| `name` | short name | Component name; unique in the project |
| `stack` | `go` | Language |
| `version` | text | Language version, for example `1.27` |
| `path` | short name | Always equal to `name` |
| `address` | `main`, `path`, `none` | How the component is reached; see [naming.md](naming.md) |
| `database` | boolean | Whether it uses the project's database |
| `public` | boolean | `true` opens it to anyone in every environment |

### `environments`

| Key | Meaning |
|---|---|
| `dev.tenants`, `uat.tenants`, `prd.tenants` | List of tenants of that environment |
| `tenants[].name` | Tenant short name |
| `tenants[].services` | `shared`: one more address for the project's services. A dedicated mode is reserved |
| `tenants[].database` | `shared`: data in the environment's database. A dedicated mode is reserved |
| `prd.domain` | The project's own domain |
| `prd.dns.provider` | Who hosts the DNS of that domain (`cloudflare`) |

## Rules the schema enforces

- Short names: 3 to 14 characters, lowercase letters and digits, starting
  with a letter; never `dev`,
  `uat` or `prd`. The project name is also never `shared` or `aleogr`.
- Every key is required: the file writes every choice.
- No unknown keys.
- `dev` is required; `prd` requires `uat`.
- `prd` requires `domain` and `dns`; `dev` and `uat` do not accept them.

## Rules the schema cannot express

The console checks these itself:

- Component names are unique within the project.
- Tenant names are unique within an environment.
- A component's `path` equals its `name`.
- At most one component has `address: "main"`.

## Provider values

The lists in the schema grow as modules are built. Today they hold only the
first representative of each family; see the family table in
[decisions.md](decisions.md).

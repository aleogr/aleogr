# Names, addresses and labels

The console has no database: it recognizes each resource by its name and its
labels. All values below are fictitious examples.

## Name rules

| Name | Rule |
|---|---|
| Project (short name) | 3 to 14 characters, lowercase letters and digits only, starting with a letter, no hyphen. Never changes. Not `shared`, `aleogr`, `dev`, `uat` or `prd`. |
| Component | Same rule. Not `dev`, `uat` or `prd`. |
| Tenant | Same rule. Not `dev`, `uat` or `prd`. |
| Display name | Free text. Shown only on screens; can change at will. |
| Suffix | 4 random characters, generated when the environment box is created. Lives in the cloud, not in the project file. |

A hyphen separates everything. An underscore appears only in database names.
Because no name contains a hyphen, no address is ambiguous.

## Environments

| Environment | Purpose | Notes |
|---|---|---|
| `dev` | Gathers the day's work; where risky things are tried | Always runs the newest version |
| `uat` | Guests use and validate the product | Offline while the shared database instance is stopped |
| `prd` | Real customers | Own database instance and own domain; having it means the project is launched |

One of each per project, no copies. Order: `dev` first; `uat` only with `dev`;
`prd` only with `uat`.

## Resource names

| What | Pattern | Example |
|---|---|---|
| Environment box | `aleogr-<environment>-<project>-<suffix>` | `aleogr-uat-loja-a4d2` |
| Shared platform box (one per cloud) | `aleogr-shared-<suffix>` | `aleogr-shared-k7m2` |
| Resource of a component | `<project>-<component>` | `loja-api` |
| Database on the shared instance | `<project>_<environment>_<suffix>` | `loja_uat_a4d2` |
| Dedicated service of a tenant (reserved) | `<project>-<tenant>-<component>` | `loja-acme-api` |
| Dedicated database of a tenant (reserved) | `<project>_<environment>_<tenant>_<suffix>` | `loja_uat_acme_a4d2` |

The longest possible box name is 30 characters
(`aleogr-` + 3 + `-` + 14 + `-` + 4).

## Addresses

One level under `aleogr.dev`. The component goes in the path, never in the
hostname.

| What | Pattern | Example |
|---|---|---|
| Project (its `main` component) | `<project>-<environment>.aleogr.dev` | `loja-uat.aleogr.dev` |
| Component by path | the project address plus `/<component>` | `loja-uat.aleogr.dev/api` |
| Tenant | `<tenant>-<project>-<environment>.aleogr.dev` | `acme-loja-uat.aleogr.dev`, `acme-loja-uat.aleogr.dev/api` |
| Clean alias (points to `uat` until launch) | the same, without the environment | `loja.aleogr.dev`, `loja.aleogr.dev/api` |
| Production of a launched project | the project's own domain; component in the path; tenant as subdomain | `loja.com.br`, `loja.com.br/api`, `acme.loja.com.br` |

After launch, the clean alias redirects to the project's own domain. `dev` and
`uat` stay under `aleogr.dev`.

A component's address kind is one of:

| Kind | Meaning |
|---|---|
| `main` | Answers at the project address |
| `path` | Answers at the project address plus `/<component>` |
| `none` | Has no address (for example a worker) |

### Who can open an address

| Address | Access |
|---|---|
| Anything under `aleogr.dev` | Closed, guest list |
| `prd` on the project's own domain | Open |
| A component marked `public` | Open, in every environment |
| The console's public presentation (`aleogr.dev/`) | Open |
| The console (`aleogr.dev/console`) | Only the operator |

## Labels

| Label | Example | Meaning |
|---|---|---|
| `aleogr-project` | `loja` (or `shared`) | Which project it belongs to |
| `aleogr-environment` | `uat` | Which environment |
| `aleogr-component` | `api` | Which component, when it belongs to one only |
| `aleogr-tenant` | `acme` | Which tenant, when it is dedicated to one (reserved) |
| `aleogr-managed` | `true` | Created by the console, which may change it |

A resource without these labels is "made outside": it is shown and never
touched.

## DNS records

Every record of `aleogr.dev` is shown as it is at the provider, grouped by what
it does (project addresses, e-mail, domain proofs). The console only changes
the records it created.

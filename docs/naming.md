# Names, addresses and labels

The console has no database: it recognizes each resource by its name and its
labels. All values below are fictitious examples.

## Name rules

| Name | Rule |
|---|---|
| Project (short name) | 3 to 14 characters, lowercase letters and digits only, starting with a letter, no hyphen. Never changes. Not `shared`, `aleogr`, `dev` or `prd`. |
| Component | Same rule. Not `dev` or `prd`. |
| Tenant | Same rule. Not `dev` or `prd`, nor the name of a component of the project. |
| Environment | Same rule. Not `shared`, `aleogr` or `remove`, nor the name of the project, of a component or of a tenant of the project (decision 79). Project name plus environment name: at most 17 characters together. |
| Display name | Free text. Shown only on screens; can change at will. |
| Suffix | 4 random characters, generated when the environment box is created. Lives in the cloud, not in the project file. |

A hyphen separates everything. An underscore appears only in database names.
Because no name contains a hyphen, no address is ambiguous.

## Environments

Environments are a free list per project. Each one has a name and its own
properties. `dev` and `prd` are ready-made templates (decision 71); `uat` is
here as an example of an environment the operator describes.

| Property | Options | `dev` template | `uat`, an example | `prd` template |
|---|---|---|---|---|
| How it receives versions | Always the newest, or promoted from another environment | Newest | Promoted from `dev` | Promoted from the environment chosen when launching, with its own confirmation |
| Database | Shared instance (stops at night and on weekends) or its own (always on) | Shared | Shared | Own |
| Access | Closed (guests) or open | Closed | Closed | Open |
| Address | Under `aleogr.dev` or on its own domain | `aleogr.dev` | `aleogr.dev` | Own domain |
| Clean alias points to it | Yes or no; at most one per project. After launch it is no longer a choice (decision 78) | No | As the operator chooses | Always, once open |

`prd` is never set to always run the newest version (decision 78). Open access
is allowed only on the project's own domain. A project is launched
when it has an open environment on its own domain.

## Resource names

| What | Pattern | Example |
|---|---|---|
| Folder of a project (decision 63) | `<project>` | `loja` |
| Environment box | `aleogr-<environment>-<project>-<suffix>` | `aleogr-uat-loja-a4d2` |
| Shared platform box (one per cloud) | `aleogr-shared-<suffix>` | `aleogr-shared-k7m2` |
| Resource of a component | `<project>-<component>` | `loja-api` |
| Identity a service runs as | the same as the service | `loja-api` |
| Image registry of an environment | `<project>` | `loja` |
| Trust in the repository of the project (decision 64), in the environment box | pool `github`, provider `repository` | `github`, `repository` |
| Account the automation of the project acts as, in the environment box | `aleogr-publisher` | `aleogr-publisher` |
| User of a database: the identity a service or a job runs as (decision 67) | `<project>-<component>@<box>.iam` | `loja-api@aleogr-uat-loja-a4d2.iam` |
| Variables that tell a program where its database is | `DATABASE_HOST`, `DATABASE_NAME`, `DATABASE_USER` | |
| Schedule of a job, in the environment box | the same as the job | `loja-cleanup` |
| Account the schedules of an environment act as, in the environment box | `aleogr-scheduler` | `aleogr-scheduler` |
| Door of an environment (decision 65): the Worker and its guest list, at Cloudflare | `aleogr-<environment>-<project>` | `aleogr-uat-loja` |
| Guest list of a tenant (decision 47), at Cloudflare | `aleogr-<environment>-<project>-<tenant>` | `aleogr-uat-loja-acme` |
| Trust in the guest list of the address (decision 56), in the environment box | pool `door`, provider `access` | `door`, `access` |
| Account the door acts as, in the environment box | `aleogr-door` | `aleogr-door` |
| Shared database instance (one per cloud now; one per region reserved) | `aleogr-shared-<region>` | `aleogr-shared-us-central1` |
| Database on the shared instance | `<project>_<environment>_<suffix>` | `loja_uat_a4d2` |
| Dedicated service of a tenant (reserved) | `<project>-<tenant>-<component>` | `loja-acme-api` |
| Database of one component only (reserved) | `<project>_<environment>_<component>_<suffix>` | `loja_uat_api_a4d2` |
| Dedicated database of a tenant (reserved) | `<project>_<environment>_<tenant>_<suffix>` | `loja_uat_acme_a4d2` |

The cloud limits a box name to 30 characters. `aleogr-`, the two hyphens and
the suffix take 13, so project name plus environment name have at most 17
characters together.

## Addresses

One level under `aleogr.dev`. The component goes in the path or, with its own
hostname, in front of the name.

| What | Pattern | Example |
|---|---|---|
| Project (its `main` component) | `<project>-<environment>.aleogr.dev` | `loja-uat.aleogr.dev` |
| Component by path | the project address plus `/<component>` | `loja-uat.aleogr.dev/api` |
| Component with its own hostname | `<component>-<project>-<environment>.aleogr.dev` | `api-loja-uat.aleogr.dev` |
| Tenant, component with its own hostname | `<tenant>-<component>-<project>-<environment>.aleogr.dev` | `acme-api-loja-uat.aleogr.dev` |
| Tenant | `<tenant>-<project>-<environment>.aleogr.dev` | `acme-loja-uat.aleogr.dev`, `acme-loja-uat.aleogr.dev/api` |
| Clean alias (points to the environment marked for it) | the same, without the environment | `loja.aleogr.dev`, `loja.aleogr.dev/api` |
| An environment on its own domain | the project's own domain; component in the path or as subdomain; tenant as subdomain | `loja.com.br`, `loja.com.br/api`, `api.loja.com.br`, `acme.loja.com.br` |

When the environment marked for the clean alias is on its own domain, the alias
redirects to that domain.

A component's address kind is one of:

| Kind | Meaning |
|---|---|
| `main` | Answers at the project address |
| `path` | Answers at the project address plus `/<component>` |
| `host` | Answers at its own hostname, with the component name in front |
| `none` | Has no address (for example a worker) |

### Who can open an address

| Address | Access |
|---|---|
| Anything under `aleogr.dev` | Closed, guest list |
| An environment on the project's own domain | Open or closed, as the environment says |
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
| `aleogr-version` | the commit of the version | The name of a promoted version, on the service or job that runs it: its image is named by a digest, which tells nobody which version it is |

A resource without these labels is "made outside": it is shown and never
touched.

## DNS records

Every record of `aleogr.dev` is shown as it is at the provider, grouped by what
it does (project addresses, e-mail, domain proofs). The console only changes
the records it created.

A record created by the console carries a mark that says so. Where the mark
lives depends on the DNS vendor; for Cloudflare it is the comment of the
record, starting with `aleogr-managed`. See [families.md](families.md).

# Stage 5b, the tenants of a project: design

Status: proposed on 2026-11-30, not built. Second part of stage 5 ([design of 5a](2026-11-29-pilot-stage-5a-design.md), built and run): a tenant declared in an environment answers at its own address under the project's.

## Why

A product with tenants gives each one an address of its own: `<tenant>.<project>-<environment>.<domain>`. Stage 5a made the project's address; a tenant's is one more name of the same service, with its own DNS record, mapping and certificate ([DESIGN.md](../DESIGN.md) section 6.1: tenants are explicit, there is no wildcard).

## Proven before this design (2026-11-30, by hand, at no cost)

A second-level name was mapped to the service that holds the reference project's address, with an unproxied `CNAME`, and removed afterwards.

| Fact | Result |
|---|---|
| Google accepts a mapping of a name two labels under the domain | yes |
| Its certificate is issued | yes, between 50 and 67 minutes after the creation, as for a first-level name |
| The login protects it | yes: the page with the login, IAP's redirect without it |
| Cloudflare accepts the record beside the project's own `CNAME` one label above | yes |

## Goals

- `project-declare` adds a tenant; the cycle of a change (apply, merge, apply) makes its address, as it makes a component's.
- A tenant's address reaches the component that holds the project's address, behind the same login.
- The plan tells of what is in the cloud and no longer declared, so that a tenant or an address taken out of the declaration is not forgotten there.
- Nothing is paid.

## Not in this part

- Removing anything from the cloud (stage 6). Taking a tenant out of the declaration removes the key only.
- What a tenant's page shows: that is the project's code. In the reference project the component `status` will say which tenant it was called for, by a change in its own repository made during the real run.
- The shortcut `tenant-add` of [DESIGN.md](../DESIGN.md) section 12: `project-declare` and `project-apply` are enough.

## Approaches considered

| | How | Why not, or why |
|---|---|---|
| **A (chosen)** | A tenant is one more host of the row `addresses`, made by the address and record skills of stage 5a | No new skill and no new write: the two writes and every rule of 5a apply as they are, with a host of one more label |
| B | A row and skills of their own for tenants | The same reads and writes written twice |
| C | A wildcard record and certificate | Rejected in [DESIGN.md](../DESIGN.md) section 16: no free wildcard certificate, and the zone would not show which tenants exist |

The how was left to me by the owner; the owner chose that the reference project shows the tenant in its page.

## The declaration

```json
"environments": { "dev": { "tenants": ["acme", "globex"] } }
```

- `tenants` is a list of names, each once, in the order they were added; an empty list is not written.
- A tenant's name: lower-case letters, digits and `-`, beginning with a letter and not ending with `-`, at most 30 characters; and the whole address has at most 64 characters (Google's limit for a mapped name), checked with the domain of `defaults.json`.
- Tenants need a component with `"address": "project"`: they hang under its address. `address=no` or `address=component` on that component is refused while an environment has tenants.
- `project-declare environment=<env> tenant=<name>` adds one; with `remove=yes` it takes the name out of the list. One tenant per call. The key is additive: no new version of the declaration.
- The address: `<tenant>.<project>-<environment>.<domain>`, mapped to the service of the component that has `"address": "project"`.

## What changes in what stage 5a built

- **The rule of names** of the address and record skills, and the guards of their two writes, accept a host of one or two labels under the domain: the last label under the domain begins with `<project>-` as today, and one label may come before it, a tenant's by its pattern. Nothing else of the two writes changes: the same exact `create`, the same exact record, with the comment `aleogr:<project>`.
- **`project-plan`**: the hosts of the row `addresses` are the components' and the tenants', in the declaration's order, each with the states of stage 5a. The result block names the tenant of a host.
- **`project-apply`**: unchanged in what it does; it makes the mapping, then the record, of each host that is missing.
- **The sentence of an address that needs attention** is said once in an answer (it was printed twice in the first real run of that path).

## What is in the cloud and no longer declared

Stage 5a's first correction left an address with its mapping and record after it left the declaration, and nothing said so. From this part on, a plan of a project with an address also reads:

- the mappings of the project's own GCP project (`gcloud beta run domain-mappings list`, already a read of stage 5a);
- the records of the zone whose comment is `aleogr:<project>` (one more read of the DNS plugin: the zone's records filtered by that comment, the skill keeping only the records whose comment is exactly that).

A mapping or a record whose name is not a declared host is listed in one line under the table, `Not declared any more, still there: <hosts>`, with the command that removes the mapping and the place of the record, for the owner. It is told, not acted on: the row's state and `nothing to do` are as without it, and nothing is held back because of it. Stage 6 gives the tooling the removal.

## Known limits

- Each tenant's address takes about an hour to answer, by its certificate; a plan reads one mapping and one record more per tenant (about two seconds each).
- Google's limits on mappings and certificates for one domain are not known to me beyond the documentation; a refused mapping is the state `needs attention` of stage 5a.
- The names of tenants become public once their certificates are issued.
- A tenant taken out of the declaration keeps its address until it is removed by hand.

## Build and tests

One part, one pull request, three tasks: the declaration with the rule of names and the guards; the two reads of what is no longer declared; the orchestrator, the documents and the versions. Rules by free tests as in stage 5a (scenarios, unit tests, the golden commands unchanged and re-proven for a two-label host, each guard's refusals: three labels, a tenant label that looks like another project's address, upper case); at most five model scenarios, once; one final review.

## Real run

In the reference project, at no cost: a change of the project's own code so that `status` says which tenant it was called for (its own pull request); `project-declare environment=dev tenant=acme`, apply, merge, apply; about an hour later a plan shows the row `as declared`; `acme.<the project's address>` opens with the login and names the tenant, the project's own address names none, and a request with no login is refused. Then `tenant=acme remove=yes`, apply, merge, apply: the plan lists the address as no longer declared, with what to remove; it is removed by hand and the line is gone.

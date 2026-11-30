# aleogr-dns-cloudflare

The plugin of the DNS family for Cloudflare. Built like the other plugins: the command
`bin/aleogr-dns-cloudflare`, its copy of the shared module in `scripts/`, one module per
skill in `scripts/skills/`, and one shell per skill in `skills/`. It ships no MCP server.

## How it talks to the providers

- **Cloudflare:** `curl` to `https://api.cloudflare.com/client/v4/...`, shown and run like
  every provider command. The key is given to `curl` on its standard input
  (`--config -`), one line that the shared module builds itself; it is never an
  argument, so it is in no `+` line and in no process list.
- **The key:** read with `gcloud secrets versions access latest --secret=<name>
  --project=<shared project id>`. Its output is held as a hidden value: never printed,
  never in a result, never in an error's text. Only this plugin's command may run that
  read and any `curl`; every other plugin's command refuses them.

The command shapes this plugin may run are in the shared module (`PLUGIN_READS`, and
`WRITE_SHAPES` for a skill that writes). Nothing else runs.

The `curl` shapes, argument for argument (`--disable` first, so no configuration file of
the machine is read): three reads, and one write, which only `cloudflare_record-add` may run
and only in `mode=apply`.

```
curl --disable --silent --show-error --max-time 30 --config - --request GET https://api.cloudflare.com/client/v4/zones?name=<domain>
curl --disable --silent --show-error --max-time 30 --config - --request GET https://api.cloudflare.com/client/v4/zones/<zone id>/dns_records?name=<host>
curl --disable --silent --show-error --max-time 30 --config - --request GET https://api.cloudflare.com/client/v4/zones/<zone id>/dns_records?comment.exact=aleogr:<project>&per_page=100
curl --disable --silent --show-error --max-time 30 --config - --request POST --header "Content-Type: application/json" --data <the record> https://api.cloudflare.com/client/v4/zones/<zone id>/dns_records
```

`<the record>` is accepted only as the exact text of the one record the tooling makes
for a host: `{"type":"CNAME","name":"<host>","content":"ghs.googlehosted.com","proxied":false,"ttl":1,"comment":"aleogr:<project>"}`.
The comment marks a record the tooling made, and for which project. The zone's id is
found by the domain's name on every run, is written nowhere, and is hidden in the `+ `
lines (`zones/<zone>/dns_records`). No `PUT`, `PATCH` or `DELETE` exists in the plugin,
and the shared module refuses them for every skill.

The third read (stage 5b, of `cloudflare_record-list` only) is matched in full: that zone
id, the comment `aleogr:<project>` with a project by the rule of project names, the two
parameters in that order and nothing else. It lists the records the tooling made for one
project, whatever their names; the skill keeps only the records whose comment is exactly
that text, so a filter Cloudflare ignores gives the same list, and it fails the read
when the answer says, or may hide, that the zone has more records than one page of 100
holds. That Cloudflare takes `comment.exact=` with the colon as written has not been
seen for real yet (`docs/DESIGN.md` section 18).

## Skills

| Skill | What it does |
|---|---|
| `cloudflare_zone-describe projectId=<shared project id> secret=<name> domain=<domain>` | Reads whether the key is stored, is accepted by Cloudflare and reaches the zone of the domain. Read-only, no `mode`. Result field `key`: `ready`, `not stored` (the secret or an enabled latest version is missing), `refused` (Cloudflare refuses the key, shows it no zone of that name, or the stored value is not a token); `failed` for anything else, with one fixed sentence. The zone's id is in no output. |

| `cloudflare_record-describe projectId=<shared project id> secret=<name> domain=<domain> project=<project name> hosts=<host>[,<host>...]` | Reads the key and the zone, once, then the records at each host's name. Read-only, no `mode`. Per host, `record`: `missing` (no record of any type at the name), `ready` (exactly the record the tooling makes for that project) or `other` (anything else: another type, another target, proxied, another or no comment, more than one record; `differs` says which, and says `owner` when the comment is `aleogr:<another project's name>`: the name is then that project's, and the answer says to change this project's declaration, never to remove the record). A key `not stored` or `refused` is said once, as `cloudflare_zone-describe` says it, with no host read. |
| `cloudflare_record-list projectId=<shared project id> secret=<name> domain=<domain> project=<project name>` | Reads the key and the zone, once, then, in one read, the records of the zone marked `aleogr:<project>`, of any type and any name. Read-only, no `mode`. `records`: each record's `name` and `type`, sorted by name, only when `key` is `ready` and the status is `unchanged`; beside a key `not stored` or `refused` the list is empty and means "not read"; on a failed read it is `null`, never an empty list (more records than the page holds, a refusal, an answer that cannot be understood, a marked record whose name is not a host name under the domain). It applies no rule of names of a project: the caller compares the names with the declared hosts. |
| `cloudflare_record-add` with the same arguments and `mode=plan\|apply` (default `plan`) | Creates the record of each host that has none: one `POST`, then the host is read again and the read decides. Per host, `record`: `ready`, `would-create`, `created`, `other` or `failed`. It never changes or removes a record: a host that is `other` is left as it is, with an item in `pending` that says what to look at. Every host is read before the first write, so a read that fails writes nothing. A host whose `POST` ran and whose name is read back with a record that is not the tooling's is `failed`, with a sentence that says a record was written and what to look at; `posted` names every host whose `POST` ran. Its status is `failed` when one host failed, while the hosts it made are still in `created`: a caller reads the hosts, not the status alone. |

A host of `cloudflare_record-describe` and `cloudflare_record-add` is lower case and is one
label under the domain, beginning with `<project>-` (`<project>-<environment>.<domain>` or
`<project>-<component>-<environment>.<domain>`), or two, for a tenant's address:
`<tenant>.<project>-<environment>.<domain>`, a tenant's name (letters and digits,
beginning with a letter, at most 30, no `-`) and then the project's own address, the
label that is exactly `<project>-dev`, `<project>-hom` or `<project>-prd`
(`docs/DESIGN.md` section 6.1). Three labels, or a tenant's name before any other label
(another project's, a component's address), are refused before any read. The key, the zone's id, a record's id and Cloudflare's
messages are in no output. A record costs nothing.

## Who uses it

The platform's orchestrators (`/aleogr:platform-plan`, `/aleogr:platform-apply`) call
`cloudflare_zone-describe` for the row `dns`, only once `gcp_secret-describe` of
`aleogr-cloud-gcp` says the secret holds a value. They need this plugin installed:
without its command they end before their first read, with the sentence that names it.
The key is stored by the owner, in a terminal, with the command the section `DNS` of
`platform-apply` prints (`docs/DESIGN.md` section 6.8); no skill takes it as an argument.

The project's orchestrators call the record skills, only for a declaration that gives a
component an `address`: `/aleogr:project-plan` calls `cloudflare_record-describe` for its
row `addresses`, once for all hosts, after `gcp_address-describe` of `aleogr-cloud-gcp`
read the mappings; `/aleogr:project-apply confirm=yes` calls `cloudflare_record-add
mode=apply` for the hosts whose mapping exists, after `gcp_address-setup` made the
missing mappings and only for a host of which nothing needs attention (`docs/DESIGN.md`
section 12). A tenant declared in an environment is one more host of both calls.

Since stage 5b `/aleogr:project-plan` also calls `cloudflare_record-list`, after
`gcp_address-list` of `aleogr-cloud-gcp` listed the mappings of the project's GCP project,
to tell of a record whose name is no longer declared: with an address declared and the
key ready, and, without an address, only when that list found a mapping. A project that
never had an address still never runs this plugin's command: not one `curl`, not one read
of the secret. Without an address this plugin is not required: when it is not installed
and a mapping was found, the plan says that the DNS records were not read.

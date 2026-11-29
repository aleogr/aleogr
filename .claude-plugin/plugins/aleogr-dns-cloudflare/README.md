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

The one `curl` shape today, argument for argument (`--disable` first, so no configuration
file of the machine is read):

```
curl --disable --silent --show-error --max-time 30 --config - --request GET https://api.cloudflare.com/client/v4/zones?name=<domain>
```

## Skills

| Skill | What it does |
|---|---|
| `cloudflare_zone-describe projectId=<shared project id> secret=<name> domain=<domain>` | Reads whether the key is stored, is accepted by Cloudflare and reaches the zone of the domain. Read-only, no `mode`. Result field `key`: `ready`, `not stored` (the secret or an enabled latest version is missing), `refused` (Cloudflare refuses the key, shows it no zone of that name, or the stored value is not a token); `failed` for anything else, with one fixed sentence. The zone's id is in no output. |

`cloudflare_record-describe` and `cloudflare_record-add` come with stage 5a-2
(the design of stage 5a, in `docs/plans/`). No `PUT`, `PATCH` or `DELETE` exists in
the plugin.

## Who uses it

The platform's orchestrators (`/aleogr:platform-plan`, `/aleogr:platform-apply`) call
`cloudflare_zone-describe` for the row `dns`, only once `gcp_secret-describe` of
`aleogr-cloud-gcp` says the secret holds a value. They need this plugin installed:
without its command they end before their first read, with the sentence that names it.
The key is stored by the owner, in a terminal, with the command the section `DNS` of
`platform-apply` prints (`docs/DESIGN.md` section 6.8); no skill takes it as an argument.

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

## Skills

None yet: this version is the plugin's skeleton. Its command answers `--suite`, and
answers an unknown skill as every plugin's command does.

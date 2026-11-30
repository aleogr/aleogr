---
description: Cloudflare (DNS) record describe. Use to learn, for each address of a project, whether its name has no DNS record, has the record the tooling makes, or has something else. Read-only; the project's plan calls it.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_record-describe), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_record-describe *)
---

# cloudflare_record-describe

Reads the DNS key from Secret Manager, held as a hidden value, and the zone of the domain, once, as `cloudflare_zone-describe` does; then reads the records at the name of each host and says, per host, one of: `missing` (the name has no record of any type), `ready` (exactly one record, the one the tooling makes: a `CNAME` to `ghs.googlehosted.com`, not proxied, with the comment `aleogr:<project>`), `other` (anything else: another type, another target, proxied, another or no comment, more than one record). A record whose comment is `aleogr:<another project's name>` is that project's: what differs is then said with the word `owner`, the other project's name is not printed, and the answer says the name belongs to that project and that this project's declaration must change, never that the record be removed. A key that is `not stored` or `refused` is said once, in the words of `cloudflare_zone-describe`, and no host is read. It never creates, changes or deletes anything and has no `mode`. The key is never printed: it is given to `curl` on its standard input, so it is in no command shown, and the answer holds neither the key, nor the zone's id, nor any text of Cloudflare's answer.

## Arguments

Free text after the skill name, as `key=value` pairs. All five are required.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The shared platform project, which holds the secret. |
| `secret=<name>` | The name of the secret that holds the key (`platform.dns.secret` of the defaults). |
| `domain=<domain>` | The domain of the zone, in lower case (`example.dev`). |
| `project=<name>` | The project's name: the record's comment is `aleogr:<name>`, and every host begins with `<name>-`; a tenant's address has the tenant's name before the project's own address, `<name>-<environment>`. |
| `hosts=<host>[,<host>...]` | The hosts to read, separated by commas, none twice: each one label under the domain (`demo-dev.example.dev`), or two for a tenant's address (`acme.demo-dev.example.dev`: a tenant's name, of letters and digits with no `-`, then the project's own address and nothing else, the label `<name>-dev`, `<name>-hom` or `<name>-prd`). |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_record-describe <arguments>
```

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is the sentence `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare could not be run: update the plugin aleogr-dns-cloudflare, then try again.` followed by this block, and nothing else:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "dns",
  "provider": "cloudflare",
  "action": "record-describe",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-dns-cloudflare, then try again" } ]
}
```

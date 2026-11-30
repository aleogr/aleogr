---
description: Cloudflare (DNS) record list. Use to learn which DNS records of the zone carry a project's mark, the comment `aleogr:<project>`, each with its name and type. Read-only; the project's plan calls it to find the records that are there and no longer declared.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_record-list), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_record-list *)
---

# cloudflare_record-list

Reads the DNS key from Secret Manager, held as a hidden value, and the zone of the domain, once, as `cloudflare_zone-describe` does; then reads, in one read, the records of the zone filtered by the comment `aleogr:<project>` (one page of 100), and gives the name and the type of each record whose comment is exactly that, of any type, sorted by name, then by type. Cloudflare's filter is not trusted: records with another comment in the answer are left out. A key that is `not stored` or `refused` is said once, in the words of `cloudflare_zone-describe`, and no record is read. The answer is `failed`, with `records` null and never a shorter list, when Cloudflare refuses the read, cannot be reached or answers something else, when the answer says or may hide that the zone has more records than the one page holds, and when a record with the mark has a name that is not a host name under the domain or a type that is not a record type's word. It never creates, changes or deletes anything and has no `mode`. The key is never printed: it is given to `curl` on its standard input, so it is in no command shown, and the answer holds neither the key, nor the zone's id, nor any text of Cloudflare's answer but those names and types.

## Arguments

Free text after the skill name, as `key=value` pairs. All four are required.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The shared platform project, which holds the secret. |
| `secret=<name>` | The name of the secret that holds the key (`platform.dns.secret` of the defaults). |
| `domain=<domain>` | The domain of the zone, in lower case (`example.dev`). |
| `project=<name>` | The project's name: the records listed are those whose comment is `aleogr:<name>`. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_record-list <arguments>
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
  "action": "record-list",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-dns-cloudflare, then try again" } ]
}
```

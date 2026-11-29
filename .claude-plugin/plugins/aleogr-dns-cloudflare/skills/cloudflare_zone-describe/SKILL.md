---
description: Cloudflare (DNS) zone describe. Use to learn whether the DNS key of the platform is stored in Secret Manager, is accepted by Cloudflare and reaches the zone of the domain. Read-only; the platform's plan calls it.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_zone-describe), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_zone-describe *)
---

# cloudflare_zone-describe

Reads the DNS key from Secret Manager, held as a hidden value, then asks Cloudflare for the zone of the domain with it, and says one of: `ready` (the key is stored and Cloudflare shows it exactly the zone of that name), `not stored` (the secret or an enabled version of it is missing; Cloudflare is not asked), `refused` (the stored value is not a token, Cloudflare refuses it, or it reaches no zone of that name). It never creates, changes or deletes anything and has no `mode`. The key is never printed: it is given to `curl` on its standard input, so it is in no command shown, and the answer holds neither the key, nor the zone's id, nor any text of Cloudflare's answer.

## Arguments

Free text after the skill name, as `key=value` pairs.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The shared platform project, which holds the secret. |
| `secret=<name>` | The name of the secret that holds the key (`platform.dns.secret` of the defaults). |
| `domain=<domain>` | The domain whose zone the key must reach, in lower case (`example.dev`). |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_zone-describe <arguments>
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
  "action": "zone-describe",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-dns-cloudflare, then try again" } ]
}
```

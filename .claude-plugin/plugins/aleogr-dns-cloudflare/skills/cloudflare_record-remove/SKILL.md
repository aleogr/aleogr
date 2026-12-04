---
description: Cloudflare (DNS) record remove. Use to remove the DNS record of each address of a project whose record is exactly the one the tooling made for it. It never changes a record and never removes one that is not the tooling's. Plan by default.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" --read-only cloudflare_record-remove), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" --read-only cloudflare_record-remove *)
---

# cloudflare_record-remove

Reads the DNS key and the zone of the domain, once, then the records at the name of each host, as `cloudflare_record-describe` does. Per host the answer says one of: `absent` (the name has no record of any type), `removable` (`mode=plan`: the name has one record and it is exactly the one the tooling makes for this project, a `CNAME` to `ghs.googlehosted.com`, not proxied, automatic TTL, with the comment `aleogr:<project>`), `removed` (`mode=apply` removed that record, by the id read in the same run, then read the name again and found none), `blocked` (the name has something else, with what differs: it is never touched, it holds no other host, and the answer says to look at it by hand, or, when the record is another project's, that it must not be removed), `failed` (the delete ran and the name still has a record, or could not be read again; the others go on). `deleted` names every host whose delete ran in this run. A read that fails ends the run before anything is removed. A key that is `not stored` or `refused` is said once, in the words of `cloudflare_zone-describe`, and nothing is read or removed. This skill never changes a record, and removes only a record that is exactly the tooling's for this project. The key is never printed: it is given to `curl` on its standard input, so it is in no command shown, and the answer holds neither the key, nor the zone's id, nor a record's id, nor any text of Cloudflare's answer.

## Arguments

Free text after the skill name, as `key=value` pairs. All five are required: every argument but `mode`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The shared platform project, which holds the secret. |
| `secret=<name>` | The name of the secret that holds the key (`platform.dns.secret` of the defaults). |
| `domain=<domain>` | The domain of the zone, in lower case (`example.dev`). |
| `project=<name>` | The project's name: only a record whose comment is `aleogr:<name>` is removed, and every host begins with `<name>-`; a tenant's address has the tenant's name before the project's own address, `<name>-<environment>`. |
| `hosts=<host>[,<host>...]` | The hosts, at most five, separated by commas, none twice: each one label under the domain (`demo-dev.example.dev`), or two for a tenant's address (`acme.demo-dev.example.dev`: a tenant's name, of letters and digits with no `-`, then the project's own address and nothing else, the label `<name>-dev`, `<name>-hom` or `<name>-prd`). |
| `mode=plan\|apply` | `plan` (default) reports what would change and changes nothing; `apply` executes. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" cloudflare_record-remove <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare" --read-only cloudflare_record-remove <arguments>
  ```

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is one sentence followed by the block below, and nothing else:

- When the command was the one for `mode=apply`, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare ended without an answer: it may have changed something before it stopped. Read the state (run this skill with mode=plan, or the plan of the orchestrator) before running it again.` In the block, `"mode": "apply"` takes the place of `"mode": "plan"` and `"notes": "the run may have changed something"` the place of `"notes": "nothing was run"`.
- When it was the `--read-only` command, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-dns-cloudflare could not be run: update the plugin aleogr-dns-cloudflare, then try again.` and the block is as it is below.

The block:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "dns",
  "provider": "cloudflare",
  "action": "record-remove",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-dns-cloudflare, then try again" } ]
}
```

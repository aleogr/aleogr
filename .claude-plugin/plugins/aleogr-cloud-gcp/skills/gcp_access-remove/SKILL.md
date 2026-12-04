---
description: Google Cloud (GCP) access remove. Use to take one person off the list of who gets in, through the login (IAP), to the Cloud Run services of an aleogr project's components in the GCP project of an environment - by removing that person's e-mail, as `user:<e-mail>` only, from the role that passes the login on each service. It only closes: never removes a group, a domain, a service account or everyone, never the account that runs it, and grants nothing. Idempotent; plan by default. No cost.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_access-remove), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_access-remove *)
---

# gcp_access-remove

Takes one person off the list of each component's Cloud Run service `<project>-<component>`, at the login (IAP): it removes `user:<person>` from the role `roles/iap.httpsResourceAccessor` on the login policy of each service, and reads each policy before and after. Only the unconditional binding that `gcp_access-grant` makes is removed: a conditional binding that names the person is said and left, and a person let in through a group, a domain or a role on the GCP project is not seen. A service where the person is not on the list is left alone; a component whose service does not exist is left out and named, and is never a failure. Each service by itself: one whose removal fails does not hold the others.

The person who runs the command is refused, before any policy is read: the project's apply puts the running account on each service's list again, so the removal would not last. The answer says, per service, how many people it still lets in, counted as `gcp_access-grant list=yes` counts them. Nothing is ever granted here: `gcp_access-grant` lets the person in again. There is no cost.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `mode`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project of the project and environment (from `gcp_environment-describe`). |
| `project=<name>` | The aleogr project name. |
| `region=<region>` | The region of the services, for example `us-central1`. |
| `components=<name>[,<name>…]` | The components, in the declaration's order; each runs as the service `<project>-<name>`. |
| `person=<e-mail>` | The e-mail address of the one person to remove. |
| `mode=plan\|apply` | `plan` (default) reports and changes nothing; `apply` executes. |

`person` is the e-mail address of one person, only ever removed as the member `user:<person>`: never a group, a domain, a service account or everyone, and never the account that runs the command.

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_access-remove <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_access-remove <arguments>
  ```

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is one sentence followed by the block below, and nothing else:

- When the command was the one for `mode=apply`, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp ended without an answer: it may have changed something before it stopped. Read the state (run this skill with mode=plan, or the plan of the orchestrator) before running it again.` In the block, `"mode": "apply"` takes the place of `"mode": "plan"` and `"notes": "the run may have changed something"` the place of `"notes": "nothing was run"`.
- When it was the `--read-only` command, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp could not be run: update the plugin aleogr-cloud-gcp, then try again.` and the block is as it is below.

The block:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "cloud",
  "provider": "gcp",
  "action": "access-remove",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

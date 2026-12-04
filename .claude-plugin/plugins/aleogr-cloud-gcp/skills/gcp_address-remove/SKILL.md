---
description: Google Cloud (GCP) address remove. Use to remove the domain mapping of each address of a project whose mapping reaches a service of that project. It never changes a mapping and never removes one that reaches another service or that Google refused. Plan by default.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_address-remove), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_address-remove *)
---

# gcp_address-remove

Reads the domain mapping of each address, then removes the mapping of each host whose mapping reaches a service of the project (`gcloud beta run domain-mappings delete`), whatever the state of its certificate: a service named `<project name>-<component>`, as the tooling names them. A host with no mapping is `absent`. A host mapped to a service of another name is `blocked` (`other-service`), and so is one whose mapping Google marked as failed (`refused`: its condition `Ready` is `False`, the name may be in use by another project or by another mapping): nothing is removed for it, it holds no other host, and the answer says what the owner looks at by hand. After each delete the host is read again, and the read decides: `removed` when no mapping is read, `failed` when one is still there or the host could not be read; the other hosts go on. A read that fails before the deletes ends the run and removes nothing.

Per host the answer says `absent`, `removable` (`mode=plan`), `removed`, `blocked` or `failed`, in the order given; `deleteRan` names the hosts whose delete ran to its end in this run. It waits for nothing. The answer holds the hosts given and, of what Google answers, only the name of a service of the project.

The commands need the beta commands of `gcloud` (Cloud Shell has them); without them the answer is `failed` and names `gcloud components install beta`.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `mode`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project id that holds the mappings: the project's own, of the environment (`aleogr-<environment>-<project name>-<random>`). |
| `region=<region>` | The region of the mappings, such as `us-central1`. |
| `project=<project name>` | The project's name: only a mapping to a service named `<project name>-<component>` is removed, and every host begins with `<project name>-`; a tenant's address has the tenant's name before the project's own address, `<project name>-<environment>`. |
| `domain=<domain>` | The owner's domain, in lower case (`example.dev`): every host is one label under it, or two for a tenant's address. |
| `hosts=<host>[,<host>...]` | The addresses, at most five, separated by commas, none twice. A host is lowercase and is one label under the domain, beginning with `<project name>-`, or two, for a tenant's address (`acme.demo-dev.example.dev`): a tenant's name (letters and digits, beginning with a letter, at most 30, no `-`), then the project's own address of the environment of `projectId` and nothing else. |
| `mode=plan\|apply` | `plan` (default) reports what would change and changes nothing; `apply` executes. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-remove <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_address-remove <arguments>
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
  "action": "address-remove",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

---
description: Google Cloud (GCP) address setup. Use to map each address of a project that has no mapping to its Cloud Run service (a domain mapping), only for a service that exists with its login on. It never changes or removes a mapping and waits for no certificate. Plan by default.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_address-setup), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_address-setup *)
---

# gcp_address-setup

Reads the domain mapping of each address, then creates the mapping of each host that has none (`gcloud beta run domain-mappings create`), only when the host's service exists with its login on: IAP on, no public access, the invoker check on. A service named in `public` (its component is declared public) may also be exactly open: the login off, the invoker check off, the login's agent not bound, no public member. Otherwise that host is `blocked` and nothing is created for it. A host that is mapped to its service is left as it is (`ready` or `waiting`); one mapped to another service is `other`, and the answer says what to remove by hand: this skill never changes or removes a mapping. A host whose mapping Google marked as failed (its condition `Ready` is `False`: the name may be in use by another project or by another mapping) is `refused`, never `waiting`: nothing is created for it, and the answer gives the command the owner runs by hand to remove it, as text. A create that fails is that host's `failed`, and a create that ran and is read back with `Ready` `False` is `refused`: neither ever counts as `created`, and the other hosts go on.

Per host the answer says `ready`, `waiting`, `created`, `would-create`, `blocked`, `other`, `refused` or `failed`, in the order given; `createRan` names the hosts whose create ran to its end in this run. It waits for nothing: a new address answers once its DNS record exists and Google has issued its certificate, which can take an hour or more. The answer holds the hosts and the services given and nothing else of what Google answers.

The commands need the beta commands of `gcloud` (Cloud Shell has them); without them the answer is `failed` and names `gcloud components install beta`.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `mode` and `public`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project id that holds the services (the project's own, of the environment). |
| `region=<region>` | The region of the services, such as `us-central1`. |
| `project=<project name>` | The project's name: every service begins with `<project name>-`, and so does every host; a tenant's address has the tenant's name before the project's own address, `<project name>-<environment>`. |
| `domain=<domain>` | The owner's domain, in lower case (`example.dev`): every host is one label under it, or two for a tenant's address. |
| `addresses=<host>=<service>[,<host>=<service>...]` | Each address and the Cloud Run service it must reach, such as `demo-dev.example.dev=demo-web`. A host is lowercase and is one label under the domain, beginning with `<project name>-`, or two, for a tenant's address (`acme.demo-dev.example.dev`): a tenant's name (letters and digits, beginning with a letter, at most 30, no `-`), then the project's own address and nothing else, the label `<project name>-<environment>` with the environment `dev`, `hom` or `prd` (the one of `projectId`, when that is the GCP project of an environment of the project). Its service begins with `<project name>-` too; no host twice. |
| `mode=plan\|apply` | `plan` (default) reports what would change and changes nothing; `apply` executes. |
| `public=<service>[,<service>…]` | Optional: the services of the components declared public (service names, as in `addresses`). It may be empty, and may name a service that has no address in this run. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-setup <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_address-setup <arguments>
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
  "action": "address-setup",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

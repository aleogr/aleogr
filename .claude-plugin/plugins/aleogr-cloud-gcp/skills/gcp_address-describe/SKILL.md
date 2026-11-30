---
description: Google Cloud (GCP) address describe. Use to learn whether each address of a project is mapped to its Cloud Run service (a domain mapping) - missing, ready, waiting, refused by Google or mapped to another service. Read-only; the project's plan calls it for the declared addresses.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-describe), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-describe *)
---

# gcp_address-describe

Reads the domain mapping of each address, one read per host (`gcloud beta run domain-mappings describe`). Per host the answer says `missing` (no mapping of that name in the region), `ready` (mapped to the service given, and the mapping is ready), `waiting` (mapped to that service and not ready yet: its DNS record or its certificate is not there), `refused` (mapped to that service and Google marked the mapping as failed, its condition `Ready` being `False`: the name may be in use by another project or by another mapping; the answer gives the command the owner runs by hand to remove it, as text, and never runs it) or `other` (mapped to another service). Only the condition `Ready` decides between `ready`, `waiting` and `refused`. `missing` is only gcloud's own wording of a domain mapping that is not there; a read that fails in any other way makes the whole answer `failed`. It never creates, changes or deletes anything, has no `mode`, and waits for nothing. The answer holds the hosts and the services given and nothing else of what Google answers.

The reads need the beta commands of `gcloud` (Cloud Shell has them); without them the answer is `failed` and names `gcloud components install beta`.

## Arguments

Free text after the skill name, as `key=value` pairs. All five are required.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project id that holds the services (the project's own, of the environment). |
| `region=<region>` | The region of the services, such as `us-central1`. |
| `project=<project name>` | The project's name: every service begins with `<project name>-`, and so does every host; a tenant's address has the tenant's name before the project's own address, `<project name>-<environment>`. |
| `domain=<domain>` | The owner's domain, in lower case (`example.dev`): every host is one label under it, or two for a tenant's address. |
| `addresses=<host>=<service>[,<host>=<service>...]` | Each address and the Cloud Run service it must reach, such as `demo-dev.example.dev=demo-web`. A host is lowercase and is one label under the domain, beginning with `<project name>-`, or two, for a tenant's address (`acme.demo-dev.example.dev`): a tenant's name (letters and digits, beginning with a letter, at most 30, no `-`), then the project's own address and nothing else, the label `<project name>-<environment>` with the environment `dev`, `hom` or `prd` (the one of `projectId`, when that is the GCP project of an environment of the project). Its service begins with `<project name>-` too; no host twice. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-describe <arguments>
```

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is the sentence `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp could not be run: update the plugin aleogr-cloud-gcp, then try again.` followed by this block, and nothing else:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "cloud",
  "provider": "gcp",
  "action": "address-describe",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

---
description: Google Cloud (GCP) address list. Use to learn every domain mapping of a project's GCP project in a region, each with the Cloud Run service it reaches. Read-only; the project's plan calls it to find the addresses that are mapped and no longer declared.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-list), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-list *)
---

# gcp_address-list

Reads the domain mappings of one GCP project in one region, in one read (`gcloud beta run domain-mappings list`), and gives each mapping's host and the Cloud Run service it reaches, sorted by host. A mapping whose service is not a name this tooling gives a service (one made by hand) is listed with its host and `service` null, and that name is not shown. It does not say whether a mapping is ready: `gcp_address-describe` does that, per host. A project with no mapping gives an empty list. The answer is `failed`, with `mappings` null and never an empty list, when the read fails or when its answer is not a list of mappings this tooling can read: not JSON, not a list, a mapping without its host or its service, a host that is not a name this tooling knows, a host twice. It never creates, changes or deletes anything, has no `mode`, and waits for nothing. The answer holds the hosts and the services read and nothing else of what Google answers.

The read needs the beta commands of `gcloud` (Cloud Shell has them); without them the answer is `failed` and names `gcloud components install beta`.

## Arguments

Free text after the skill name, as `key=value` pairs. Both are required.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project id that holds the services (the project's own, of the environment). |
| `region=<region>` | The region of the services, such as `us-central1`. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_address-list <arguments>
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
  "action": "address-list",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

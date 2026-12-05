---
description: Google Cloud (GCP) deploy list. Use to learn every Cloud Run service of a project's GCP project in a region, each told as this tooling's (by its name, its labels and its account) or not. Read-only; the project's plan calls it to find the services that are no longer declared.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_deploy-list), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_deploy-list *)
---

# gcp_deploy-list

Reads the Cloud Run services of one GCP project in one region, in one read (`gcloud run services list`), and gives each service's name, sorted by name, with `tooling`: whether it is this tooling's. A service is this tooling's only when its name is `<project name>-<component>`, its labels `aleogr-project`, `aleogr-environment` and `aleogr-component` are the project, the environment of `projectId` and the component (other labels are not looked at), and it runs as the account `<project name>-<component>@<projectId>.iam.gserviceaccount.com`; then `component` is the component, otherwise null. `database` says whether the service has the setting `DB_USER`. For a service that is not this tooling's its access policy is read (`gcloud run services get-iam-policy`), and `publicMembers` says whether it lets in everyone (`allUsers` or `allAuthenticatedUsers`); a policy that cannot be read is null, the service is named in `policyUnread`, and the answer says so. A project with no service gives an empty list. The answer is `failed`, with `services` null and never an empty list, when the read fails or when its answer is not a list of services this tooling can read. With `accounts=yes` it also reads the service accounts of the GCP project (`gcloud iam service-accounts list`) and gives `accounts`: the accounts named `<project name>-<component>` (`<project name>-ci` excluded) that no service has the name of, sorted, each with its component, left from a component taken out; a read that fails makes the answer `failed`, with `accounts` null. It never creates, changes or deletes anything, has no `mode`, and waits for nothing. The answer holds the services' names and the components, and nothing else of what Google answers: no account, no member, no setting's value.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `accounts`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project id that holds the services: the project's own, of the environment (`aleogr-<environment>-<project name>-<random>`). |
| `project=<project name>` | The project's name. |
| `region=<region>` | The region of the services, such as `us-central1`. |
| `accounts=yes` | Also read the accounts left without a service (optional). |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_deploy-list <arguments>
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
  "action": "deploy-list",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

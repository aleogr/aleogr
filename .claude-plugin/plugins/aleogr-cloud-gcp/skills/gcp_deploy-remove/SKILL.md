---
description: Google Cloud (GCP) deploy remove. Use to remove the Cloud Run service of each component no longer declared, and its account when nothing but the tooling holds it. It never removes a service or an account that is not exactly the tooling's, nor a database component's account. Plan by default.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_deploy-remove), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_deploy-remove *)
---

# gcp_deploy-remove

For each component, in the order given, reads its service and its account again, then removes them in that order. The service `<project name>-<component>` is `absent` when it does not exist; `blocked` when it is not this tooling's (its name, its labels `aleogr-project`, `aleogr-environment` and `aleogr-component`, and its account `<project name>-<component>@<projectId>.iam.gserviceaccount.com` are all checked) or when it is not closed behind the login; otherwise `removable`, and it is removed with `gcloud run services delete`. A blocked service holds its component: nothing of it is removed, and the answer says what the owner looks at. The account is read by a filtered list (`gcloud iam service-accounts list`), never by its describe: `absent` when the list does not have it; `removable` when its access policy holds nothing but the CI account as its user (or nothing at all), it holds no role on the shared project and no other Cloud Run service of the project runs as it (`gcloud run services list`, read once, only then); `kept-database` when its service has the setting `DB_USER`, when it holds a role on the shared project, when `sharedProjectId` was given and the shared project's policy cannot be read, when its service is `absent` and `usersGone` does not name its component (its database user may still be on the shared instance), or, with `mode=apply`, when `sharedProjectId` was not given (the account stays until its database user is removed); `kept` for anything else, a list of the services that cannot be read included (it needs attention). The account is removed (`gcloud iam service-accounts delete`) only once its service is gone and only when `removable`. After each delete the service or the account is read again, and the read decides: `removed`, or `failed` when it is still there or could not be read. An account whose delete fails once its service is gone is said as left: it needs attention (the owner removes it, or leaves it: it costs nothing), and a later plan reads it again among the accounts left with no service. A read that fails holds its component, with nothing of it removed; the other components go on.

Per component the answer says the state of the service and of the account, the component's own word (`removable` with `mode=plan`, `removed`, `blocked`, `failed` or `unchanged`) and, for an account that stays, its sentence. The status is `would-remove`, `removed`, `blocked`, `failed` or `unchanged`. It waits for nothing. The answer holds the components and the services' names, and nothing else of what Google answers: no account's address, no member, no setting's value, never the shared project's id.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `sharedProjectId`, `usersGone` and `mode`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project id that holds the services: the project's own, of the environment (`aleogr-<environment>-<project name>-<random>`). |
| `project=<project name>` | The project's name: the services are `<project name>-<component>`. |
| `region=<region>` | The region of the services, such as `us-central1`. |
| `components=<name>[,<name>...]` | The components, at most five, separated by commas, none twice, each a component's name. |
| `ciAccount=<account>` | The CI account of the project, a service account of `projectId`: the one user an account removed may have. |
| `sharedProjectId=<id>` | The shared GCP project, when there is one: an account that holds a role on it is a database component's and stays. |
| `usersGone=<c,...>` | The components, among `components`, whose database user is gone from the shared instance: only for those may an account whose service is absent be removed (optional, may be empty). |
| `mode=plan\|apply` | `plan` (default) reports what would change and changes nothing; `apply` executes. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_deploy-remove <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_deploy-remove <arguments>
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
  "action": "deploy-remove",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

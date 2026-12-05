---
description: Google Cloud (GCP) environment remove. Use to delete the GCP project of a project's environment that was taken out of the declaration, with every service, account and image in it, only when a fixed list of reads finds nothing in it that this tooling did not make and no account of it still holds a role on the shared platform. It never deletes the shared project or a project in which it found one thing it does not recognise. Google keeps a deleted project for 30 days. Plan by default.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_environment-remove), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_environment-remove *)
---

# gcp_environment-remove

Checks the GCP project of an environment with a fixed list of reads, made again in both modes, and deletes it only when nothing in it is someone else's work. The reads, in this order, each finding with its own line and none stopping the others:

1. the project itself (`gcloud projects describe`): `absent` when it does not exist or is already being deleted (`DELETE_REQUESTED`), and nothing else is read; its labels `aleogr-project` and `aleogr-environment` must be the project and the environment;
2. its enabled APIs (`gcloud services list --enabled`): each must be in `services` or among those Google enables by itself;
3. its buckets (`gcloud storage buckets list`): none;
4. its Cloud Run services (`gcloud run services list`): each the tooling's, by its name, its three labels and its account;
5. its service accounts (`gcloud iam service-accounts list`): each `<project name>-<component>`, `<project name>-ci`, or one of Google's two default accounts of the project;
6. its image repositories (`gcloud artifacts repositories list --location=all`): none, or only `<project name>` in `region`;
7. its workload identity pools (`gcloud iam workload-identity-pools list`): none, or only `github`, and its providers none or only `github`;
8. the shared project's access policy (`gcloud projects get-iam-policy`): no account of the project holds a role there.

A read whose API is not enabled in the project (read 2 says so) is not made: nothing of that kind exists. A read that fails, or whose answer is not understood, ends the result `failed`, with nothing removed.

The state is `absent`; `blocked` when a read found something (`The GCP project holds the service <name>, which the tooling did not make.` and its like for an API, a bucket, an account, an image repository, a pool, a provider, a label): the project is not removed and needs attention; `kept` when nothing was found but an account of the project still holds a role on the shared platform (`The GCP project stays until the roles of its accounts on the shared platform are removed.`), or `sharedProjectId` was not given; otherwise `removable`. With `mode=apply`, only on `removable`, it runs `gcloud projects delete <projectId> --quiet`, then reads the project again: `removed` when it is being deleted, otherwise `failed`, with Google's first line when the delete was refused. On `removed` the answer says: `Google keeps the GCP project <id> for 30 days: gcloud projects undelete <id> brings it back in that time. An environment declared again gets a new GCP project.`

The status is `would-remove`, `removed`, `blocked`, `failed` or `unchanged` (absent, kept). The outputs are `projectId`, `state`, `findings` (each with its `kind` and `name`) and `sharedRoles`. It waits for nothing. Known limit: a BigQuery dataset, a Pub/Sub topic or a Datastore database made by hand in the project is not seen, and goes with it. The answer names the environment's own project id and what the check found in it: no account's address, no member, no label's value, never the shared project's id.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `sharedProjectId` and `mode`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project id of the environment: `aleogr-<environment>-<project name>-<random>`, and no id of another form. |
| `project=<project name>` | The project's name. |
| `environment=<dev\|hom\|prd>` | The environment that `projectId` names. |
| `region=<region>` | The region of the project's services and of its image repository, such as `us-central1`. |
| `services=<api>[,<api>...]` | The APIs the tooling enables in such a project, each ending with `.googleapis.com`. |
| `sharedProjectId=<id>` | The shared GCP project. Without it the project is never removed (`kept`). |
| `mode=plan\|apply` | `plan` (default) reports what would change and changes nothing; `apply` executes. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_environment-remove <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_environment-remove <arguments>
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
  "action": "environment-remove",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

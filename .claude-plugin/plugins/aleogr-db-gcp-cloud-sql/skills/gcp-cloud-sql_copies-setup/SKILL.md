---
description: Google Cloud SQL (gcp-cloud-sql) copies setup. Use to make the copies bucket of the shared project, where a database is copied before it is removed - uniform access, public access prevention, no soft delete, copies deleted at 30 days - and to let the instance's own service account write a copy in it and read it back. It never changes or removes a bucket it finds. Plan by default. No measurable cost.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" --read-only gcp-cloud-sql_copies-setup), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" --read-only gcp-cloud-sql_copies-setup *)
---

# gcp-cloud-sql_copies-setup

The copies bucket of the shared project, `gs://<shared project id>-aleogr-copies`, holds the copy of a project's database made right before the database is removed. This skill reads the instance's own service account (`gcloud sql instances describe`, which answers on a stopped instance too), the bucket (`gcloud storage buckets describe`), the shared project's buckets (`gcloud storage buckets list --project=<shared project id>`) and its access policy (`gcloud storage buckets get-iam-policy`), and says its state:

- `as declared`: the shared project's (among that project's buckets; a bucket name is global), uniform access, public access prevention `enforced`, the region given, the lifecycle rule of the plugin (`scripts/copies-lifecycle.json`: a copy is deleted after 30 days), no soft delete, no object versioning, no retention policy, and the instance's account holding `roles/storage.objectCreator` (it writes a copy) and `roles/storage.objectViewer` (it reads a copy back, to restore it) and nothing more. The four bindings Google gives every new bucket to the shared project's owners, editors and viewers (`roles/storage.legacy…`) are Google's, and accepted.
- `missing`: the bucket does not exist, or it is as declared but for one of the instance's two roles.
- `needs attention`: a bucket of another project (found, but not among the shared project's buckets), any setting different, or any other member, role or condition on its policy. Nothing is changed, and no copy is ever written to it.

With `mode=apply` it makes what is `missing`: the bucket (`gcloud storage buckets create ... --soft-delete-duration=0 --lifecycle-file=<the plugin's file>`), then each missing role (`gcloud storage buckets add-iam-policy-binding`); a role refused while the new bucket is not visible yet is tried again, at most 10 times with a wait of 30 seconds between tries. Then the bucket and its policy are read again, and that read decides: `updated`, or `failed`. On `as declared` it changes nothing (`unchanged`); on `needs attention` it changes nothing (`blocked`). The status is `would-update`, `updated`, `unchanged`, `blocked`, `pending` (the run's waits are spent) or `failed`.

The answer never holds the shared project's id, the bucket's name, an account or a member: the bucket is `the copies bucket of the shared project`. An empty bucket costs nothing measurable.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `mode`.

| Argument | Meaning |
|---|---|
| `sharedProjectId=<id>` | The GCP project of the shared platform, which holds the instance and the bucket. |
| `instance=<name>` | The Cloud SQL instance name (the shared platform uses `aleogr-shared`). |
| `region=<region>` | The instance's region, such as `us-central1`: the bucket is made there. |
| `mode=plan\|apply` | `plan` (default) reports and changes nothing; `apply` executes. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" gcp-cloud-sql_copies-setup <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" --read-only gcp-cloud-sql_copies-setup <arguments>
  ```

Run it in the foreground, with the Bash tool's `timeout` set to 600000 milliseconds, once: never in the background, and never a second time.

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is one sentence followed by the block below, and nothing else:

- When the command was the one for `mode=apply`, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql ended without an answer: it may have changed something before it stopped. Read the state (run this skill with mode=plan, or the plan of the orchestrator) before running it again.` In the block, `"mode": "apply"` takes the place of `"mode": "plan"` and `"notes": "the run may have changed something"` the place of `"notes": "nothing was run"`.
- When it was the `--read-only` command, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql could not be run: update the plugin aleogr-db-gcp-cloud-sql, then try again.` and the block is as it is below.

The block:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "db",
  "provider": "gcp-cloud-sql",
  "action": "copies-setup",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-db-gcp-cloud-sql, then try again" } ]
}
```

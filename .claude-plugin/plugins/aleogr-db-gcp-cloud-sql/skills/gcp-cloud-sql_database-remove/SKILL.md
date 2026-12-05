---
description: Google Cloud SQL (gcp-cloud-sql) database remove. Use to remove an aleogr project's database of one environment from the shared instance, after a copy of it is written to the copies bucket of the shared project (kept 30 days) and read back. The database is never removed without its copy. Plan by default. No measurable cost.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" --read-only gcp-cloud-sql_database-remove), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" --read-only gcp-cloud-sql_database-remove *)
---

# gcp-cloud-sql_database-remove

The database of a project and an environment is `<project>_<environment>` (the project's `-` written `_`), as gcp-cloud-sql_database-create makes it; `postgres` is never removed. This skill reads the shared instance (`gcloud sql instances describe` and its pending operations), then, only while it runs, its databases (`gcloud sql databases list`), then, unless the database is absent, the copies bucket of the shared project, judged as gcp-cloud-sql_copies-setup judges it. The database's state:

- `removable`: it exists, and the copies bucket is `as declared`.
- `absent`: it does not exist. Nothing is read or changed further (`unchanged`).
- `not-read`: the instance is not running, so its databases cannot be read: `unchanged` in a plan, `blocked` with `mode=apply`.

When the copies bucket is not `as declared`, nothing is copied or removed: the answer is `blocked`, with `The copies bucket of the shared project is not ready: run /aleogr:platform-plan, then /aleogr:platform-apply.`

With `mode=apply` and a `removable` database it copies the database (`gcloud sql export sql <instance> gs://<shared project id>-aleogr-copies/<database>/<UTC time>.sql.gz --database=<database>`), reads the copy back (`gcloud storage objects describe`, its size above zero), and only then removes the database (`gcloud sql databases delete ... --quiet`). A copy that fails or cannot be read back ends `failed`, and the database stays. The databases are then read again, which decides: `removed`, or `failed`. The answer names the copy, the day until which it is kept, and the two commands that bring the database back, with `<shared project id>` left for the owner. The status is `would-remove`, `removed`, `unchanged`, `blocked` or `failed`.

The answer never holds the shared project's id, the bucket's name or an account.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `mode`.

| Argument | Meaning |
|---|---|
| `sharedProjectId=<id>` | The GCP project of the shared platform, which holds the instance and the copies bucket. |
| `instance=<name>` | The Cloud SQL instance name (the shared platform uses `aleogr-shared`). |
| `project=<name>` | The aleogr project whose database is removed. |
| `environment=dev\|hom\|prd` | The environment of the database. |
| `mode=plan\|apply` | `plan` (default) reports and changes nothing; `apply` executes. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" gcp-cloud-sql_database-remove <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-db-gcp-cloud-sql" --read-only gcp-cloud-sql_database-remove <arguments>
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
  "action": "database-remove",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-db-gcp-cloud-sql, then try again" } ]
}
```

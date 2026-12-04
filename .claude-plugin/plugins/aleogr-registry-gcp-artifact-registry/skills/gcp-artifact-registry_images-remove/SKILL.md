---
description: Google Cloud Artifact Registry (gcp-artifact-registry) images remove. Use to remove from a project's image repository the images of components taken out of the project, each with every version and tag, or to list the images that are not a declared component's. Never the image of a declared component. Plan by default. No cost.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-registry-gcp-artifact-registry" --read-only gcp-artifact-registry_images-remove), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-registry-gcp-artifact-registry" --read-only gcp-artifact-registry_images-remove *)
---

# gcp-artifact-registry_images-remove

A component's image is the package `<component>` of the project's repository (id `<project>`, in `region`). This skill reads the repository's packages once (`gcloud artifacts packages list`); a repository that does not exist holds no image.

- With `components`: each one is `removable` (its image is there) or `absent`. With `mode=apply` it removes each `removable` image with every version and tag (`gcloud artifacts packages delete <component> ... --quiet`), then reads the packages again, which decides: `removed`, `absent` (gone though its delete failed) or `failed`. The status is `would-remove`, `removed`, `unchanged` or `failed`.
- With `list=yes` (and no `components`): `undeclaredPackages`, the images named as a component that no component of `declared` has, sorted, and `otherPackages`, the images whose name is not a component's, which this tooling never removes. Nothing is changed (`unchanged`).

A component named in `declared` is refused: a declared component's image is never removed.

## Arguments

Free text after the skill name, as `key=value` pairs.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project of the environment (`aleogr-<environment>-<project>-<random>`). |
| `project=<name>` | The aleogr project: its repository has this id. |
| `region=<region>` | The repository's region, such as `us-central1`. |
| `components=<c,...>` | The components whose image is removed, separated by commas. Required without `list=yes`. |
| `declared=<c,...>` | The declared components (optional, may be empty). |
| `list=yes` | List the images that are not a declared component's, instead of removing. |
| `mode=plan\|apply` | `plan` (default) reports and changes nothing; `apply` executes. |

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-registry-gcp-artifact-registry" gcp-artifact-registry_images-remove <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-registry-gcp-artifact-registry" --read-only gcp-artifact-registry_images-remove <arguments>
  ```

Run it in the foreground, with the Bash tool's `timeout` set to 600000 milliseconds, once: never in the background, and never a second time.

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is one sentence followed by the block below, and nothing else:

- When the command was the one for `mode=apply`, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-registry-gcp-artifact-registry ended without an answer: it may have changed something before it stopped. Read the state (run this skill with mode=plan, or the plan of the orchestrator) before running it again.` In the block, `"mode": "apply"` takes the place of `"mode": "plan"` and `"notes": "the run may have changed something"` the place of `"notes": "nothing was run"`.
- When it was the `--read-only` command, the sentence is `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr-registry-gcp-artifact-registry could not be run: update the plugin aleogr-registry-gcp-artifact-registry, then try again.` and the block is as it is below.

The block:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "registry",
  "provider": "gcp-artifact-registry",
  "action": "images-remove",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-registry-gcp-artifact-registry, then try again" } ]
}
```

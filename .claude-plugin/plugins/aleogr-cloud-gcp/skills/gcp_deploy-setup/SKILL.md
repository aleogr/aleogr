---
description: Google Cloud (GCP) deploy setup. Use to make each component of an aleogr project run, in the GCP project of an environment, as a Cloud Run service as declared - created with the placeholder image in one command that keeps it behind the login (IAP) and never public, with its own account, no instance always on and billing by request - and to let the CI account replace its image (roles on that service and that account only, never on the project) and the person running it get in. Sets the settings it is given, in their own command, last. Repairs an existing service that differs without ever changing its image. Idempotent; plan by default.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_deploy-setup), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_deploy-setup *)
---

# gcp_deploy-setup

Makes each component's Cloud Run service `<project>-<component>` exist as declared in one GCP project. A missing service is created with the placeholder image, behind the login from its first moment: one `gcloud run deploy` with `--no-allow-unauthenticated --iap`. An existing service that differs is repaired with only the settings that differ, and its image is never changed: replacing the image is CI's job. The CI account gets `roles/run.developer` on each service and `roles/iam.serviceAccountUser` on each service's account, never a role on the project, and the active `gcloud` account (the person running this) gets `roles/iap.httpsResourceAccessor` on each service, so that it can get in through the login; a refusal of that grant stops nothing (the component's settings are still set, and the result carries the item `access`). The settings (environment variables) given in `env` are set last, in their own command, without touching the image; a setting it was not given is never removed, changed or reported.

Before it makes anything, a security pass closes every existing service that is open (to anyone through its login, or to anyone through its access policy) or without the login. The one exception is a component declared public (`public`): its service may be exactly open (the login off, the invoker check off, the login's agent not bound, and no `allUsers` or `allAuthenticatedUsers` in its access policy), and anything in between is closed whole by the pass, with no confirmation. Such a service is opened by one command, `gcloud run services update <service> --no-iap --no-invoker-iam-check`, the last of its work, and only when `confirmPublic` names its component; without it nothing is opened and the answer ends with the question. On an open service the login's agent is not bound again and the person running it is not put on the allowed list. It passes `--no-iap` and `--no-invoker-iam-check` in that one command only, never passes `--allow-unauthenticated` or `--ingress`, never passes `--image` to an existing service, never adds `allUsers` or `allAuthenticatedUsers` to anything, never sets a minimum above 0, never deletes a service or an account, never removes or replaces a setting (no `--set-env-vars`, `--remove-env-vars`, `--clear-env-vars` or `--env-vars-file`), and never runs `set-iam-policy`. There is no fixed cost: with a minimum of 0 instances and billing by request, a service costs only while it answers requests.

## Arguments

Free text after the skill name, as `key=value` pairs. All are required except `mode`, `env`, `public`, `confirmPublic` and `closeOnly`.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | The GCP project of the project and environment (from `gcp_environment-describe`). |
| `project=<name>` | The aleogr project name. |
| `environment=<name>` | The environment: `dev`, `hom` or `prd`. |
| `region=<region>` | The region of the services, for example `us-central1`. |
| `components=<name>[,<name>…]` | The components, in the declaration's order; each runs as the service `<project>-<name>`. |
| `maxInstances=<n>` | The maximum number of instances of each service. |
| `cpu=<n>` | The CPU of each service. |
| `memory=<size>` | The memory of each service, such as `512Mi`. |
| `ciAccount=<e-mail>` | The CI account (`<project>-ci@<projectId>.iam.gserviceaccount.com`, from `gcp_ci-identity-setup`). |
| `placeholderImage=<image>` | The image a new service starts with, until CI deploys the component's own: Google's hello sample. |
| `mode=plan\|apply` | `plan` (default) reports and changes nothing; `apply` executes. |
| `env=<component>:<NAME>=<value>[;<component>:<NAME>=<value>…]` | Optional: settings (environment variables) a service must hold, each for one component, `;` between them. Given, each one is part of that service's "as declared" and is set when it is missing or holds another value. Without it, no setting is read, compared or set. It may be written in double quotes (`env="…"`); the quotes are not part of it. |
| `public=<component>[,<component>…]` | Optional: the components declared public, each one of `components`. It may be empty. Given, the result says for each service whether it is `open`, and lists `opened`, `closed` and `unconfirmed`. |
| `confirmPublic=<component>[,<component>…]` | Optional: the components of `public` whose opening is confirmed. Only a component named in both is opened. |
| `closeOnly=yes` | Optional: only the security pass runs, and the run ends. It needs only `projectId`, `project`, `environment`, `region` and `components` (and takes `public` and `mode`); no other argument is required or read. No service is created, and no setting, binding or person is changed. |

One run waits at most eight minutes in all (`sleep 30` at a time, run by the command itself, while a new service's account becomes usable): when that is spent before every new service is made, the run ends with an item that says to run it again with the same arguments and `mode=apply`, and the next run goes on from what exists.

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run one of these two commands with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

- When the arguments hold `mode=apply`, run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_deploy-setup <arguments>
  ```

- In every other case (no `mode`, `mode=plan`, or any other value of `mode`), run exactly:

  ```
  "${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only gcp_deploy-setup <arguments>
  ```

Run it in the foreground, with the Bash tool's `timeout` set to 600000 milliseconds, once: never in the background, and never a second time.

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

An argument given with its value in double quotes (`env="web:A=1;web:B=2"`) is one argument whose value is the text inside them: write it `'env=web:A=1;web:B=2'`, without the double quotes.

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
  "action": "deploy-setup",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr-cloud-gcp, then try again" } ]
}
```

---
description: aleogr project access. Use in a project's folder to let one person in, through the login of the organization, to the Cloud Run services of the project's components in each declared environment (person=<e-mail>), to take that person off those services' lists (person=<e-mail> remove=yes), or to see how many people each service lets in (list=yes). Reads the declaration `.aleogr/project.json`, finds the GCP project of each environment and invokes gcp_access-grant, or, with remove=yes, gcp_deploy-list then gcp_access-remove over the declared components and the tooling's services no longer declared. Grants only the role that passes the login, on each service, never on the project; never a group, a domain, a service account or everyone; removes only that one person's own binding of that role. No confirmation is needed: it costs nothing and one command undoes it.
---

# project-access

Lets one person in to the project's services. For each environment the declaration `.aleogr/project.json` (in the folder the skill runs in) declares, it finds the GCP project of that environment (`aleogr-cloud-gcp:gcp_environment-describe`) and invokes `aleogr-cloud-gcp:gcp_access-grant` with the declaration's components, which grants `user:<person>` the role that passes the login on each component's service, and never on the GCP project. With `list=yes` it only reads, and says how many people each service lets in. When a component is declared `public`, it first reads which services are open (`aleogr-cloud-gcp:gcp_deploy-setup` with `closeOnly=yes` in `mode=plan`, read only): a service that is open to the public, as declared, has no login to get through, so it is left out of the grant, in one line of the answer, and `list=yes` shows it as public. With `person=<e-mail> remove=yes` it invokes `aleogr-cloud-gcp:gcp_access-remove` instead, in `mode=apply`, with every declared component, the public ones included, and with each component that is no longer declared but whose service is still the tooling's (read first by `aleogr-cloud-gcp:gcp_deploy-list`, read only), so that a person stays on no service of a component taken out: where `user:<person>` has that role on a service, with no condition, that one binding is removed and the policy is read again; nothing else is ever removed, and the person who runs the command is refused (the project's apply would put them back).

No `confirm` is asked: letting a person through the login of a service costs nothing, exposes the service to that one person only, and is undone by one command, which the answer gives (`/aleogr:project-access person=<e-mail> remove=yes`, and `/aleogr:project-access person=<e-mail>` after a removal, the placeholder as written). Taking a person off asks none either: it can only close. The skill runs no `gh`, `git` or `gcloud` command itself, and it does not create a service: `/aleogr:project-apply confirm=yes` does.

## Arguments

Free text after the skill name, as `key=value` pairs. Exactly one of `person` and `list` is given; `remove=yes` goes with `person` only.

| Argument | Meaning |
|---|---|
| `person=<e-mail>` | The e-mail address of the one person to let in: a person's Google account. |
| `list=yes` | In place of `person`: only read, and say how many people, and who, each service lets in. |
| `remove=yes` | With `person`: take that person off the list of each service, in place of letting them in. |

`person` is the e-mail address of one person, only ever granted as the member `user:<person>`: never a group, a domain, a service account or everyone. The address must be a person's Google account: a group's address is not supported and would let nobody in.

With `list=yes` the run changes nothing: for each environment it finds the GCP project, and `gcp_access-grant` only reads each service's login policy and says how many people, and who, it lets in.

With `person=<e-mail> remove=yes` the answer says, for each environment, on which services the person was removed, on which they were not on the list, which services do not exist, and how many people each service still lets in. When the services of an environment could not be listed, the removal still runs over the declared components and the answer says `The services no longer declared of <environment> could not be listed: the person may still be on their list.` Only what this skill makes is removed: a person let in through a group, a domain or a role on the GCP project is not seen. `remove` with `list`, or `remove` other than `yes`, ends `failed` before any skill is invoked.

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr" project-access <arguments>
```

Run it in the foreground, with the Bash tool's `timeout` set to 600000 milliseconds, once: never in the background, and never a second time.

Write each argument inside single quotes, whatever it holds (`'person=name@example.com'`, `'list=yes'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

After the answer, never run and never offer a command that changes or removes something the answer tells of (a service that is open to the public, a mapping or a DNS record that is no longer declared, a person who is let in): what the answer gives for the owner is the owner's to run, in a terminal.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is the sentence `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr ended without an answer: it may have changed something before it stopped. Read the state (run /aleogr:project-access list=yes) before running it again.` followed by this block, and nothing else:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "orchestrator",
  "provider": "aleogr",
  "action": "project-access",
  "mode": "apply",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "the run may have changed something" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr, then try again" } ]
}
```

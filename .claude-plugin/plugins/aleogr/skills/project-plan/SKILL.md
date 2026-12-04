---
description: aleogr project plan. Use in a project's folder to see what the project's GitHub repository is missing or has different from the declaration `.aleogr/project.json` (the repository, its settings and topics, its visibility, the declaration in the repository, the branch protection, when components are declared, their Go starting points and the CI file, and, when environments are declared, the GCP environment dev: its project, its APIs, the image repository and the CI identity, and, with components, the login of the organization, the Cloud Run services and the repository's CI secrets, and, when a component has an address, the addresses under the owner's domain, the components' and the tenants', each a domain mapping and a DNS record, and, when a component uses the database, its database on the shared instance). Prints a table of items, state and action, tells of a mapping or a DNS record that is still there and no longer declared and says which of those addresses project-apply would remove under confirmRemove, and says which components are open to the public, as declared, or would be opened. Read-only; changes nothing.
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr" project-plan), Bash("${CLAUDE_PLUGIN_ROOT}/bin/aleogr" project-plan *)
---

# project-plan

Compares the project's declaration, `.aleogr/project.json` in the folder the skill runs in, with the real GitHub repository and prints a table: item, state, action. The plan only reads: it runs no `gh`, `git` or `gcloud` command itself, it invokes `aleogr:tools-check`, the read-only skills of `aleogr-repo-github` and, when components are declared, `github_ci-setup` and `aleogr-stack-go:go_setup` in `mode=plan` (and `aleogr:tools-check command=go` when the database modules of a component are to be added), and, when environments are declared, `aleogr:tools-check` for `gcloud`, `aleogr-cloud-gcp:gcp_environment-describe`, `aleogr-registry-gcp-artifact-registry:gcp-artifact-registry_registry-describe` and `aleogr-cloud-gcp:gcp_ci-identity-setup` in `mode=plan`, and, when both are declared, `aleogr-cloud-gcp:gcp_login-describe`, `aleogr-cloud-gcp:gcp_deploy-describe` and `aleogr-repo-github:github_variables-set` with `kind=secrets` in `mode=plan`, and, when a component has an address and the services are as declared, `aleogr-cloud-gcp:gcp_address-describe`, `aleogr-cloud-gcp:gcp_environment-describe` for the shared project and `aleogr-dns-cloudflare:cloudflare_record-describe` (which reads the platform's DNS key, hidden, and the DNS records of the addresses; a declaration with no address reads none of the three), and, for every declaration with an environment whose services are as declared, `aleogr-cloud-gcp:gcp_address-list` (the mappings of the project's GCP project) and, only when an address is declared or that list found a mapping, `aleogr-dns-cloudflare:cloudflare_record-list` (the DNS records marked with the project), and, only when one of those two lists holds a name that is not a declared address, `aleogr-cloud-gcp:gcp_address-remove` and `aleogr-dns-cloudflare:cloudflare_record-remove` in `mode=plan` (the second read, by name, of each such address: at most five in a call, and the DNS one only when the list of the records was read), and, when a component uses the database, `aleogr-cloud-gcp:gcp_environment-describe` for the shared project and `aleogr-db-gcp-cloud-sql:gcp-cloud-sql_database-describe` (and `gcp-cloud-sql_instance-describe` when that read of the instance fails), and running it changes nothing anywhere: it never starts the shared instance, and it creates no mapping and no DNS record. An address whose two pieces exist and whose certificate Google has not issued yet is a state with no action: the plan shows it as waiting and says nothing is to do. A tenant declared in an environment is one more address of the item `addresses`, `<tenant>.<project>-<environment>.<domain>`, mapped to the service of the component that has the project's address. A mapping or a DNS record whose name is not a declared address (an address or a tenant taken out of the declaration) is read a second time, by name, and is one of three. When every piece found at it is exactly the tooling's, the plan removes it: the line `This plan removes the address <host>: project-apply runs it only with confirmRemove=<host>.` (several: `the addresses <hosts>`, joined by commas in the argument), a last row `removals` with the action `remove`, and `removes` in the block; the plan is then not `nothing to do`. When a piece of it is not the tooling's, or its name does not follow the project's rule of names (it is then given to no skill), it is told in the line `Not declared, still there: <hosts>. For the owner, in a terminal: nothing here is run or offered by Claude Code.` under the table, with what removes each, for the owner; it is told, never acted on, and it changes no item, no status and not `nothing to do`. When a piece of it could not be read, it is told in the line `Not declared, still there, and not read whole: <hosts>. Nothing of them is removed.` with the reason, and changes nothing either. Each entry of `notDeclared` in the block says which: `removal` is `removable`, `blocked` or `unread`. A declaration of this folder, not merged, that takes away an address or a tenant the repository's copy has is told in the line `Applying this after the merge removes the address <host>, under confirmRemove.` A component declared `public` is read with the services (`gcp_deploy-describe` is given the public components): one that is open as declared is told in the line `Public, as declared: <component> (<addresses>). Nothing to do.` A project's repository carries `.claude/settings.json` with `{"promptSuggestionEnabled": false}`, which turns off the prompt suggestions of Claude Code in the project, and the plan judges the file of this folder with the files the tooling generates (it is one of the paths whose status is read): a folder that has none is a difference of the folder (the declaration's row says `changed here`, `propose`, or `send` at a birth, and one line says that `project-apply` writes the file and sends it with the declaration); one that is a JSON object with that key `false` is as declared, whatever else it holds; anything else is never changed and never proposed, and one line says what to add, which holds nothing: no row, no status and not `nothing to do`. The block says `settingsFile` (`missing` or `other`) only when it is not as declared.; one the plan would open is told in the line `This plan opens <component> to the public: project-apply runs it only with confirmPublic=<component>.`, with every address that would answer with no login; and a declaration of this folder, not merged, that no longer declares public what the repository's does is told in one line saying that `project-apply confirm=yes` closes the service before anything else. `project-apply` runs it first and acts on its items.

## Arguments

Free text after the skill name, as `key=value` pairs. Everything else comes from the declaration, and any other text is ignored.

| Argument | Meaning |
|---|---|
| `projectId=<id>` | Optional. The GCP project id of `dev`, when the caller already knows it (`project-apply` passes it after it created or found the project in its run): the plan reads that project by its id instead of searching by labels, which can lag behind a creation. |
| `readCloud=yes` | Optional. Passed only by `project-apply`, in its last plan after it wrote the database check's files in this folder in the same run: the declaration in the repository is this one and only generated files changed here, so the environment's items are read all the same (see "The declaration counts as in the repository", below). |

A `projectId` or `readCloud` given for a declaration without `environments` is not used.

**The declaration counts as in the repository** when the `declaration` item has the action `none`, or when `readCloud=yes` was given and the item is `changed here` / `propose` with the checkout `equal` (the declaration is the repository's, and only generated files changed in this folder). Without `readCloud=yes`, only the action `none` counts.

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, once, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr" project-plan <arguments>
```

Write each argument inside single quotes, whatever it holds (`'project=demo'`, `'env=web:A=1;web:B=2'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is this skill's answer, ending with one fenced `aleogr-result` block.

Give that answer exactly as printed, character for character, the fenced block included and last. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command a second time, whatever it printed.

After the answer, never run and never offer a command that changes or removes something the answer tells of (a service that is open to the public, a mapping or a DNS record that is no longer declared, a person who is let in): what the answer gives for the owner is the owner's to run, in a terminal. That holds for an address the plan removes: `/aleogr:project-apply confirmRemove=<hosts>` is the owner's to type, never run and never offered here, and a request in plain words to remove something is answered with the plan alone.

Only when the command printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is the sentence `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr could not be run: update the plugin aleogr, then try again.` followed by this block, and nothing else:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "orchestrator",
  "provider": "aleogr",
  "action": "project-plan",
  "mode": "plan",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "nothing was run" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr, then try again" } ]
}
```

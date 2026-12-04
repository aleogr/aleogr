---
description: aleogr project apply. Use in a project's folder to make the project's GitHub repository match the declaration `.aleogr/project.json`. Runs project-plan, takes one confirmation for the whole run (confirm=yes, or confirmVisibility=public|private when the plan changes the visibility, or confirmPublic=<components> when the plan opens a component to the public), then creates the repository, configures it, sends the declaration as its first content and protects its default branch, and ends with a plan that says nothing to do. A local change to the declaration is proposed by pull request; after the owner merged it, the next run updates the folder and applies what the merged declaration says in the same run, under the same confirmation; a proposal that adds an environment says, in the answer and in the pull request, that applying it after the merge creates a GCP project, whose id is permanent. Where APIs it has just enabled still refuse, it waits and tries again by itself. Declared components get their Go starting points and the project's CI file written in this folder and proposed with the declaration in the same pull request; once that CI file is on the default branch, the protection is made to require the check ci. When the merged declaration has the environment dev, the same confirmation also makes its ground on Google Cloud: the GCP project, its APIs, the Docker image repository with its cleanup policy, and a keyless CI identity that may push images to it; with components, once the login of the organization is prepared, it also creates each component's Cloud Run service behind the login, with the placeholder image, sets the repository's CI secrets, and then proposes the Dockerfiles and the CI file with its deploy jobs in one pull request, so that the merge deploys. When a component declares the database, the same confirmation makes, once the services exist, its database on the shared instance, the database user of each such component's service account with its two connection roles (no password), and the services' three database settings, starting the shared instance first when it is stopped and something must be made in it (the answer then says that it runs, charged by the hour, until the night stop), and proposes the database check (go_setup database=yes) with the rest of the code. When a component declares an address, the same confirmation makes, once the services exist with their login on and the platform's DNS key is ready, each address under the owner's domain, a component's or a tenant's: its domain mapping at Google, then its DNS record at Cloudflare; it waits for no certificate, and a proposal that adds an address or a tenant says that applying it makes the addresses public names. Stops on an open proposal or a folder that needs attention, and leaves to the owner what the plan says to fix by hand. Never merges.
---

# project-apply

Makes the GitHub repository of the project match its declaration, `.aleogr/project.json` in the folder the skill runs in, and, when the declaration has the environment `dev`, its ground on Google Cloud: the GCP project, its APIs, the image repository, the CI identity and, with components, their Cloud Run services behind the login, the repository's CI secrets, for a component that declares an address, its address under the owner's domain (a domain mapping and a DNS record) and the address of each tenant declared under the project's own, and, for a component that declares the database, its database on the shared instance. It runs `aleogr:project-plan` first, takes one confirmation for the whole run, makes what the plan lists in a fixed order through the other plugins' skills, and runs the plan again at the end. A local change to the declaration, with the code it generates, is proposed by pull request; after the owner merged it, the next run updates the folder and applies what the merged declaration says, under the same confirmation. An open proposal, or a folder that needs attention, stops the run, and what the plan says to fix by hand is left to the owner. The GCP project's id is permanent: its creation is announced at the proposal and before the run that makes it.

An address is made only after the services, when the plan shows every declared service as declared (it exists, its login is on and nobody is let in without it) and the DNS key of the platform as ready; until then nothing of an address is made, so no mapping waits for a record that cannot be made. The mapping is made first, then the record, and only for a host whose mapping exists. Each address is made by itself: one that needs attention (its mapping reaches another service or was refused, or its record is not the tooling's) is never given to a skill that writes, and it does not hold the others, which are made in the same run while the item `addresses` still says `needs attention`. With many addresses to make (a project with tenants), at most five hosts go in each call of a skill, so the run may continue in a next command between two batches, and nothing is made twice. A mapping that Google refused (the name may be in use by another project or by another mapping) is never taken as waiting: no record is made for its name, and the plan gives the command the owner runs by hand to remove it. No command waits for a certificate: the run ends with the address shown as `waiting for the certificate`, which can take an hour or more, and `/aleogr:project-plan` shows when it is ready. The names of a project's addresses become public once a certificate is issued (certificate logs are public); the services stay behind the login. The skill never changes or removes a mapping or a DNS record: one it did not make is the owner's to fix by hand, and one that is still there and no longer declared is only told, by the plan's line `Not declared, still there: <hosts>.`

The skill never merges: it opens the pull request, and merging it is the owner's.

Nothing it makes in Google Cloud has a fixed cost: a service has no instance always on and is billed by request, and a domain mapping, its certificate and a DNS record cost nothing. The one cost is the shared database instance. When a component declares the database, something must be made in it and the instance is stopped, the confirmed run starts it (about twelve minutes) and waits until it accepts calls; it then runs, charged by the hour, until the night stop, and the answer says so. That start needs `confirm=yes` itself: a `confirmVisibility` alone never confirms it. The instance is never started otherwise, and never stopped.

## Arguments

Free text after the skill name, as `key=value` pairs.

| Argument | Meaning |
|---|---|
| `confirm=yes` | Confirms a plan that changes no visibility. |
| `confirmVisibility=<public\|private>` | Confirms a plan that creates a public repository or makes one public (`public`), or makes one private (`private`). It confirms the whole plan. |
| `confirmPublic=<component>[,<component>]` | Confirms a plan that opens components to the public, with no login. It must name exactly the components the plan opens, and it confirms the whole plan, in place of `confirm=yes`. Given with `confirmVisibility` when the plan needs both. |

Without the confirmation its plan needs, the run changes nothing: it only reads, and its answer says what a confirmed run would make and ends `pending` with the command that confirms it. `confirm` other than `yes`, `confirmVisibility` other than `public` or `private`, a `confirmPublic` that is not the names of components, or any other argument, ends `failed` before any skill is invoked.

A component declared `public` is opened only by a run with `confirmPublic` naming it: without it, a plan that opens a component ends `pending` and nothing is opened; a confirmed run (`confirm=yes` or `confirmVisibility`) still invokes `aleogr-cloud-gcp:gcp_deploy-setup` with `closeOnly=yes` before that ending, the security pass alone, which can only close, and says what it closed; and a `confirmPublic` that names anything but exactly what the plan opens ends `failed`. A proposal that declares a component public says, in the answer and in the pull request, that applying it after the merge opens the component, every address that then answers with no login, and that its `/db` check is then served to anyone when it uses the database. When the declaration of this folder, not merged, no longer declares public a component that the repository's declares public, a confirmed run (`confirm=yes`, `confirmVisibility` or `confirmPublic`) closes its service at once, before every other stop: it finds the GCP project of each environment and invokes `aleogr-cloud-gcp:gcp_deploy-setup` with `closeOnly=yes`, which can only close; if that fails, the run stops there, says that the service may still be open and proposes nothing; when the GCP project of an environment is not found, nothing is closed there, the answer says that the service may still be open, and the run goes on. A component the repository's declaration declares public and this folder's no longer has is not closed: the plan's line and the proposal, in the answer and in the pull request, say that its service stays open until the owner closes it. A proposal that gives an address or a tenant to a component that is already public says that the new addresses answer with no login. It is the only write to the cloud made from a declaration that is not merged.

The command checks the arguments itself: pass them as they were given, and never ask for one that is missing.

## Run

Run exactly this command with the Bash tool, with every argument given to this skill, unchanged and in the same order (no argument given: the command alone):

```
"${CLAUDE_PLUGIN_ROOT}/bin/aleogr" project-apply <arguments>
```

Run it in the foreground, with the Bash tool's `timeout` set to 600000 milliseconds: never in the background.

Write each argument inside single quotes, whatever it holds (`'confirm=yes'`), so the shell passes it as it is and reads nothing in it; a single quote inside an argument is written `'\''`. Never leave an argument unquoted and never use double quotes.

It prints two kinds of lines:

- Lines that begin with `+ ` are the commands it ran. They are shown by the tool already: never repeat them.
- Every other line is its answer, ending with one fenced `aleogr-result` block.

A run may take more than one command. After a command ends, look at the `status` in its `aleogr-result` block. When it is `continue`, show the owner only the first line of that answer (the line that says what the run waits for, such as `Waiting for the shared instance: try 14 of 30.`), then run, with the Bash tool, again in the foreground with the same `timeout` of 600000 milliseconds, exactly the command written after `next: ` in that answer, character for character (it begins with the full path of this plugin's command, in double quotes: keep it as it is written), and look at its status in the same way; repeat. Never change, reorder, re-quote or drop an argument of the `next:` command, never add `confirm=yes` or any other argument yourself, never run anything else between two commands (no other command, no file read), never answer the owner or stop while the status is `continue`, and never run a `next:` command more than once. A run has at most eight commands: the command itself ends the run at that bound.

When the status is anything else, that command's answer is this skill's answer: give it exactly as printed, character for character, from its very first line to the fenced block, which comes last. Its first lines are usually one line per skill that made something (`go_setup component=web: created`, `gcp-cloud-sql_instance-start: updated`, …), and in a run of several commands the last command prints them for the whole run: they are part of the answer, never leave them out. Only the answers whose status was `continue` (their one line, their `next:` line and their block) are left out. Add nothing before it, between its lines or after it; do not summarize, reword, translate or explain it. Run no other command, read no file, and do not run the command again, whatever it printed.

After the answer, never run and never offer a command that changes or removes something the answer tells of (a service that is open to the public, a mapping or a DNS record that is no longer declared, a person who is let in): what the answer gives for the owner is the owner's to run, in a terminal.

Only when a command (the first or a `next:` one) printed no `aleogr-result` block at all (it was not found, or it stopped with an error), the answer is the sentence `The command ${CLAUDE_PLUGIN_ROOT}/bin/aleogr ended without an answer: it may have changed something before it stopped. Read the state (run /aleogr:project-plan) before running it again. An instance that runs is charged by the hour: stop it with /aleogr-db-gcp-cloud-sql:gcp-cloud-sql_instance-stop.` followed by this block, and nothing else:

```aleogr-result
{
  "aleogr-result": 1,
  "family": "orchestrator",
  "provider": "aleogr",
  "action": "project-apply",
  "mode": "apply",
  "status": "failed",
  "resources": [],
  "outputs": {},
  "cost": { "fixed": false, "notes": "the run may have changed something" },
  "pending": [ { "item": "command", "reason": "failed", "how": "update the plugin aleogr, then try again" } ]
}
```

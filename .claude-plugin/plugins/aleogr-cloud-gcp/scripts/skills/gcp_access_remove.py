"""gcp_access-remove: takes one person off the list of who gets in, through the login
(IAP), to the Cloud Run service of each component (mode=apply), or says where a run
would (mode=plan, the default). It only closes: nothing is ever granted here.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_access_remove.py) and its scenarios (access-remove-*). The reads,
the role and the meaning of a login policy are gcp_access-grant's (its module is loaded
for them).

1. `person` is one person's e-mail address, by the rule of gcp_access-grant. The active
   gcloud account is read first (`gcloud config get-value account`): when `person` is
   that account, in any case of letters, the run is refused before any policy is read
   (the project's apply puts the running account on each service's list again, so the
   removal would not last); when the account cannot be read, the run fails, since the
   two cannot be told apart.
2. Every service is read, each alone. A component whose service does not exist is left
   out and named (`missing`): it is never a failure. Any other failed read ends the run
   `failed` before anything is changed.
3. Each existing service's login policy is read. The person is on its list when an
   unconditional binding of `roles/iap.httpsResourceAccessor` names `user:<person>`,
   in any case of letters: only that binding, the one gcp_access-grant makes, is
   removed. A conditional binding that names the person is said and left; a person let
   in through a group, a domain or a role on the GCP project is not seen.
4. The one write, `gcloud iap web remove-iam-policy-binding ... --member=user:<person>
   --role=roles/iap.httpsResourceAccessor --condition=None --quiet`, never with `--all`
   (`--condition=None` so gcloud asks nothing on a policy that holds a conditional
   binding: only the unconditional binding is removed), runs only with
   mode=apply, through ctx.write, after the command passed this skill's allowlist of
   writes (checked in both modes). The member is written as the policy spells it. Each
   service by itself: one that fails does not hold the others, since a removal only
   closes. After each removal the policy is read again, and the read decides: `removed`
   only when the removal ended well and the person is no longer on the list.

The block holds no e-mail: components, and how many people each service still lets in,
counted as `list=yes` of gcp_access-grant counts them."""

import importlib.util
import os
import sys

import aleogr_common as common  # noqa: E402  (scripts/ is on sys.path)

sys.dont_write_bytecode = True

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "access-remove"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply removes, through ctx.write only

SKILL = "gcp_access-remove"
COST = {"fixed": False, "notes": "taking a person off the login has no cost"}
COST_LINE = "There is no cost: taking a person off the login costs nothing."


def _sibling(name):
    """The module `name` of this plugin, loaded from its file under a name of its own
    (it works under the plugin's command and under the unit tests alike)."""
    key = "aleogr_cloud_%s" % name
    if key not in sys.modules:
        path = os.path.join(os.path.dirname(os.path.abspath(__file__)), name + ".py")
        spec = importlib.util.spec_from_file_location(key, path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[key] = module
        spec.loader.exec_module(module)
    return sys.modules[key]


G = _sibling("gcp_access_grant")
ACCESSOR = G.ACCESSOR

PERSON_MISSING = "person is missing."
NO_LIST = ("list is not an argument of gcp_access-remove: gcp_access-grant with list=yes "
           "says who each service lets in.")
ACCOUNT_UNREADABLE = ("The active gcloud account could not be read, so it cannot be told "
                      "from the person to remove; nothing was changed. Run gcloud auth "
                      "login, then run this again.")
SELF_REFUSED = ("person is the account that runs this command: the project's apply puts the "
                "running account on the list of each service again, so the removal would "
                "not last. Nothing was changed.")
SERVICE_MISSING = ("The service of the component %s (%s) does not exist in %s: there is "
                   "nothing to remove there.")
READ_FAILED = G.READ_FAILED
UNUSABLE = G.UNUSABLE
REMOVE_FAILED = ("The person could not be removed from the service %s. Check that the active "
                 "gcloud account may change who gets in to the project's services.")
NOT_CONFIRMED = ("The removal on the service %s could not be confirmed: its access could not "
                 "be read back.")
STILL_THERE = ("The removal on the service %s ran, but the person is still on its list when "
               "it is read back.")
WOULD_LINE = "%s would be removed from the service %s."
REMOVED_LINE = "%s was removed from the service %s by this run."
ABSENT_LINE = "%s is not on the list of the service %s."
GONE_LINE = ("%s is not on the list of the service %s any more, though the removal of this "
             "run did not end well.")
CONDITIONAL_LINE = ("A conditional binding of the service %s also names the person: it is "
                    "not removed here.")
PEOPLE_LINE = "The service %s lets in %d %s."
PEOPLE_AFTER_LINE = "The service %s still lets in %d %s."
SEEN_LINE = ("Only what gcp_access-grant makes is removed: a person let in through a group, "
             "a domain or a role on the GCP project is not seen here.")
UNDO_LINE = ("To let the person in again, run gcp_access-grant with the same arguments and "
             "mode=apply.")
REASON_REFUSED = "The removal was refused."
REASON_UNREAD = "The access could not be read back after the removal."
REASON_STILL = "The person was still on the list when the access was read back."


def _outputs(removed=(), absent=(), missing=(), failed=(), people=None):
    return {"removed": list(removed), "absent": list(absent), "missing": list(missing),
            "failed": list(failed), "people": people}


def validate(args):
    """(problems, components): one sentence per argument missing or rule broken, by the
    rules of gcp_access-grant; `person` is required and `list` is not an argument."""
    asked = dict((k, v) for k, v in args.items() if k != "list")
    problems, components = G.validate(asked)
    problems = [PERSON_MISSING if p.startswith("person is missing") else p for p in problems]
    if "list" in args:
        problems.append(NO_LIST)
    return problems, components


def remove_command(service, args, member):
    """The one write: `member` (`user:<person>`, as the policy spells it) off the role
    that passes the login, on one service: the unconditional binding only
    (`--condition=None`, as the grant writes its add). Never `--all`."""
    return ["gcloud", "iap", "web", "remove-iam-policy-binding", "--resource-type=cloud-run",
            "--service=%s" % service, "--region=%s" % args["region"],
            "--project=%s" % args["projectId"], "--member=%s" % member,
            "--role=%s" % ACCESSOR, "--condition=None", "--quiet"]


def spellings(access, member):
    """`member` as the unconditional bindings of the role spell it (the same address in
    any case of letters), each once, in the policy's order."""
    low = member.lower()
    return [m for m in access.members if m.lower() == low]


def pending_how(name, args):
    return ("/aleogr-cloud-gcp:gcp_access-remove projectId=%s project=%s region=%s "
            "components=%s person=<e-mail> mode=apply"
            % (args["projectId"], args["project"], args["region"], name))


def _people_word(n):
    return "person" if n == 1 else "people"


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE

    def failed(lines, outputs=None, pending=(), resources=()):
        return ctx.failed(lines, outputs or _outputs(), pending=pending, cost=dict(COST),
                          mode=shown_mode, resources=resources)

    problems, components = validate(args)
    if problems:
        return failed(problems)
    project_id, region, person = args["projectId"], args["region"], args["person"]
    services = [(name, "%s-%s" % (args["project"], name)) for name in components]
    member = "user:%s" % person

    # Step 1: the account that runs this, before anything of a policy is read.
    c = ctx.read(["gcloud", "config", "get-value", "account"])
    account = c.out.strip() if c.ok else ""
    if not account:
        return failed(ACCOUNT_UNREADABLE)
    if account.lower() == person.lower():
        return failed(SELF_REFUSED)

    # Step 2: every service, each alone; a missing one is left out and named.
    existing, missing, missing_lines = [], [], []
    for name, service in services:
        c = ctx.read(["gcloud", "run", "services", "describe", service,
                      "--project=%s" % project_id, "--region=%s" % region,
                      "--format=value(metadata.name)"])
        if c.ok:
            existing.append((name, service))
            continue
        if ("Cannot find service" in c.text or "NOT_FOUND" in c.text
                or "could not be found" in c.text):
            missing.append(name)
            missing_lines.append(SERVICE_MISSING % (name, service, region))
            continue
        return failed(READ_FAILED % (service, project_id))
    resources = [{"type": "run-service", "id": "%s/%s/%s" % (project_id, region, service),
                  "name": service} for _, service in existing]

    # A removal that no write of this skill would take ends the run here, in both modes.
    if any(common.write_refusal(ctx.skill, remove_command(service, args, member),
                                root=ctx.root) for _, service in existing):
        return failed(UNUSABLE)

    # Step 3: each login policy, each alone.
    access = {}
    for name, service in existing:
        policy = G.read_login_policy(ctx, service, args)
        if policy is None:
            return failed(READ_FAILED % (service, project_id))
        access[name] = G.Access(policy, member)
    to_remove = [(name, service, spellings(access[name], member))
                 for name, service in existing if access[name].has]
    if any(common.write_refusal(ctx.skill, remove_command(service, args, m), root=ctx.root)
           for _, service, members in to_remove for m in members):
        return failed(UNUSABLE)
    absent = [name for name, _ in existing if not access[name].has]

    def conditional_lines():
        return [CONDITIONAL_LINE % service for name, service in existing
                if any(m.lower() == member.lower()
                       for m, _title in access[name].conditional_members)]

    def people():
        return dict((name, access[name].people if access[name] is not None else None)
                    for name, _ in existing)

    if mode != "apply":
        lines = list(missing_lines)
        if to_remove:
            lines.append(COST_LINE)
        for name, service in existing:
            lines.append((WOULD_LINE if access[name].has else ABSENT_LINE)
                         % (person, service))
        lines.extend(conditional_lines())
        for name, service in existing:
            n = access[name].people
            lines.append(PEOPLE_LINE % (service, n, _people_word(n)))
        lines.extend(["This plan changed nothing.", SEEN_LINE])
        return ctx.result("would-update" if to_remove else "unchanged",
                          _outputs([n for n, _s, _m in to_remove], absent, missing, [],
                                   people()),
                          resources=resources, cost=dict(COST), lines=lines)

    # Step 4: the removals, each service by itself; then its policy, read again.
    removed, not_removed, pending, events = [], [], [], {}
    for name, service, members in to_remove:
        done = all(ctx.write(remove_command(service, args, m)).ok for m in members)
        policy = G.read_login_policy(ctx, service, args)
        if policy is None:
            access[name] = None
            events[name], reason = NOT_CONFIRMED % service, REASON_UNREAD
        else:
            access[name] = G.Access(policy, member)
            if not access[name].has:
                if done:
                    removed.append(name)
                else:
                    # The removal did not end well and the person is gone all the same.
                    absent.append(name)
                    events[name] = GONE_LINE % (person, service)
                continue
            if done:
                events[name], reason = STILL_THERE % service, REASON_STILL
            else:
                events[name], reason = REMOVE_FAILED % service, REASON_REFUSED
        not_removed.append(name)
        pending.append({"item": "%s: access" % name, "reason": reason,
                        "how": pending_how(name, args)})

    lines = list(missing_lines)
    if to_remove:
        lines.append(COST_LINE)
    for name, service in existing:
        if name in removed:
            lines.append(REMOVED_LINE % (person, service))
        elif name in events:
            lines.append(events[name])
        else:
            lines.append(ABSENT_LINE % (person, service))
    existing_read = [(name, service) for name, service in existing
                     if access[name] is not None]
    lines.extend(CONDITIONAL_LINE % service for name, service in existing_read
                 if any(m.lower() == member.lower()
                        for m, _title in access[name].conditional_members))
    for name, service in existing_read:
        n = access[name].people
        lines.append(PEOPLE_AFTER_LINE % (service, n, _people_word(n)))
    if not to_remove:
        lines.append("This run changed nothing.")
    lines.append(SEEN_LINE)
    if removed:
        lines.append(UNDO_LINE)
    outputs = _outputs(removed, absent, missing, not_removed, people())
    if not_removed:
        return failed(lines, outputs, pending=pending, resources=resources)
    return ctx.result("updated" if removed else "unchanged", outputs, resources=resources,
                      cost=dict(COST), lines=lines)

"""gcp_address-remove: remove the domain mapping of each address of a project whose
mapping reaches a service of that project (mode=apply), or say what a run would remove
(mode=plan, the default). It never changes a mapping, and never removes one that
reaches another service or that Google refused.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_address_remove.py) and its scenarios (address-remove-*).

1. Every host is an address of the project given, by the rule of names of
   gcp_address-setup: one label under `domain` that begins with `<project>-`, or a
   tenant's name before the project's own address of the environment of `projectId`;
   and `projectId` is the GCP project of an environment of that project
   (`aleogr-<environment>-<project>-<random>`). At most five hosts a call. Anything else
   is refused before any command runs.
2. Every host is read first, with the read of gcp_address-describe (`gcloud beta run
   domain-mappings describe`), in the argument's order. A read that fails, or whose
   answer is not a mapping of that host, ends the run `failed` before anything is
   removed.
3. Per host: `absent` (no mapping of that name in the region); `removable` (its
   service is `<project>-<component>` for a name by the rule of component names,
   whatever the state of its certificate); `blocked` otherwise: `other-service` (the
   mapping reaches a service of another name: it may be someone's, made by hand) or
   `refused` (Google marked the mapping as failed, the condition `Ready` `False`: the
   name may be in use elsewhere, and the owner looks at it). A `blocked` host is never
   touched and holds no other host.
4. The one write, `gcloud beta run domain-mappings delete ... --quiet`, runs only with
   mode=apply, only for a `removable` host, through ctx.write, after the command passed
   this skill's allowlist of writes (checked in both modes). After each delete,
   whatever gcloud answered, the host is read again and the read decides: `removed`
   when the delete exited 0 and no mapping is read; `failed` when a mapping is still
   read or the host could not be read. `deleteRan` names the hosts whose delete exited
   0, whatever was read after.

Nothing waits. The answer and the block hold the hosts of the arguments, and of what
gcloud answered only the name of a service that is the project's by the rule above:
never its error text, another service's name, a condition's message or the record
Google asks for."""

import importlib.util
import json
import os
import re
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "address-remove"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply removes the mappings, through ctx.write only

SKILL = "gcp_address-remove"
COST = {"fixed": False, "notes": "removing a domain mapping has no charge"}
REQUIRED = ("projectId", "region", "project", "domain", "hosts")
MAX_HOSTS = 5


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


D = _sibling("gcp_address_describe")

# A component's name, by the rule of component names. Matched in full.
_COMPONENT = re.compile(r"[a-z](?:[a-z0-9-]{0,18}[a-z0-9])?")

ABSENT, REMOVABLE, REMOVED, BLOCKED, FAILED = ("absent", "removable", "removed", "blocked",
                                               "failed")
STATES = (ABSENT, REMOVABLE, REMOVED, BLOCKED, FAILED)
# Why a host is `blocked`.
OTHER_SERVICE = "other-service"
REFUSED = "refused"

HOSTS_FORM = "hosts must be host names separated by , with no empty name."
TOO_MANY = "hosts has more than %d hosts: at most %d in one call." % (MAX_HOSTS, MAX_HOSTS)
HOST_FORM = ("host %d is not an address this tooling maps: lowercase letters, digits and "
             "hyphens, at least three labels, starting with a letter.")
HOST_DOMAIN = "host %d is not one label under %s, such as %s-dev.%s."
HOST_PROJECT = "host %d does not begin with %s-, the name of the project."
HOST_TENANT = ("host %d has two labels under %s and its second label is not the project's "
               "own address, %s.")
PROJECT_ID_FORM = ("projectId is not the GCP project of an environment of the project %s "
                   "(aleogr-<environment>-%s-<random>).")
UNUSABLE = ("The mapping of the address %s cannot be removed with these arguments: the "
            "delete command is not one this skill may run.")
READ_FAILED = ("The mapping of the address %s could not be read in %s; nothing was changed. "
               "Check that the Cloud Run API is enabled there and that the active gcloud "
               "account is signed in and may read its domain mappings.")
BETA_MISSING = ("The beta commands of gcloud are not installed on this machine, and the "
                "domain mappings are read and removed with them; nothing was changed. Run "
                "gcloud components install beta, then run this again.")
ABSENT_LINE = D.MISSING_LINE
WOULD_LINE = ("A run with mode=apply would remove the mapping of the address %s to the "
              "service %s.")
REMOVED_LINE = "Removed the mapping of the address %s to the service %s."
OTHER_LINE = ("The address %s is mapped to a service that is not one of the project %s. Its "
              "mapping is not removed: this tooling removes only a mapping to a service it "
              "names for the project.")
REFUSED_NOTE = "This tooling does not remove a mapping Google refused; nothing was changed for it."
GONE_LINE = ("The address %s has no mapping any more, though the delete of this run did not "
             "end well: it was read again and has none.")
DELETE_FAILED = ("The mapping of the address %s could not be removed, and it is still "
                 "there. Check that the active gcloud account may delete domain mappings "
                 "in %s.")
STILL_THERE = ("The delete of the mapping of the address %s ended well, but the mapping is "
               "still read. A plan shows whether it is gone.")
NOT_CONFIRMED = ("The delete of the mapping of the address %s ran, but the address could "
                 "not be read again. A plan shows whether the mapping is gone.")
AGAIN = "then run gcp_address-remove again with the same arguments"
HOW_OTHER = ("look at the mapping of %s in the Cloud Run page of %s; if it is not wanted, "
             "remove it by hand (%s)")
HOW_FAILED = ("read the state (gcp_address-remove with the same arguments and mode=plan), "
              "fix what the answer names, " + AGAIN)


def split_hosts(raw):
    return raw.split(",")


def validate(args):
    """(problems, hosts): the sentences of every rule broken, one per line."""
    problems = []
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    project_id = args.get("projectId") or ""
    region = args.get("region") or ""
    project = args.get("project") or ""
    domain = args.get("domain") or ""
    names_ok = bool(project and domain)
    ids_ok = bool(project_id and region)
    if project and not D._PROJECT.fullmatch(project):
        problems.append(D.PROJECT_FORM)
        names_ok = False
    if domain and (len(domain) > D._DOMAIN_MAX or not D._DOMAIN.fullmatch(domain)):
        problems.append(D.DOMAIN_FORM)
        names_ok = False
    if project_id and not D._PROJECT_ID.fullmatch(project_id):
        problems.append("projectId is not a GCP project id.")
        ids_ok = False
    if region and not D._REGION.fullmatch(region):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
        ids_ok = False
    environment = None
    if ids_ok and names_ok:
        environment = common.environment_of(project_id, project)
        if environment is None:
            problems.append(PROJECT_ID_FORM % (project, project))
            ids_ok = False
    hosts = []
    if args.get("hosts"):
        names = split_hosts(args["hosts"])
        if any(name == "" for name in names):
            problems.append(HOSTS_FORM)
        elif len(names) > MAX_HOSTS:
            problems.append(TOO_MANY)
        else:
            for n, host in enumerate(names, 1):
                if not D._HOST.fullmatch(host):
                    problems.append(HOST_FORM % n)
                elif host in hosts:
                    if D.HOST_TWICE % host not in problems:
                        problems.append(D.HOST_TWICE % host)
                else:
                    hosts.append(host)
                    if not names_ok:
                        continue
                    wrong = common.address_problem(host, project, domain, environment)
                    if wrong == "domain":
                        problems.append(HOST_DOMAIN % (n, domain, project, domain))
                    elif wrong == "project":
                        problems.append(HOST_PROJECT % (n, project))
                    elif wrong == "tenant":
                        problems.append(HOST_TENANT % (
                            n, domain, common.own_addresses_text(project, environment)))
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        problems.append("mode must be plan or apply.")
    if not problems:
        for n, host in enumerate(hosts, 1):
            if common.read_refusal(D.describe_command(project_id, region, host)):
                problems.append(D.UNUSABLE % n)
    return problems, hosts


def delete_command(project_id, region, host):
    """The one write: the delete of the mapping of one host, asking nothing."""
    return ["gcloud", "beta", "run", "domain-mappings", "delete", "--domain=%s" % host,
            "--region=%s" % region, "--project=%s" % project_id, "--quiet"]


def own_service(service, project):
    """Whether `service` is a name the tooling gives a service of `project`:
    `<project>-<component>`, the component by the rule of component names."""
    if not isinstance(service, str) or not D._SERVICE.fullmatch(service):
        return False
    if not service.startswith(project + "-"):
        return False
    return _COMPONENT.fullmatch(service[len(project) + 1:]) is not None


def read_mapping(ctx, project_id, region, host, project):
    """(state, more) of the mapping of `host`: (ABSENT, None); (REMOVABLE, its service);
    (BLOCKED, OTHER_SERVICE); (BLOCKED, (REFUSED, its service)); or (None, why), why
    being D.WHY_BETA (gcloud has no beta commands) or D.WHY_READ (the read failed, or its
    answer is not a mapping of exactly that host)."""
    c = ctx.read(D.describe_command(project_id, region, host))
    if not c.ok:
        text = c.text
        if D.beta_missing(text):
            return None, D.WHY_BETA
        if "PERMISSION_DENIED" in text:
            return None, D.WHY_READ
        if D.not_found(text):
            return ABSENT, None
        return None, D.WHY_READ
    try:
        data = json.loads(c.out)
    except ValueError:
        return None, D.WHY_READ
    if not isinstance(data, dict):
        return None, D.WHY_READ
    metadata = data.get("metadata")
    name = metadata.get("name") if isinstance(metadata, dict) else None
    # Stricter than the describe: a delete needs the answer to name the host itself.
    if name != host:
        return None, D.WHY_READ
    spec = data.get("spec")
    route = spec.get("routeName") if isinstance(spec, dict) else None
    if not isinstance(route, str) or not route:
        return None, D.WHY_READ
    if not own_service(route, project):
        return BLOCKED, OTHER_SERVICE
    if D._ready_state(data) == D.REFUSED:
        return BLOCKED, (REFUSED, route)
    return REMOVABLE, route


def outputs(items=(), why=None, ran=()):
    """The outputs of a list of (host, state, reason); `ran`: the hosts whose delete
    exited 0 in this run."""
    addresses = []
    for host, state, reason in items:
        entry = {"host": host, "state": state}
        if state == BLOCKED:
            entry["reason"] = reason
        addresses.append(entry)
    o = {"addresses": addresses}
    for word in STATES:
        o[word] = [h for h, state, _r in items if state == word]
    o["deleteRan"] = list(ran)
    if why == D.WHY_BETA:
        o["betaMissing"] = True  # only when gcloud has no beta commands
    return o


def item(host, reason, how):
    return {"item": host, "reason": reason, "how": how}


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE

    ran = []  # the hosts whose delete exited 0 in this run

    def result(status, items=(), resources=(), pending=(), lines=(), why=None):
        return ctx.result(status, outputs(items, why, ran), resources=resources,
                          pending=pending, cost=dict(COST), lines=lines, mode=shown_mode)

    problems, hosts = validate(args)
    if problems:
        return result("failed", lines=problems)
    project_id, region, project = args["projectId"], args["region"], args["project"]

    # Step 2: every host's state, before anything is removed.
    found = []
    for host in hosts:
        state, more = read_mapping(ctx, project_id, region, host, project)
        if state is None:
            line = BETA_MISSING if more == D.WHY_BETA else READ_FAILED % (host, project_id)
            return result("failed", lines=[line], why=more)
        found.append((host, state, more))

    # Step 4's command, checked against the allowlist in both modes.
    for host, state, _more in found:
        if state == REMOVABLE and common.write_refusal(
                SKILL, delete_command(project_id, region, host), root=ctx.root):
            return result("failed", lines=[UNUSABLE % host])

    items, resources, pending, lines = [], [], [], []
    tried = False  # a delete was run, whatever came of it

    def failed(host, sentence):
        lines.append(sentence)
        pending.append(item(host, FAILED, HOW_FAILED))
        items.append((host, FAILED, None))

    for host, state, more in found:
        if state == ABSENT:
            lines.append(ABSENT_LINE % (host, project_id))
            items.append((host, ABSENT, None))
            continue
        if state == BLOCKED:
            command = D.delete_by_hand(project_id, region, host)
            resources.append(D.resource(project_id, region, host))
            if more == OTHER_SERVICE:
                lines.append(OTHER_LINE % (host, project))
                pending.append(item(host, BLOCKED, HOW_OTHER % (host, project_id, command)))
                items.append((host, BLOCKED, OTHER_SERVICE))
            else:
                lines.extend([D.REFUSED_LINE % (host, more[1]), D.REFUSED_COMMAND % command,
                              REFUSED_NOTE])
                pending.append(item(host, BLOCKED, D.REFUSED_HOW % (host, command, AGAIN)))
                items.append((host, BLOCKED, REFUSED))
            continue
        # The mapping reaches a service of the project.
        if mode != "apply":
            resources.append(D.resource(project_id, region, host))
            lines.append(WOULD_LINE % (host, more))
            items.append((host, REMOVABLE, None))
            continue
        # Step 4: remove it, then read the host again; the read decides.
        tried = True
        c = ctx.write(delete_command(project_id, region, host))
        if c.ok:
            ran.append(host)
        after, _more = read_mapping(ctx, project_id, region, host, project)
        if after is None:
            failed(host, NOT_CONFIRMED % host)
        elif after == ABSENT and c.ok:
            lines.append(REMOVED_LINE % (host, more))
            items.append((host, REMOVED, None))
        elif after == ABSENT:
            lines.append(GONE_LINE % host)
            items.append((host, ABSENT, None))
        elif c.ok:
            failed(host, STILL_THERE % host)
        else:
            failed(host, DELETE_FAILED % (host, project_id))

    words = [state for _h, state, _r in items]
    if FAILED in words:
        status = "failed"
    elif BLOCKED in words:
        status = "blocked"
    elif REMOVED in words:
        status = "removed"
    elif REMOVABLE in words:
        status = "would-remove"
    else:
        status = "unchanged"
    if not tried and REMOVABLE not in words:
        lines.append("This run changed nothing." if mode == "apply"
                     else "A run with mode=apply would change nothing.")
    return result(status, items, resources, pending, lines)

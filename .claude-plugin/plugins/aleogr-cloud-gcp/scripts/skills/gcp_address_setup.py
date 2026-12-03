"""gcp_address-setup: map each address of a project that has no mapping to its Cloud Run
service (mode=apply), or say what a run would map (mode=plan, the default).

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_address_setup.py) and its scenarios (address-setup-*).

1. Every host is read first, with the read of gcp_address-describe, in the argument's
   order. A read that fails ends the run `failed` before anything is made.
2. A host that is `ready` or `waiting` is left as it is; one mapped to another service
   is `other`: a mapping cannot be changed, only deleted and created, and this tooling
   deletes nothing, so the result says what to do by hand. A host whose mapping Google
   refused (the condition `Ready` `False`: the name may be in use elsewhere) is
   `refused`, never `waiting`: nothing is created for it, and the result gives the
   command the owner runs by hand, as text.
3. For a host that is `missing`, its service is read, with the reads of
   gcp_deploy-setup, right before its create: the service must exist with its login on
   (IAP on, no allUsers or allAuthenticatedUsers in its access policy, the invoker
   check on). Otherwise the host is `blocked` and nothing is created for it: an address
   never reaches a service that is not behind the login. The one exception is a
   service named in `public=` (its component is declared public): it may also be
   exactly open, as gcp_deploy-setup leaves it (the login off, the invoker check off,
   the login's agent not bound, no allUsers or allAuthenticatedUsers in its access
   policy). Any other shape is `blocked`, for it as for every service.
4. The one write, `gcloud beta run domain-mappings create`, runs only with mode=apply,
   through ctx.write, after the command passed this skill's allowlist of writes (checked
   in both modes). After a create the host is read again once: a create that exited 0
   and is read back with `Ready` `False` is `refused`, never `created` (the run then
   ends `failed` unless another host was created). A create that answers `already exists in this region` is
   read again and judged by that read. Any other failed create is that host's `failed`
   (never `created`, whatever it left behind: the next read shows it); the other hosts
   go on. `createRan` names the hosts whose create exited 0, whatever was read after.

Nothing waits: a mapping whose certificate is pending is a state with no action. This
module never changes or removes a mapping and builds no such command. The answer and the
block hold the hosts and the services of the arguments, never anything of what gcloud
answered (not the record it asks for, not another service's name, not its error text).
"""

import importlib.util
import os
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "address-setup"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply creates the mappings, through ctx.write only

SKILL = "gcp_address-setup"
COST = {"fixed": False, "notes": "a domain mapping and its certificate have no charge"}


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
# The reads of a service and of its access policy, and what they mean, are the ones of
# gcp_deploy-setup's security pass: one rule of "the login is on" in the plugin.
S = _sibling("gcp_deploy_setup")

CREATED = "created"
WOULD_CREATE = "would-create"
BLOCKED = "blocked"
FAILED = "failed"
STATES = (D.READY, D.WAITING, CREATED, WOULD_CREATE, BLOCKED, D.OTHER, D.REFUSED, FAILED)

# What the read of a service found.
LOGIN_ON = "on"
LOGIN_OPEN = "open"  # exactly open, and named in `public=`
LOGIN_OFF = "off"
SERVICE_MISSING = "missing"

COST_LINE = "A mapping costs nothing: a domain mapping and its certificate have no charge."
READ_FAILED = ("The mapping of the address %s could not be read in %s; nothing was changed. "
               "Check that the Cloud Run API is enabled there and that the active gcloud "
               "account is signed in and may read its domain mappings.")
BETA_MISSING = ("The beta commands of gcloud are not installed on this machine, and the "
                "domain mappings are read and made with them; nothing was changed. Run "
                "gcloud components install beta, then run this again.")
WOULD_LINE = "A run with mode=apply would map the address %s to the service %s."
CREATED_LINE = "Mapped the address %s to the service %s."
CREATED_NOT_READ = "The mapping of %s could not be confirmed by reading it again."
CREATED_REFUSED = "The create of the mapping of the address %s ran in this run."
AFTER_LINE = ("A new address answers once its DNS record exists and Google has issued its "
              "certificate, which can take an hour or more; nothing waits for it here.")
APPEARED = "The address %s was mapped by another run between the check and the create."
BLOCKED_MISSING = ("The address %s was not mapped: its service %s does not exist in %s, and "
                   "an address is mapped only to a service that exists with its login on.")
BLOCKED_LOGIN = ("The address %s was not mapped: the login of its service %s is not on, and "
                 "an address is mapped only to a service behind the login.")
BLOCKED_PUBLIC = ("The address %s was not mapped: its service %s, declared public, is "
                  "neither behind the login nor open as declared, and an address is mapped "
                  "only to a service in one of those two shapes.")
OPEN_NOTE = ("The service %s is open to the public, as declared: its address answers with "
             "no login.")
PUBLIC_FORM = "public must be service names separated by , with no empty name."
PUBLIC_NAME = "public names %s, which is not a service's name."
OTHER_NOTE = "This tooling never changes or removes a mapping; nothing was changed for it."
SERVICE_UNREADABLE = ("The address %s was not mapped: its service %s or the service's access "
                      "could not be read in %s.")
CREATE_FAILED = ("The address %s could not be mapped to the service %s. Check that the "
                 "domain is verified for the active gcloud account, that the name is not "
                 "mapped elsewhere (another region or another project), and that the account "
                 "may create domain mappings in %s.")
NOT_CONFIRMED = ("The create answered that the address %s is already mapped in this region, "
                 "but its mapping could not be read.")
# One fixed sentence for a create that this skill's allowlist of writes would refuse.
UNUSABLE = ("The address %s cannot be mapped with these arguments: the create command is "
            "not one this skill may run.")

AGAIN = "then run gcp_address-setup again with the same arguments"
HOW_MISSING = ("create the service %s with its login on (gcp_deploy-setup mode=apply, or "
               "the project's apply), " + AGAIN)
HOW_LOGIN = ("turn the login of the service %s on and remove any public access "
             "(gcp_deploy-setup mode=apply does both), " + AGAIN)
HOW_OTHER = ("if %s should reach the service %s, remove its mapping by hand (gcloud beta "
             "run domain-mappings delete --domain=%s --region=%s --project=%s), " + AGAIN)
HOW_REFUSED = D.REFUSED_HOW
HOW_FAILED = ("read the state (gcp_address-describe with the same addresses), fix what the "
              "answer names, " + AGAIN)


def validate(args):
    """(problems, pairs): the sentences of every rule broken, one per line."""
    problems, pairs = D.validate(args)
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        problems.append("mode must be plan or apply.")
    problems.extend(public_services(args)[1])
    return problems, pairs


def public_services(args):
    """(services, problems): the services of `public=`, those of the components declared
    public. A name need not be the service of one of `addresses`."""
    services, problems = [], []
    names = args["public"].split(",") if args.get("public") else []
    if any(name == "" for name in names):
        problems.append(PUBLIC_FORM)
    for name in names:
        if name == "" or name in services:
            continue
        if not common.SERVICE_ARG.re.fullmatch(name):
            problems.append(PUBLIC_NAME % name)
            continue
        services.append(name)
    return services, problems


def create_command(project_id, region, host, service):
    return ["gcloud", "beta", "run", "domain-mappings", "create", "--service=%s" % service,
            "--domain=%s" % host, "--region=%s" % region, "--project=%s" % project_id]


def already_exists(text):
    """True when gcloud's text says the name is already mapped in the region."""
    return "already exists in this region" in text


class _Service(object):
    """What the reads of gcp_deploy-setup need of a component: its service's name."""

    def __init__(self, service):
        self.service = service


def read_login(ctx, project_id, region, service, public=False):
    """LOGIN_ON, LOGIN_OFF or SERVICE_MISSING; None when a read failed. Two reads: the
    service, then, only when it exists, its access policy. `public` (the service is
    named in `public=`): LOGIN_OPEN when it is exactly open; without it, an open service
    is LOGIN_OFF as it always was."""
    where = {"projectId": project_id, "region": region}
    ref = _Service(service)
    state, svc = S.describe_service(ctx, ref, where)
    if state == "missing":
        return SERVICE_MISSING
    if state != "exists":
        return None
    # An empty answer is not a service: the name must be the one asked for.
    if S._get(svc, "metadata", "name") != service:
        return None
    policy = S.read_policy(ctx, ref, where)
    if policy is None:
        return None
    if public and S.exactly_open(svc, policy, S.any_agent_bound(policy)):
        return LOGIN_OPEN
    meta = S._dict(S._get(svc, "metadata", "annotations"))
    if meta.get("run.googleapis.com/iap-enabled") != "true":
        return LOGIN_OFF
    if S._open_members(policy):
        return LOGIN_OFF
    if S._true(meta.get("run.googleapis.com/invoker-iam-disabled")):
        return LOGIN_OFF
    return LOGIN_ON


def outputs(items=(), why=None, ran=()):
    """The outputs of a list of (host, service, state); `ran`: the hosts whose create
    exited 0 in this run."""
    o = {"addresses": [{"host": h, "service": s, "state": state} for h, s, state in items]}
    for word in STATES:
        o[word] = [h for h, _s, state in items if state == word]
    o["createRan"] = list(ran)
    if why == D.WHY_BETA:
        o["betaMissing"] = True  # only when gcloud has no beta commands
    return o


def item(host, reason, how):
    return {"item": host, "reason": reason, "how": how}


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE

    ran = []  # the hosts whose create exited 0 in this run

    def result(status, items=(), resources=(), pending=(), lines=(), why=None):
        return ctx.result(status, outputs(items, why, ran), resources=resources,
                          pending=pending, cost=dict(COST), lines=lines, mode=shown_mode)

    problems, pairs = validate(args)
    if problems:
        return result("failed", lines=problems)
    project_id, region = args["projectId"], args["region"]
    public = public_services(args)[0]

    # Step 1: every host's state, before anything is made.
    states = {}
    for host, service in pairs:
        state, why = D.read_state(ctx, project_id, region, host, service)
        if state is None:
            line = BETA_MISSING if why == D.WHY_BETA else READ_FAILED % (host, project_id)
            return result("failed", lines=[line], why=why)
        states[host] = state

    items, resources, pending, lines = [], [], [], []
    made = False

    def other(host, service):
        lines.extend([D.OTHER_LINE % (host, service), OTHER_NOTE])
        pending.append(item(host, D.OTHER,
                            HOW_OTHER % (host, service, host, region, project_id)))
        return D.OTHER

    def failed(host, sentence):
        lines.append(sentence)
        pending.append(item(host, FAILED, HOW_FAILED))
        return FAILED

    def refused(host, service):
        command = D.delete_by_hand(project_id, region, host)
        lines.extend([D.REFUSED_LINE % (host, service), D.REFUSED_COMMAND % command,
                      OTHER_NOTE])
        pending.append(item(host, D.REFUSED, HOW_REFUSED % (host, command, AGAIN)))
        return D.REFUSED

    def exists(host, service, state):
        resources.append(D.resource(project_id, region, host))
        lines.append(D.state_line(state, project_id, host, service))
        return state

    def one(host, service):
        """The state of one host at the end of the run, after what the run did for it."""
        state = states[host]
        if state in D.MAPPED:
            return exists(host, service, state)
        if state == D.OTHER:
            return other(host, service)
        if state == D.REFUSED:
            return refused(host, service)

        # Steps 2 and 3: the host is missing; its service, read now.
        login = read_login(ctx, project_id, region, service, service in public)
        if login is None:
            return failed(host, SERVICE_UNREADABLE % (host, service, project_id))
        if login == SERVICE_MISSING:
            lines.append(BLOCKED_MISSING % (host, service, project_id))
            pending.append(item(host, BLOCKED, HOW_MISSING % service))
            return BLOCKED
        if login not in (LOGIN_ON, LOGIN_OPEN):
            lines.append((BLOCKED_PUBLIC if service in public else BLOCKED_LOGIN)
                         % (host, service))
            pending.append(item(host, BLOCKED, HOW_LOGIN % service))
            return BLOCKED
        if login == LOGIN_OPEN and OPEN_NOTE % service not in lines:
            lines.append(OPEN_NOTE % service)
        argv = create_command(project_id, region, host, service)
        if common.write_refusal(SKILL, argv, root=ctx.root):
            return failed(host, UNUSABLE % host)
        if mode != "apply":
            lines.append(WOULD_LINE % (host, service))
            return WOULD_CREATE

        # Step 4: create it, then read it again once.
        c = ctx.write(argv)
        if not c.ok:
            if not already_exists(c.text):
                return failed(host, CREATE_FAILED % (host, service, project_id))
            after, _why = D.read_state(ctx, project_id, region, host, service)
            if after in D.MAPPED:
                lines.append(APPEARED % host)
                return exists(host, service, after)
            if after == D.OTHER:
                return other(host, service)
            if after == D.REFUSED:
                return refused(host, service)
            return failed(host, NOT_CONFIRMED % host)
        # The create exited 0: the read after it decides, never the create's answer.
        ran.append(host)
        after, _why = D.read_state(ctx, project_id, region, host, service)
        if after == D.REFUSED:
            # Google marked the new mapping as failed: it is not `created`.
            lines.append(CREATED_REFUSED % host)
            return refused(host, service)
        resources.append(D.resource(project_id, region, host))
        lines.append(CREATED_LINE % (host, service))
        if after not in D.MAPPED:
            lines.append(CREATED_NOT_READ % host)
        return CREATED

    for host, service in pairs:
        state = one(host, service)
        made = made or state == CREATED
        items.append((host, service, state))

    words = [state for _h, _s, state in items]
    if made:
        status = "created"
        lines = [COST_LINE] + lines + [AFTER_LINE]
    elif WOULD_CREATE in words:
        status = "would-create"
        lines = [COST_LINE] + lines + [AFTER_LINE]
    elif FAILED in words or any(h in ran for h, _s, state in items if state != CREATED):
        # A host failed, or a create ran and its mapping is not the one wanted.
        status = "failed"
    else:
        status = "unchanged"
        lines.append("This run changed nothing." if mode == "apply"
                     else "A run with mode=apply would change nothing.")
    return result(status, items, resources, pending, lines)

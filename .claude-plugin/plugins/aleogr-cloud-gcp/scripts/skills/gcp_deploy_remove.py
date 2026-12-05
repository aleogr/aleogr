"""gcp_deploy-remove: remove the Cloud Run service of each component no longer declared,
and its account when nothing but the tooling holds it (mode=apply), or say what a run
would remove (mode=plan, the default). It never removes a service or an account that is
not exactly the tooling's.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_deploy_remove.py) and its scenarios (deploy-remove-*).

1. `projectId` is the GCP project of an environment of `project`
   (`aleogr-<environment>-<project>-<random>`); at most five components, each a name by
   the rule of component names, `<project>-<component>` 6 to 30 characters;
   `ciAccount` a service account of `projectId` (as gcp_deploy-describe takes it);
   `sharedProjectId`, when given, a GCP project id; `usersGone`, when given, components
   of `components` separated by commas, each once (may be empty). Anything else is
   refused before any command runs.
2. Per component, in the order given, read again in both modes:
   - the service (`gcloud run services describe`): `absent` (`Cannot find service`, the
     wording of the proof of 2026-12-04); `blocked` when it is not the tooling's
     (gcp_deploy-list's three rules: its name, its three labels, its account) or not
     closed (gcp_deploy-setup's behind_the_login, which reads its access policy too:
     `gcloud run services get-iam-policy`); else `removable`. A blocked service holds
     its component: its account is not read (`account` null).
   - the account `<project>-<component>@<projectId>.iam.gserviceaccount.com`, read by
     `gcloud iam service-accounts list --filter=email=<account>` (a deleted account's
     describe answers PERMISSION_DENIED, as one that cannot be read; the list answers
     `[]`): `absent`; else, by its policy (`gcloud iam service-accounts get-iam-policy`)
     and the shared project's (`gcloud projects get-iam-policy <sharedProjectId>`, read
     once a run, only when an account exists): `kept-database` when the service has the
     setting DB_USER, or the account holds a role on the shared project, or
     `sharedProjectId` was given and its policy cannot be read; `removable` when its
     bindings are exactly the CI account with `roles/iam.serviceAccountUser`, or none;
     `kept` for anything else. Without `sharedProjectId`, an account is never removed:
     with mode=apply it is `kept-database`, whatever its service's DB_USER says; with
     mode=plan (project-plan's read of a project with no database component) an
     account whose service has no DB_USER is judged by its own policy only, and one
     whose service is `absent` (its DB_USER can no longer be seen) is `kept-database`.
     With `sharedProjectId`, an account whose service is `absent` is `kept-database`
     unless `usersGone` names its component (stage 6.1c-1: the orchestrator names the
     components whose database user gcp-cloud-sql_access-remove part=users read absent
     or removed); named, it is judged by the rules above (no role on the shared project,
     its own policy).
   - an account that would be `removable` is `kept` when a Cloud Run service of
     `projectId` other than the component's runs as it
     (`spec.template.spec.serviceAccountName`), read by
     `gcloud run services list --region=<region> --project=<projectId> --format=json`,
     once a call, only when an account would otherwise be removable; a list that
     cannot be read keeps it too.
   - a read that fails: the component is `failed`, nothing of it is removed; the others
     go on.
3. The two writes run only with mode=apply, through ctx.write, after each command passed
   this skill's allowlist of writes (checked in both modes): the service's delete, then
   the service is read again (`removed` when it is gone and the delete exited 0,
   `absent` when gone though the delete failed, `failed` otherwise); then, only when the
   service is gone (or was absent) and the account `removable`, the account's delete,
   then the filtered list again (`removed`, `absent` or `failed` by the same rule). An
   account whose delete fails once its service is gone is said as left: it needs
   attention, for the owner (a later project-plan reads it again, since stage 6.1c-1,
   among the accounts left with no service).
4. The status: plan `failed`, `blocked`, `would-remove` or `unchanged` (nothing of any
   component); apply `failed`, `blocked`, `removed` or `unchanged`, in that order of
   precedence.

Nothing waits. The answer and the block hold the components and the services' names, and
nothing else of what Google answers: never an account's address, the shared project's id,
a member, a setting's value or an error text."""

import importlib.util
import json
import os
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "deploy-remove"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply removes services and accounts, through ctx.write only

SKILL = "gcp_deploy-remove"
COST = {"fixed": False, "notes": "removing a service or an account has no charge"}
REQUIRED = ("projectId", "project", "region", "components", "ciAccount")
ARGUMENTS = REQUIRED + ("sharedProjectId", "usersGone", "mode")
MAX_COMPONENTS = 5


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


L = _sibling("gcp_deploy_list")
S = _sibling("gcp_deploy_setup")

# The states.
ABSENT, REMOVABLE, REMOVED, BLOCKED, FAILED = ("absent", "removable", "removed", "blocked",
                                               "failed")
KEPT, KEPT_DATABASE = "kept", "kept-database"
# Why a service is blocked.
NOT_TOOLING, NOT_CLOSED = "not-tooling", "not-closed"
SERVICE_USER = "roles/iam.serviceAccountUser"

COMPONENTS_FORM = "components must be names separated by , with no empty name."
TOO_MANY = ("components has more than %d components: at most %d in one call."
            % (MAX_COMPONENTS, MAX_COMPONENTS))
COMPONENT_FORM = ("component %s is not a component's name: 1 to 20 lowercase letters, digits "
                  "and hyphens, starting with a letter and not ending with a hyphen, not a "
                  "reserved name and not starting with deploy-.")
COMPONENT_TWICE = "component %s is given twice."
SERVICE_LENGTH = ("%s has %d characters: a service's name, which is also its account's, must "
                  "have 6 to 30.")
CI_FORM = ("ciAccount must be a service account of the project %s "
           "(<id>@%s.iam.gserviceaccount.com).")
USERS_GONE_FORM = ("usersGone must be components of components, separated by , each "
                   "once.")
UNUSABLE = ("The service or the account of %s cannot be removed with these arguments: the "
            "delete command is not one this skill may run.")

SERVICE_ABSENT = "The service %s does not exist."
NOT_TOOLING_LINE = ("The service %s is not this tooling's: it is never closed or removed by "
                    "it, and needs attention.")
NOT_CLOSED_LINE = ("The service %s is not closed: it is removed only once it is behind the "
                   "login.")
SERVICE_WOULD = "A run with mode=apply would remove the service %s."
ACCOUNT_WOULD = "A run with mode=apply would remove the account of %s."
SERVICE_REMOVED = "Removed the service %s."
ACCOUNT_REMOVED = "Removed the account of %s."
ACCOUNT_ABSENT = "The account of %s does not exist."
KEPT_DATABASE_LINE = "The account of %s stays until its database user is removed."
KEPT_LINE = ("The account of %s holds more than the tooling gave it, and stays: it needs "
             "attention.")
SERVICES_UNREAD = ("The Cloud Run services of %s could not be read: an account another "
                   "service may run as is never removed, so the account of %s stays.")
ACCOUNT_LEFT = ("The service of %s is gone, but the account %s of %s was not removed and "
                "needs attention: a later plan reads it again. Remove it, or leave it: it "
                "costs nothing.")
SERVICE_UNREAD = ("The service %s could not be read in %s; nothing of %s was changed. Check "
                  "that the Cloud Run API is enabled there and that the active gcloud account "
                  "may read its services.")
ACCOUNT_UNREAD = ("The account of %s could not be read in %s; nothing of %s was changed. "
                  "Check that the active gcloud account may read its service accounts.")
SERVICE_GONE = ("The service %s is gone, though the delete of this run did not end well: it "
                "was read again and does not exist.")
SERVICE_DELETE_FAILED = ("The service %s could not be removed, and it is still there. Check "
                         "that the active gcloud account may delete services in %s.")
SERVICE_STILL = ("The delete of the service %s ended well, but the service is still read. A "
                 "plan shows whether it is gone.")
SERVICE_NOT_CONFIRMED = ("The delete of the service %s ran, but the service could not be "
                         "read again. A plan shows whether it is gone.")
ACCOUNT_GONE = ("The account of %s is gone, though the delete of this run did not end well: "
                "it was read again and does not exist.")
ACCOUNT_DELETE_FAILED = ("The account of %s could not be removed, and it is still there. "
                         "Check that the active gcloud account may delete service accounts "
                         "in %s.")
ACCOUNT_STILL = "The delete of the account of %s ended well, but the account is still read."
ACCOUNT_NOT_CONFIRMED = ("The delete of the account of %s ran, but the account could not be "
                         "read again.")

AGAIN = "then run gcp_deploy-remove again with the same arguments"
HOW_FAILED = ("read the state (gcp_deploy-remove with the same arguments and mode=plan), fix "
              "what the answer names, " + AGAIN)
HOW_NOT_TOOLING = ("look at the service %s in the Cloud Run page of %s: it is not this "
                   "tooling's, and this tooling never removes it")
HOW_NOT_CLOSED = ("close it (gcp_deploy-setup with closeOnly=yes and mode=apply), " + AGAIN)
HOW_ACCOUNT_LEFT = ("the account %s of %s was not removed: remove it in the Service accounts "
                    "page of IAM of %s, or leave it (it costs nothing)")


# ---------------------------------------------------------------------------
# Arguments


def split_components(raw):
    return raw.split(",")


def validate(args):
    """(problems, components): the sentences of every rule broken, one per line."""
    problems = []
    for key in args:
        if key not in ARGUMENTS:
            problems.append("%s is not an argument of gcp_deploy-remove." % key)
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    project_id = args.get("projectId") or ""
    project = args.get("project") or ""
    region = args.get("region") or ""
    ids_ok = bool(project_id and project)
    if project_id and not L._PROJECT_ID.fullmatch(project_id):
        problems.append("projectId is not a GCP project id.")
        ids_ok = False
    if project and not L._PROJECT.fullmatch(project):
        problems.append(L.PROJECT_FORM)
        ids_ok = False
    if region and not L._REGION.fullmatch(region):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
    if ids_ok and common.environment_of(project_id, project) is None:
        problems.append(L.PROJECT_ID_FORM % (project, project))
    components = []
    if args.get("components"):
        names = split_components(args["components"])
        if any(n == "" for n in names):
            problems.append(COMPONENTS_FORM)
        elif len(names) > MAX_COMPONENTS:
            problems.append(TOO_MANY)
        else:
            for name in names:
                if not common.component_name_ok(name):
                    problems.append(COMPONENT_FORM % name)
                elif name in components:
                    if COMPONENT_TWICE % name not in problems:
                        problems.append(COMPONENT_TWICE % name)
                else:
                    components.append(name)
                    service = "%s-%s" % (project, name)
                    if project and not 6 <= len(service) <= 30:
                        problems.append(SERVICE_LENGTH % (service, len(service)))
    ci = args.get("ciAccount") or ""
    if ci and project_id:
        local, at, domain = ci.partition("@")
        if not (at and L._PROJECT_ID.fullmatch(local)
                and domain == "%s.iam.gserviceaccount.com" % project_id):
            problems.append(CI_FORM % (project_id, project_id))
    shared = args.get("sharedProjectId")
    if shared is not None and not L._PROJECT_ID.fullmatch(shared):
        problems.append("sharedProjectId is not a GCP project id.")
    gone = args.get("usersGone")
    if gone:
        names = gone.split(",")
        if (len(set(names)) != len(names)
                or any(n not in split_components(args.get("components") or "")
                       for n in names)):
            problems.append(USERS_GONE_FORM)
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        problems.append("mode must be plan or apply.")
    return problems, components


# ---------------------------------------------------------------------------
# Commands


def service_of(project, component):
    return "%s-%s" % (project, component)


def account_of(project, component, project_id):
    return "%s@%s.iam.gserviceaccount.com" % (service_of(project, component), project_id)


def describe_command(project_id, region, service):
    return ["gcloud", "run", "services", "describe", service, "--project=%s" % project_id,
            "--region=%s" % region, "--format=json"]


def account_list_command(project_id, account):
    return ["gcloud", "iam", "service-accounts", "list", "--project=%s" % project_id,
            "--filter=email=%s" % account, "--format=json"]


def account_policy_command(project_id, account):
    return ["gcloud", "iam", "service-accounts", "get-iam-policy", account,
            "--project=%s" % project_id, "--format=json"]


def services_list_command(project_id, region):
    """The read of every Cloud Run service of the project (gcp_deploy-list's)."""
    return L.list_command(project_id, region)


def shared_policy_command(shared):
    return ["gcloud", "projects", "get-iam-policy", shared, "--format=json"]


def service_delete_command(project_id, region, service):
    """The first write: the delete of one service, asking nothing."""
    return ["gcloud", "run", "services", "delete", service, "--region=%s" % region,
            "--project=%s" % project_id, "--quiet"]


def account_delete_command(project_id, account):
    """The second write: the delete of one account, asking nothing."""
    return ["gcloud", "iam", "service-accounts", "delete", account,
            "--project=%s" % project_id, "--quiet"]


# ---------------------------------------------------------------------------
# Reads


def _json(text):
    """The JSON of an answer; None for an empty answer or one that is not JSON: what
    decides a delete is never read from nothing."""
    if not text.strip():
        return None
    try:
        return json.loads(text)
    except ValueError:
        return None


def read_service(ctx, args, component):
    """(state, svc, why): (ABSENT, None, None); (REMOVABLE, svc, None); (BLOCKED, svc,
    NOT_TOOLING or NOT_CLOSED); (None, None, None) for a read that failed."""
    project_id, region, project = args["projectId"], args["region"], args["project"]
    service = service_of(project, component)
    c = ctx.read(describe_command(project_id, region, service))
    if not c.ok:
        if "Cannot find service" in c.text:
            return ABSENT, None, None
        return None, None, None
    svc = _json(c.out)
    if not isinstance(svc, dict) or L._get(svc, "metadata", "name") != service:
        return None, None, None
    environment = common.environment_of(project_id, project)
    if L.tooling_component(svc, project, environment, project_id) != component:
        return BLOCKED, svc, NOT_TOOLING
    policy = L.read_policy(ctx, project_id, region, service)
    if policy is None:
        return None, None, None
    if not S.behind_the_login(svc, policy):
        return BLOCKED, svc, NOT_CLOSED
    return REMOVABLE, svc, None


def account_exists(ctx, project_id, account):
    """True, False, or None for a read that failed or an answer that is not the list."""
    c = ctx.read(account_list_command(project_id, account))
    if not c.ok:
        return None
    # Strictly the JSON list: an empty answer is no proof that the account is gone.
    data = _json(c.out)
    if not isinstance(data, list):
        return None
    if not data:
        return False
    if len(data) == 1 and isinstance(data[0], dict) and data[0].get("email") == account:
        return True
    return None


def _bindings(policy):
    b = policy.get("bindings") if isinstance(policy, dict) else None
    return b if isinstance(b, list) else None


def own_policy_only(policy, ci_account):
    """The account's policy holds nothing but what the tooling gave it: no binding, or
    exactly one, `roles/iam.serviceAccountUser` for the CI account, with no condition."""
    bindings = _bindings(policy)
    if bindings is None:
        return isinstance(policy, dict) and "bindings" not in policy
    if not bindings:
        return True
    if len(bindings) != 1 or not isinstance(bindings[0], dict):
        return False
    b = bindings[0]
    return (b.get("role") == SERVICE_USER and not b.get("condition")
            and b.get("members") == ["serviceAccount:%s" % ci_account])


def holds_a_role(policy, account):
    """The account is a member of a binding of the policy."""
    member = "serviceAccount:%s" % account
    for b in _bindings(policy) or []:
        members = b.get("members") if isinstance(b, dict) else None
        if isinstance(members, list) and member in members:
            return True
    return False


class Shared(object):
    """The shared project's policy, read once a run, only when needed."""

    def __init__(self, ctx, shared):
        self.ctx = ctx
        self.shared = shared
        self.read = False
        self.policy = None  # None: not given, or not readable

    def get(self):
        if self.shared is None:
            return None
        if not self.read:
            self.read = True
            c = self.ctx.read(shared_policy_command(self.shared))
            policy = _json(c.out) if c.ok else None
            self.policy = policy if isinstance(policy, dict) else None
        return self.policy


class Others(object):
    """The Cloud Run services of the project, read once a call, only when an account
    would otherwise be removable: whether another service runs as an account."""

    def __init__(self, ctx, project_id, region):
        self.ctx = ctx
        self.project_id = project_id
        self.region = region
        self.read = False
        self.services = None  # None: not read yet, or not readable
        self.unread = False  # the component being judged was kept for a failed read

    def get(self):
        if not self.read:
            self.read = True
            c = self.ctx.read(services_list_command(self.project_id, self.region))
            data = _json(c.out) if c.ok else None
            if isinstance(data, list) and all(isinstance(x, dict) for x in data):
                self.services = data
        return self.services

    def runs_as(self, account, service):
        """True when a service other than `service` runs as `account`, or the list
        cannot be read (None); False otherwise."""
        services = self.get()
        if services is None:
            return None
        return any(L._get(x, "metadata", "name") != service
                   and L._get(x, "spec", "template", "spec", "serviceAccountName") == account
                   for x in services)


def judge_account(ctx, args, component, svc, shared, others=None, mode="plan"):
    """The account's state: ABSENT, REMOVABLE, KEPT, KEPT_DATABASE, or None for a read
    that failed. With `others`, (state, unread): unread is True when an account kept
    for another service was kept because the services could not be read."""
    project_id = args["projectId"]
    account = account_of(args["project"], component, project_id)
    exists = account_exists(ctx, project_id, account)
    if exists is None:
        return None
    if not exists:
        return ABSENT
    c = ctx.read(account_policy_command(project_id, account))
    policy = _json(c.out) if c.ok else None
    if not isinstance(policy, dict):
        return None
    database = svc is not None and L.has_database(svc)
    if svc is None and shared.shared is None:
        # The service is gone, so its DB_USER can no longer be seen, and the shared
        # project was not given: nothing tells that this is not a database component's
        # account, so it is kept (a second run that lacks the shared project never
        # removes it).
        database = True
    if shared.shared is None and mode == "apply":
        # Without the shared project, nothing tells that this is not a database
        # component's account, whatever its service's DB_USER says: it is never removed.
        database = True
    if svc is None and component not in (args.get("usersGone") or "").split(","):
        # The service is gone and the orchestrator did not name its database user as
        # gone: the account may still be a database user's, so it stays.
        database = True
    if shared.shared is not None:
        shared_policy = shared.get()
        if shared_policy is None or holds_a_role(shared_policy, account):
            database = True
    if database:
        return KEPT_DATABASE
    if not own_policy_only(policy, args["ciAccount"]):
        return KEPT
    if others is not None:
        # Never an account another Cloud Run service of the project runs as; a list that
        # cannot be read keeps it too.
        used = others.runs_as(account, service_of(args["project"], component))
        if used is None:
            others.unread = True
            return KEPT
        if used:
            return KEPT
    return REMOVABLE


# ---------------------------------------------------------------------------
# The result


class Item(object):
    def __init__(self, component, service):
        self.component = component
        self.service = service  # the service's name
        self.service_state = None
        self.account_state = None
        self.reason = None  # why the service is blocked
        self.failed = False
        self.note = None

    def state(self, mode):
        """The component's own word."""
        if self.failed:
            return FAILED
        if self.service_state == BLOCKED:
            return BLOCKED
        words = (self.service_state, self.account_state)
        if REMOVED in words:
            return REMOVED
        if REMOVABLE in words and mode != "apply":
            return REMOVABLE
        return "unchanged"

    def entry(self, mode):
        e = {"component": self.component, "service": self.service_state,
             "account": self.account_state, "state": self.state(mode)}
        if self.reason:
            e["reason"] = self.reason
        if self.note:
            e["note"] = self.note
        return e


def outputs(items, mode):
    o = {"components": [i.entry(mode) for i in items]}
    for word in (REMOVABLE, REMOVED, BLOCKED, FAILED):
        o[word] = [i.component for i in items if i.state(mode) == word]
    return o


def item(what, reason, how):
    return {"item": what, "reason": reason, "how": how}


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE
    problems, components = validate(args)
    if problems:
        return ctx.result("failed", outputs([], shown_mode), cost=dict(COST), lines=problems,
                          mode=shown_mode)
    project_id, region, project = args["projectId"], args["region"], args["project"]

    # The two writes of every component, checked against the allowlist in both modes.
    for component in components:
        if (common.write_refusal(SKILL, service_delete_command(
                project_id, region, service_of(project, component)), root=ctx.root)
                or common.write_refusal(SKILL, account_delete_command(
                    project_id, account_of(project, component, project_id)), root=ctx.root)):
            return ctx.result("failed", outputs([], shown_mode), cost=dict(COST),
                              lines=[UNUSABLE % component], mode=shown_mode)

    shared = Shared(ctx, args.get("sharedProjectId"))
    others = Others(ctx, project_id, region)
    items, resources, pending, lines = [], [], [], []
    for component in components:
        i = Item(component, service_of(project, component))
        items.append(i)
        account = account_of(project, component, project_id)

        def failed(sentence, i=i, how=HOW_FAILED):
            i.failed = True
            lines.append(sentence)
            pending.append(item(i.component, FAILED, how))

        # The service.
        state, svc, why = read_service(ctx, args, component)
        if state is None:
            failed(SERVICE_UNREAD % (i.service, project_id, component))
            continue
        i.service_state = state
        if state == BLOCKED:
            i.reason = why
            resources.append({"type": "run-service",
                              "id": "%s/%s/%s" % (project_id, region, i.service),
                              "name": i.service})
            if why == NOT_TOOLING:
                lines.append(NOT_TOOLING_LINE % i.service)
                pending.append(item(component, BLOCKED, HOW_NOT_TOOLING % (i.service,
                                                                           project_id)))
            else:
                lines.append(NOT_CLOSED_LINE % i.service)
                pending.append(item(component, BLOCKED, HOW_NOT_CLOSED))
            continue
        # The account.
        others.unread = False
        account_state = judge_account(ctx, args, component, svc, shared, others, mode)
        if account_state is None:
            failed(ACCOUNT_UNREAD % (component, project_id, component))
            continue
        i.account_state = account_state
        if others.unread:
            lines.append(SERVICES_UNREAD % (project_id, component))

        if mode != "apply":
            if state == ABSENT:
                lines.append(SERVICE_ABSENT % i.service)
            else:
                resources.append({"type": "run-service",
                                  "id": "%s/%s/%s" % (project_id, region, i.service),
                                  "name": i.service})
                lines.append(SERVICE_WOULD % i.service)
            account_lines(i, lines, would=True)
            continue

        # mode=apply: the service, then its account.
        gone = state == ABSENT
        if state == ABSENT:
            lines.append(SERVICE_ABSENT % i.service)
        else:
            c = ctx.write(service_delete_command(project_id, region, i.service))
            after, _svc, _why = read_service(ctx, args, component)
            if after is None:
                i.service_state = FAILED
                failed(SERVICE_NOT_CONFIRMED % i.service)
            elif after == ABSENT and c.ok:
                i.service_state, gone = REMOVED, True
                lines.append(SERVICE_REMOVED % i.service)
            elif after == ABSENT:
                i.service_state, gone = ABSENT, True
                lines.append(SERVICE_GONE % i.service)
            elif c.ok:
                i.service_state = FAILED
                failed(SERVICE_STILL % i.service)
            else:
                i.service_state = FAILED
                failed(SERVICE_DELETE_FAILED % (i.service, project_id))
        if not gone:
            continue
        if account_state != REMOVABLE:
            account_lines(i, lines, would=False)
            continue
        c = ctx.write(account_delete_command(project_id, account))
        exists = account_exists(ctx, project_id, account)
        # The service is gone: an account left is said as left, for the owner (a later
        # plan reads it again among the accounts left with no service).
        left = [ACCOUNT_LEFT % (component, i.service, project_id),
                HOW_ACCOUNT_LEFT % (i.service, project_id, project_id)]
        if exists is None:
            i.account_state = FAILED
            failed(ACCOUNT_NOT_CONFIRMED % component, how=left[1])
            lines.append(left[0])
        elif not exists and c.ok:
            i.account_state = REMOVED
            lines.append(ACCOUNT_REMOVED % component)
        elif not exists:
            i.account_state = ABSENT
            lines.append(ACCOUNT_GONE % component)
        elif c.ok:
            i.account_state = FAILED
            failed(ACCOUNT_STILL % component, how=left[1])
            lines.append(left[0])
        else:
            i.account_state = FAILED
            failed(ACCOUNT_DELETE_FAILED % (component, project_id), how=left[1])
            lines.append(left[0])

    words = [i.state(shown_mode) for i in items]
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
    if status == "unchanged":
        lines.append("This run changed nothing." if mode == "apply"
                     else "A run with mode=apply would change nothing.")
    return ctx.result(status, outputs(items, shown_mode), resources=resources,
                      pending=pending, cost=dict(COST), lines=lines, mode=shown_mode)


def account_lines(i, lines, would):
    """The line of an account that is not removed now (or, `would`, of one a run with
    mode=apply would remove), and its note."""
    c = i.component
    if i.account_state == ABSENT:
        lines.append(ACCOUNT_ABSENT % c)
    elif i.account_state == REMOVABLE and would:
        lines.append(ACCOUNT_WOULD % c)
    elif i.account_state == KEPT_DATABASE:
        i.note = KEPT_DATABASE_LINE % c
        lines.append(i.note)
    elif i.account_state == KEPT:
        i.note = KEPT_LINE % c
        lines.append(i.note)

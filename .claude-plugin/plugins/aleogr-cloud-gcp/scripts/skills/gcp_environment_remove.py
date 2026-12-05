"""gcp_environment-remove: delete the GCP project of a project's environment, only when
everything in it is this tooling's (mode=apply), or say whether a run would (mode=plan,
the default). It never deletes the shared project, a project of another form, or a
project in which the check found one thing it does not recognise.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_environment_remove.py) and its scenarios (environment-remove-*).

1. `projectId` is the GCP project of the environment `environment` of `project`
   (`aleogr-<environment>-<project>-<random>`); `region` a region's name; `services` the
   APIs the tooling enables in such a project, separated by commas (the orchestrator
   passes its list and `sqladmin.googleapis.com`); `sharedProjectId`, when given, a GCP
   project id that is not `projectId`. Anything else is refused before any command runs.
2. The check, a fixed list of reads, made again in both modes, in this order, stopping
   at no finding (every finding is collected, each with its line):
   1. `gcloud projects describe <id> --format=json`: `absent` when it answers
      `NOT_FOUND` or its `lifecycleState` is `DELETE_REQUESTED` (nothing else is read
      then); it must be `ACTIVE`; a label `aleogr-project` or `aleogr-environment` that
      is not the project or the environment is a finding;
   2. `gcloud services list --enabled`: an enabled API that is neither in `services`
      nor in GOOGLE_OWN_SERVICES (the 27 that Google enables by itself or as
      dependencies: PROVIDER-FACTS, "The enabled services of an environment's GCP
      project") is a finding;
   3. `gcloud storage buckets list`: every bucket is a finding;
   4. `gcloud run services list` (gcp_deploy-list's read): a service that is not the
      tooling's by the three rules (tooling_component) is a finding;
   5. `gcloud iam service-accounts list`: an account that is not `<project>-<component>`,
      `<project>-ci`, `<number>-compute@developer.gserviceaccount.com` or
      `<projectId>@appspot.gserviceaccount.com` is a finding;
   6. `gcloud artifacts repositories list --location=all`: a repository that is not
      `<project>` in `region` is a finding (both read from `name` alone);
   7. `gcloud iam workload-identity-pools list`: a pool that is not `github` is a
      finding (one whose `state` is `DELETED` is absent; the pool is the last segment
      of `name`); when `github` is there, `providers list` of it: a provider that is not
      `github` is a finding;
   8. `gcloud projects get-iam-policy <sharedProjectId>`: a member
      `serviceAccount:...@<projectId>.iam.gserviceaccount.com` in any binding keeps the
      project (the evidence of stage 6.1c-1, a role on the shared platform, is never
      deleted before what it points at). Without `sharedProjectId` the read is not made
      and the project is kept.
   A read whose API is not enabled (read 2 says so) is not made: the kind is absent
   (3: no Cloud Storage API; 4: `run.googleapis.com`; 5 and 7: `iam.googleapis.com`;
   6: `artifactregistry.googleapis.com`). A read that fails, or whose answer is not
   understood, ends the result `failed`, at once, with nothing removed. An empty answer
   is never read as "nothing there", but for the buckets' `[]`.
3. The state: `absent`; `blocked` (a finding); `kept` (no finding, and read 8 found a
   role or was not made); `removable` (nothing found). With mode=apply, only on
   `removable`: `gcloud projects delete <id> --quiet`, through ctx.write, after the
   command passed this skill's allowlist of writes (checked in both modes), then
   `projects describe` again: `removed` on `DELETE_REQUESTED`, otherwise `failed`, with
   Google's first line when the delete itself was refused.
4. The status: `would-remove` (removable, mode=plan), `removed`, `blocked`, `failed`,
   or `unchanged` (absent, kept).

Outputs: `projectId`, `state`, `findings` ([{"kind", "name"}], a repository's with its
`location`) and `sharedRoles` (true, false, or null when read 8 was not made).

Known limit (the plan of stage 6.1c-2): a dataset, a topic or a Datastore database made
by hand in the project is not seen and goes with it; Google keeps the project 30 days.

The answer names the environment's own project id and what the check found in it, and
nothing else of what Google answers but the first line of a refused delete, with any
e-mail address and the shared project's id taken out: never an account's address, a
member, a label's value, never the shared project's id."""

import importlib.util
import json
import os
import re
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "environment-remove"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply deletes the GCP project, through ctx.write only

SKILL = "gcp_environment-remove"
COST = {"fixed": False, "notes": "deleting a GCP project has no charge"}
REQUIRED = ("projectId", "project", "environment", "region", "services")
ARGUMENTS = REQUIRED + ("sharedProjectId", "mode")
KEPT_DAYS = 30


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

# The services that Google enables in an environment's GCP project by itself or as
# dependencies of the tooling's: the 35 seen in the reference project on 2026-12-04, less
# the tooling's eight (PROVIDER-FACTS, organizations). All `<name>.googleapis.com`.
GOOGLE_OWN_SERVICES = tuple(n + ".googleapis.com" for n in (
    "analyticshub", "apptopology", "backupdr", "bigquery", "bigqueryconnection",
    "bigquerydatapolicy", "bigquerydatatransfer", "bigquerymigration",
    "bigqueryreservation", "bigquerystorage", "cloudapis", "cloudtrace",
    "containerregistry", "dataform", "dataplex", "datastore", "logging", "monitoring",
    "pubsub", "servicemanagement", "servicenetworking", "serviceusage", "sql-component",
    "storage", "storage-api", "storage-component", "telemetry"))

# The API each read needs: the read is made only when one of them is enabled.
STORAGE_APIS = ("storage.googleapis.com", "storage-api.googleapis.com",
                "storage-component.googleapis.com")
RUN_API = "run.googleapis.com"
IAM_API = "iam.googleapis.com"
REGISTRY_API = "artifactregistry.googleapis.com"

ENVIRONMENTS = common.ENVIRONMENTS
POOL = "github"
PROVIDER_NAME = "github"
CI = "ci"

# The states.
REMOVABLE, BLOCKED, KEPT, ABSENT, REMOVED, FAILED = ("removable", "blocked", "kept", "absent",
                                                     "removed", "failed")
# The kinds of finding.
LABEL, API, BUCKET, SERVICE, ACCOUNT, REPOSITORY, POOL_KIND, PROVIDER_KIND = (
    "label", "api", "bucket", "service", "account", "repository", "pool", "provider")

_SERVICE_NAME = re.compile(r"[a-z0-9][a-z0-9.-]*\.googleapis\.com")
_BUCKET = re.compile(r"[a-z0-9][a-z0-9._-]{1,220}")
_LOCAL = re.compile(r"[a-z0-9][a-z0-9._-]{0,99}")
_SEGMENT = r"[a-z0-9][a-z0-9-]{0,62}"
_REPOSITORY = re.compile(r"projects/([a-z][a-z0-9-]{4,28}[a-z0-9])/locations/(" + _SEGMENT
                         + ")/repositories/(" + _SEGMENT + ")")
_POOL = re.compile(r"projects/[a-z0-9-]{1,30}/locations/global/workloadIdentityPools/("
                   + _SEGMENT + ")")
_POOL_PROVIDER = re.compile(r"projects/[a-z0-9-]{1,30}/locations/global/workloadIdentityPools/"
                            + _SEGMENT + "/providers/(" + _SEGMENT + ")")
_EMAIL = re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+")

ENVIRONMENT_FORM = "environment must be dev, hom or prd."
PROJECT_ID_FORM = ("projectId is not the GCP project of the environment %s of the project %s "
                   "(aleogr-%s-%s-<random>).")
SERVICES_FORM = ("services must be API names separated by , each ending with "
                 ".googleapis.com, with no empty name.")
SHARED_SAME = "sharedProjectId is the project itself: the shared project is never removed."
UNUSABLE = ("The GCP project %s cannot be removed with these arguments: the delete command "
            "is not one this skill may run.")

FINDING_LINES = {
    LABEL: "The GCP project does not have the label %s that the tooling gave it.",
    API: "The GCP project has the API %s enabled, which the tooling did not enable.",
    BUCKET: "The GCP project holds the bucket %s, which the tooling did not make.",
    SERVICE: "The GCP project holds the service %s, which the tooling did not make.",
    ACCOUNT: "The GCP project holds the account %s, which the tooling did not make.",
    REPOSITORY: ("The GCP project holds the image repository %s in %s, which the tooling did "
                 "not make."),
    POOL_KIND: ("The GCP project holds the workload identity pool %s, which the tooling did "
                "not make."),
    PROVIDER_KIND: ("The GCP project holds the provider %s of the workload identity pool "
                    "github, which the tooling did not make."),
}
BLOCKED_LINE = ("The GCP project %s is not removed: it holds what this tooling did not make, "
                "and needs attention.")
KEPT_LINE = ("The GCP project stays until the roles of its accounts on the shared platform "
             "are removed.")
KEPT_NO_SHARED = ("The GCP project stays: the shared project was not given, so the roles of "
                  "its accounts on the shared platform were not read.")
NOT_FOUND_LINE = "The GCP project %s does not exist."
DELETING_LINE = ("The GCP project %s is already being deleted: Google keeps it for 30 days "
                 "from its delete.")
WOULD = ("A run with mode=apply would delete the GCP project %s, with every service, account "
         "and image in it.")
REMOVED_LINE = "Removed the GCP project %s."
UNDELETE_LINE = ("Google keeps the GCP project %s for 30 days: gcloud projects undelete %s "
                 "brings it back in that time. An environment declared again gets a new GCP "
                 "project.")
READ_FAILED = ("The %s of the GCP project %s could not be read; nothing was removed. Check "
               "that the active gcloud account is signed in and may read them.")
PROJECT_UNREAD = ("The GCP project %s could not be read; nothing was removed. Check that the "
                  "active gcloud account is signed in and may read it.")
SHARED_UNREAD = ("The access policy of the shared project could not be read; nothing was "
                 "removed. Check that the active gcloud account may read it.")
NOT_UNDERSTOOD = ("The answer about the %s of the GCP project %s could not be understood; "
                  "nothing was removed.")
DELETE_REFUSED = "The GCP project %s could not be removed: %s."
STILL_LINE = ("The delete of the GCP project %s ended well, but the project is not read as "
              "being deleted. A plan shows its state.")
NOT_CONFIRMED = ("The delete of the GCP project %s ran, but the project could not be read "
                 "again. A plan shows its state.")

AGAIN = "then run gcp_environment-remove again with the same arguments"
HOW_FAILED = ("read the state (gcp_environment-remove with the same arguments and mode=plan), "
              "fix what the answer names, " + AGAIN)
HOW_BLOCKED = ("look at what the answer names in the GCP project %s: this tooling never "
               "removes a GCP project that holds something it did not make")
HOW_KEPT = ("remove the roles of the project's accounts on the shared platform "
            "(/aleogr:project-plan shows them), " + AGAIN)
HOW_NO_SHARED = "run gcp_environment-remove again with sharedProjectId"


# ---------------------------------------------------------------------------
# Arguments


def validate(args):
    """(problems, services): the sentences of every rule broken, one per line."""
    problems = []
    for key in args:
        if key not in ARGUMENTS:
            problems.append("%s is not an argument of gcp_environment-remove." % key)
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    project_id = args.get("projectId") or ""
    project = args.get("project") or ""
    environment = args.get("environment") or ""
    region = args.get("region") or ""
    ids_ok = bool(project_id and project and environment)
    if project_id and not L._PROJECT_ID.fullmatch(project_id):
        problems.append("projectId is not a GCP project id.")
        ids_ok = False
    if project and not L._PROJECT.fullmatch(project):
        problems.append(L.PROJECT_FORM)
        ids_ok = False
    if environment and environment not in ENVIRONMENTS:
        problems.append(ENVIRONMENT_FORM)
        ids_ok = False
    if region and not L._REGION.fullmatch(region):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
    if ids_ok and common.environment_of(project_id, project) != environment:
        problems.append(PROJECT_ID_FORM % (environment, project, environment, project))
    services = []
    if args.get("services"):
        names = args["services"].split(",")
        if any(not _SERVICE_NAME.fullmatch(n) for n in names):
            problems.append(SERVICES_FORM)
        else:
            services = names
    shared = args.get("sharedProjectId")
    if shared is not None:
        if not L._PROJECT_ID.fullmatch(shared):
            problems.append("sharedProjectId is not a GCP project id.")
        elif shared == project_id:
            problems.append(SHARED_SAME)
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        problems.append("mode must be plan or apply.")
    return problems, services


# ---------------------------------------------------------------------------
# Commands


def describe_command(project_id):
    return ["gcloud", "projects", "describe", project_id, "--format=json"]


def services_command(project_id):
    return ["gcloud", "services", "list", "--enabled", "--project=%s" % project_id,
            "--format=value(config.name)"]


def buckets_command(project_id):
    return ["gcloud", "storage", "buckets", "list", "--project=%s" % project_id,
            "--format=json"]


def run_services_command(project_id, region):
    """The read of every Cloud Run service of the project (gcp_deploy-list's)."""
    return L.list_command(project_id, region)


def accounts_command(project_id):
    return L.accounts_command(project_id)


def repositories_command(project_id):
    return ["gcloud", "artifacts", "repositories", "list", "--project=%s" % project_id,
            "--location=all", "--format=json"]


def pools_command(project_id):
    return ["gcloud", "iam", "workload-identity-pools", "list", "--location=global",
            "--project=%s" % project_id, "--format=json"]


def providers_command(project_id):
    return ["gcloud", "iam", "workload-identity-pools", "providers", "list",
            "--workload-identity-pool=%s" % POOL, "--location=global",
            "--project=%s" % project_id, "--format=json"]


def shared_policy_command(shared):
    return ["gcloud", "projects", "get-iam-policy", shared, "--format=json"]


def delete_command(project_id):
    """The one write: the delete of the GCP project, asking nothing."""
    return ["gcloud", "projects", "delete", project_id, "--quiet"]


# ---------------------------------------------------------------------------
# The check


def _json(text):
    """The JSON of an answer; None for an empty answer or one that is not JSON: what
    decides a delete is never read from nothing."""
    if not text.strip():
        return None
    try:
        return json.loads(text)
    except ValueError:
        return None


def _objects(text):
    """The JSON list of objects of an answer, or None."""
    data = _json(text)
    if not isinstance(data, list) or not all(isinstance(x, dict) for x in data):
        return None
    return data


def finding(kind, name, **more):
    f = {"kind": kind, "name": name}
    f.update(more)
    return f


def finding_line(f):
    if f["kind"] == REPOSITORY:
        return FINDING_LINES[REPOSITORY] % (f["name"], f["location"])
    return FINDING_LINES[f["kind"]] % f["name"]


class Unread(Exception):
    """A read that failed or whose answer was not understood: its sentence."""

    def __init__(self, sentence):
        Exception.__init__(self, sentence)
        self.sentence = sentence


def read_project(ctx, project_id):
    """(ABSENT, why) with why NOT_FOUND_LINE or DELETING_LINE; or (the project's object,
    None) for one that is ACTIVE. Unread otherwise."""
    c = ctx.read(describe_command(project_id))
    if not c.ok:
        if "NOT_FOUND" in c.text:
            return ABSENT, NOT_FOUND_LINE
        raise Unread(PROJECT_UNREAD % project_id)
    data = _json(c.out)
    if not isinstance(data, dict) or data.get("projectId") != project_id:
        raise Unread(NOT_UNDERSTOOD % ("state", project_id))
    state = data.get("lifecycleState")
    if state == "DELETE_REQUESTED":
        return ABSENT, DELETING_LINE
    number = data.get("projectNumber")
    if state != "ACTIVE" or not isinstance(number, str) or not number.isdigit():
        raise Unread(NOT_UNDERSTOOD % ("state", project_id))
    return data, None


def label_findings(data, project, environment):
    labels = data.get("labels")
    labels = labels if isinstance(labels, dict) else {}
    found = []
    for key, value in (("aleogr-project", project), ("aleogr-environment", environment)):
        if labels.get(key) != value:
            found.append(finding(LABEL, "%s=%s" % (key, value)))
    return found


def read_enabled(ctx, project_id):
    """The enabled APIs of the project, as a list. Unread for a failed read, a name that
    is not an API's, or no API at all (a project of the tooling's always has some)."""
    c = ctx.read(services_command(project_id))
    if not c.ok:
        raise Unread(READ_FAILED % ("enabled APIs", project_id))
    names = [line.strip() for line in c.out.splitlines() if line.strip()]
    if not names or any(not _SERVICE_NAME.fullmatch(n) for n in names):
        raise Unread(NOT_UNDERSTOOD % ("enabled APIs", project_id))
    return names


def api_findings(enabled, services):
    known = set(services) | set(GOOGLE_OWN_SERVICES)
    return [finding(API, n) for n in sorted(set(enabled)) if n not in known]


def _list(ctx, argv, what, project_id):
    c = ctx.read(argv)
    if not c.ok:
        raise Unread(READ_FAILED % (what, project_id))
    data = _objects(c.out)
    if data is None:
        raise Unread(NOT_UNDERSTOOD % (what, project_id))
    return data


def bucket_findings(ctx, project_id):
    found = []
    for b in _list(ctx, buckets_command(project_id), "buckets", project_id):
        name = b.get("name")
        if not isinstance(name, str) or not _BUCKET.fullmatch(name):
            raise Unread(NOT_UNDERSTOOD % ("buckets", project_id))
        found.append(finding(BUCKET, name))
    return sorted(found, key=lambda f: f["name"])


def service_findings(ctx, args):
    project_id, project = args["projectId"], args["project"]
    c = ctx.read(run_services_command(project_id, args["region"]))
    if not c.ok:
        raise Unread(READ_FAILED % ("Cloud Run services", project_id))
    services = L.parse_services(c.out) if c.out.strip() else None
    if services is None:
        raise Unread(NOT_UNDERSTOOD % ("Cloud Run services", project_id))
    return [finding(SERVICE, name) for name in sorted(services)
            if L.tooling_component(services[name], project, args["environment"],
                                   project_id) is None]


def account_is_known(email, project, project_id, number):
    """The account is the tooling's (`<project>-<component>` or `<project>-ci`, of this
    project) or one of Google's two default ones of this project."""
    suffix = "@%s.iam.gserviceaccount.com" % project_id
    if email.endswith(suffix):
        local = email[:-len(suffix)]
        return (local == "%s-%s" % (project, CI)
                or common.component_of_service(local, project) is not None)
    return email in ("%s-compute@developer.gserviceaccount.com" % number,
                     "%s@appspot.gserviceaccount.com" % project_id)


def account_findings(ctx, args, number):
    project_id = args["projectId"]
    found = []
    for a in _list(ctx, accounts_command(project_id), "service accounts", project_id):
        email = a.get("email")
        local = email.split("@", 1)[0] if isinstance(email, str) else ""
        if not _LOCAL.fullmatch(local):
            raise Unread(NOT_UNDERSTOOD % ("service accounts", project_id))
        if not account_is_known(email, args["project"], project_id, number):
            # The account's id alone, never its address.
            found.append(finding(ACCOUNT, local))
    return sorted(found, key=lambda f: f["name"])


def repository_findings(ctx, args):
    project_id = args["projectId"]
    found = []
    for r in _list(ctx, repositories_command(project_id), "image repositories", project_id):
        m = _REPOSITORY.fullmatch(r.get("name") if isinstance(r.get("name"), str) else "")
        if m is None or m.group(1) != project_id:
            raise Unread(NOT_UNDERSTOOD % ("image repositories", project_id))
        location, name = m.group(2), m.group(3)
        if name != args["project"] or location != args["region"]:
            found.append(finding(REPOSITORY, name, location=location))
    return sorted(found, key=lambda f: (f["name"], f["location"]))


def _live_names(items, pattern):
    """The last segment of the `name` of each item whose `state` is not DELETED; None
    when a name is not of the pattern."""
    names = []
    for item in items:
        m = pattern.fullmatch(item.get("name") if isinstance(item.get("name"), str) else "")
        if m is None:
            return None
        if item.get("state") != "DELETED":
            names.append(m.group(1))
    return names


def pool_findings(ctx, project_id):
    pools = _live_names(_list(ctx, pools_command(project_id), "workload identity pools",
                              project_id), _POOL)
    if pools is None:
        raise Unread(NOT_UNDERSTOOD % ("workload identity pools", project_id))
    found = [finding(POOL_KIND, p) for p in sorted(set(pools)) if p != POOL]
    if POOL in pools:
        what = "providers of the workload identity pool github"
        providers = _live_names(_list(ctx, providers_command(project_id), what, project_id),
                                _POOL_PROVIDER)
        if providers is None:
            raise Unread(NOT_UNDERSTOOD % (what, project_id))
        found += [finding(PROVIDER_KIND, p) for p in sorted(set(providers))
                  if p != PROVIDER_NAME]
    return found


def holds_a_role(policy, project_id):
    """A service account of `project_id` is a member of a binding of the policy."""
    suffix = "@%s.iam.gserviceaccount.com" % project_id
    bindings = policy.get("bindings")
    for b in bindings if isinstance(bindings, list) else []:
        members = b.get("members") if isinstance(b, dict) else None
        for m in members if isinstance(members, list) else []:
            if isinstance(m, str) and m.startswith("serviceAccount:") and m.endswith(suffix):
                return True
    return False


def shared_roles(ctx, shared, project_id):
    """Whether an account of the project holds a role on the shared project."""
    c = ctx.read(shared_policy_command(shared))
    policy = _json(c.out) if c.ok else None
    if not isinstance(policy, dict):
        raise Unread(SHARED_UNREAD)
    bindings = policy.get("bindings")
    if bindings is not None and not isinstance(bindings, list):
        raise Unread(SHARED_UNREAD)
    return holds_a_role(policy, project_id)


class Check(object):
    """What the reads found: the state, the findings, and the lines of the answer."""

    def __init__(self):
        self.state = None
        self.findings = []
        self.shared_roles = None  # None: read 8 was not made
        self.absent_line = None


def check(ctx, args, services):
    """The eight reads, in order. A Check; Unread for a read that failed."""
    project_id, project = args["projectId"], args["project"]
    k = Check()
    data, why = read_project(ctx, project_id)
    if data == ABSENT:
        k.state, k.absent_line = ABSENT, why % project_id
        return k
    k.findings += label_findings(data, project, args["environment"])
    enabled = read_enabled(ctx, project_id)
    k.findings += api_findings(enabled, services)
    if any(n in enabled for n in STORAGE_APIS):
        k.findings += bucket_findings(ctx, project_id)
    if RUN_API in enabled:
        k.findings += service_findings(ctx, args)
    if IAM_API in enabled:
        k.findings += account_findings(ctx, args, data["projectNumber"])
    if REGISTRY_API in enabled:
        k.findings += repository_findings(ctx, args)
    if IAM_API in enabled:
        k.findings += pool_findings(ctx, project_id)
    shared = args.get("sharedProjectId")
    if shared is not None:
        k.shared_roles = shared_roles(ctx, shared, project_id)
    if k.findings:
        k.state = BLOCKED
    elif k.shared_roles is not False:
        k.state = KEPT
    else:
        k.state = REMOVABLE
    return k


# ---------------------------------------------------------------------------
# The result


def outputs(project_id=None, state=None, findings=(), roles=None):
    return {"projectId": project_id, "state": state, "findings": [dict(f) for f in findings],
            "sharedRoles": roles}


def item(reason, how):
    return {"item": "project", "reason": reason, "how": how}


def first_line(c, shared):
    """The first line of Google's answer to a refused delete, without gcloud's own
    prefix, with any e-mail address and the shared project's id taken out."""
    for line in c.text.splitlines():
        line = line.strip()
        if not line:
            continue
        line = re.sub(r"^ERROR:\s*(\([^)]*\)\s*)?", "", line)
        line = _EMAIL.sub("<account>", line)
        if shared:
            line = line.replace(shared, "<shared project id>")
        line = line.rstrip(".").strip()
        return line[:300] or "no reason was given"
    return "no reason was given"


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE
    problems, services = validate(args)
    if problems:
        return ctx.result("failed", outputs(), cost=dict(COST), lines=problems,
                          mode=shown_mode)
    project_id, project = args["projectId"], args["project"]
    shared = args.get("sharedProjectId")
    # The write, checked against the allowlist in both modes.
    if common.write_refusal(SKILL, delete_command(project_id), root=ctx.root):
        return ctx.result("failed", outputs(), cost=dict(COST), lines=[UNUSABLE % project_id],
                          mode=shown_mode)

    def failed(lines, k=None):
        return ctx.result("failed", outputs(project_id, FAILED, k.findings if k else (),
                                            k.shared_roles if k else None),
                          pending=[item(FAILED, HOW_FAILED)], cost=dict(COST), lines=lines,
                          mode=shown_mode)

    try:
        k = check(ctx, args, services)
    except Unread as e:
        return failed([e.sentence])

    if k.state == ABSENT:
        return ctx.result("unchanged", outputs(project_id, ABSENT), cost=dict(COST),
                          lines=[k.absent_line], mode=shown_mode)
    # The project's labels are not repeated: one that is not the declaration's is a
    # finding, and its value is never printed.
    resources = [{"type": "project", "id": project_id, "name": project}]
    lines = [finding_line(f) for f in k.findings]
    out = outputs(project_id, k.state, k.findings, k.shared_roles)
    held = [KEPT_LINE] if k.shared_roles else ([KEPT_NO_SHARED] if shared is None else [])
    if k.state == BLOCKED:
        return ctx.result("blocked", out, resources=resources,
                          pending=[item(BLOCKED, HOW_BLOCKED % project_id)], cost=dict(COST),
                          lines=lines + [BLOCKED_LINE % project_id] + held, mode=shown_mode)
    if k.state == KEPT:
        how = HOW_KEPT if k.shared_roles else HOW_NO_SHARED
        return ctx.result("unchanged", out, resources=resources,
                          pending=[item("manual", how)], cost=dict(COST), lines=held,
                          mode=shown_mode)
    if mode != "apply":
        return ctx.result("would-remove", out, resources=resources, cost=dict(COST),
                          lines=[WOULD % project_id], mode=shown_mode)

    # mode=apply, removable: the delete, then the project read again, which decides.
    c = ctx.write(delete_command(project_id))
    after = ctx.read(describe_command(project_id))
    data = _json(after.out) if after.ok else None
    deleting = (isinstance(data, dict) and data.get("projectId") == project_id
                and data.get("lifecycleState") == "DELETE_REQUESTED")
    if deleting:
        return ctx.result("removed", outputs(project_id, REMOVED, (), k.shared_roles),
                          resources=resources, cost=dict(COST),
                          lines=[REMOVED_LINE % project_id,
                                 UNDELETE_LINE % (project_id, project_id)], mode=shown_mode)
    if not c.ok:
        sentence = DELETE_REFUSED % (project_id, first_line(c, shared))
    elif isinstance(data, dict):
        sentence = STILL_LINE % project_id
    else:
        sentence = NOT_CONFIRMED % project_id
    return failed([sentence], k)

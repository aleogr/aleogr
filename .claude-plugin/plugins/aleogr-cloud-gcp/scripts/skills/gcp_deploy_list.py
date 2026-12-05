"""gcp_deploy-list: every Cloud Run service of a GCP project in a region, each told as
the tooling's or not. Read-only.

The rules are this module's, pinned by its unit tests (tests/unit/test_gcp_deploy_list.py)
and its scenarios (deploy-list-*).

1. One read: `gcloud run services list --region=... --project=... --format=json`. Its
   answer must be a JSON list of service objects, each with `metadata.name` (a Cloud Run
   service's name: lowercase letters, digits and hyphens, starting with a letter, not
   ending with a hyphen, at most 63), no name twice; an empty list is a project with no
   service. Anything else ends the result `failed`, with `services` null and never an
   empty list: an answer that is not JSON or not a list, an item that is not a service
   object, a name outside the pattern or twice, a read that exits with an error.
2. A service is **the tooling's** only by the three rules of the design (tooling_component):
   its name is `<project>-<component>`, the component a name by the rule of component
   names; its labels `aleogr-project`, `aleogr-environment` and `aleogr-component` are
   the project, the environment that `projectId` names and the component (the other
   labels are not looked at: Google adds `cloud.googleapis.com/location` to every
   service); and it runs as the account `<project>-<component>@<projectId>.iam.gserviceaccount.com`.
   One rule broken: not the tooling's.
3. `database`: a setting `DB_USER` is present in a container of the service.
4. `publicMembers` is read only for a service that is not the tooling's, by `gcloud run
   services get-iam-policy`: true when `allUsers` or `allAuthenticatedUsers` is bound to
   any role. A policy that cannot be read is null, the service is named in
   `policyUnread` and its line says so; the list is still `unchanged`. For a service of
   the tooling's it is null: gcp_deploy-describe reads those.
5. Only with `accounts=yes` (stage 6.1c-1), a second read, `gcloud iam service-accounts
   list --project=... --format=json`, and the output `accounts`: the accounts of the GCP
   project named `<project>-<component>` (the rule of component names, as a service's;
   `<project>-ci` excluded) that no service of the list has the name of, sorted, each
   `{"name", "component"}`; any other account is not named. A list that fails or is not
   understood ends `failed`, with `accounts` null. Without the argument the output has
   no `accounts` and the read does not run.

The answer and the block hold the services' names and the components, and nothing else
of what Google answers: never an account, a label's value, a setting's value, a member or
an error text."""

import json
import re

import aleogr_common as common

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "deploy-list"
RESULT_MODE = "plan"  # the skill has no mode: its block always says plan

REQUIRED = ("projectId", "project", "region")
CI = "ci"

_PROJECT_ID = re.compile(r"[a-z][a-z0-9-]{4,28}[a-z0-9]")
_PROJECT = re.compile(r"[a-z](?:[a-z0-9-]{0,12}[a-z0-9])?")
_REGION = re.compile(r"[a-z]+(?:-[a-z]+)+[0-9]+")
# A Cloud Run service's name, as the list may hold one made by hand.
_ANY_SERVICE = re.compile(r"[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?")

OPEN_MEMBERS = ("allUsers", "allAuthenticatedUsers")
DB_SETTING = "DB_USER"

PROJECT_FORM = ("project must have 1 to 14 lowercase letters, digits and hyphens, starting "
                "with a letter and not ending with a hyphen.")
PROJECT_ID_FORM = ("projectId is not the GCP project of an environment of the project %s "
                   "(aleogr-<environment>-%s-<random>).")
UNUSABLE = "the services cannot be read by this tooling: the read is not one it may run."
READ_FAILED = ("The Cloud Run services of %s could not be read in %s. Check that the Cloud "
               "Run API is enabled there and that the active gcloud account is signed in and "
               "may read its services.")
ANSWER_FAILED = ("The answer about the Cloud Run services of %s in %s could not be "
                 "understood. Nothing of it is shown.")
NONE_LINE = "%s has no Cloud Run service in %s."
TOOLING_LINE = "The service %s is this tooling's, of the component %s."
OTHER_LINE = "The service %s is not this tooling's."
OPEN_LINE = "It lets in everyone (allUsers or allAuthenticatedUsers)."
POLICY_UNREAD = "Its access policy could not be read."
ACCOUNT_LINE = "The account %s has no service: it is left from the component %s."
ACCOUNTS_FAILED = ("The service accounts of %s could not be read. Check that the active gcloud "
                   "account may read them.")


def list_command(project_id, region):
    return ["gcloud", "run", "services", "list", "--region=%s" % region,
            "--project=%s" % project_id, "--format=json"]


def policy_command(project_id, region, service):
    return ["gcloud", "run", "services", "get-iam-policy", service,
            "--project=%s" % project_id, "--region=%s" % region, "--format=json"]


def accounts_command(project_id):
    return ["gcloud", "iam", "service-accounts", "list", "--project=%s" % project_id,
            "--format=json"]


def validate(args):
    """(problems, environment): the sentences of every rule broken, one per line."""
    problems = []
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    project_id = args.get("projectId") or ""
    project = args.get("project") or ""
    region = args.get("region") or ""
    ok = bool(project_id and project)
    if project_id and not _PROJECT_ID.fullmatch(project_id):
        problems.append("projectId is not a GCP project id.")
        ok = False
    if project and not _PROJECT.fullmatch(project):
        problems.append(PROJECT_FORM)
        ok = False
    if region and not _REGION.fullmatch(region):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
    if "accounts" in args and args["accounts"] != "yes":
        problems.append("accounts must be yes.")
    environment = None
    if ok:
        environment = common.environment_of(project_id, project)
        if environment is None:
            problems.append(PROJECT_ID_FORM % (project, project))
    if not problems and common.read_refusal(list_command(project_id, region)):
        problems.append(UNUSABLE)
    return problems, environment


def _get(obj, *path):
    for key in path:
        if not isinstance(obj, dict):
            return None
        obj = obj.get(key)
    return obj


def _containers(svc):
    c = _get(svc, "spec", "template", "spec", "containers")
    return [x for x in c if isinstance(x, dict)] if isinstance(c, list) else []


def has_database(svc):
    """A setting DB_USER in a container of the service: a database component's."""
    for container in _containers(svc):
        env = container.get("env")
        if isinstance(env, list) and any(isinstance(e, dict) and e.get("name") == DB_SETTING
                                         for e in env):
            return True
    return False


def tooling_component(svc, project, environment, project_id):
    """The component of the service when it is the tooling's by the three rules (its
    name, its three labels, its account), else None."""
    name = _get(svc, "metadata", "name")
    component = common.component_of_service(name, project)
    if component is None:
        return None
    labels = _get(svc, "metadata", "labels")
    if not isinstance(labels, dict):
        return None
    if (labels.get("aleogr-project") != project
            or labels.get("aleogr-environment") != environment
            or labels.get("aleogr-component") != component):
        return None
    account = "%s@%s.iam.gserviceaccount.com" % (name, project_id)
    if _get(svc, "spec", "template", "spec", "serviceAccountName") != account:
        return None
    return component


def public_members(policy):
    """Whether allUsers or allAuthenticatedUsers is bound to any role of the policy."""
    bindings = policy.get("bindings") if isinstance(policy, dict) else None
    for b in bindings if isinstance(bindings, list) else []:
        members = b.get("members") if isinstance(b, dict) else None
        if isinstance(members, list) and any(m in OPEN_MEMBERS for m in members):
            return True
    return False


def parse_services(text):
    """{name: service object} from the read's standard output; None for anything that is
    not a JSON list of service objects, each named by the pattern, no name twice."""
    try:
        data = json.loads(text)
    except ValueError:
        return None
    if not isinstance(data, list):
        return None
    found = {}
    for item in data:
        if not isinstance(item, dict):
            return None
        name = _get(item, "metadata", "name")
        if not isinstance(name, str) or not _ANY_SERVICE.fullmatch(name) or name in found:
            return None
        found[name] = item
    return found


def read_policy(ctx, project_id, region, service):
    """The service's access policy (a dict), or None when it cannot be read."""
    c = ctx.read(policy_command(project_id, region, service))
    if not c.ok:
        return None
    if not c.out.strip():
        return {}
    try:
        data = json.loads(c.out)
    except ValueError:
        return None
    return data if isinstance(data, dict) else None


def parse_accounts(text, project_id):
    """The ids of the accounts of `project_id` from the read's standard output (an empty
    answer is no account); None for anything that is not a JSON list of objects."""
    if not text.strip():
        return []
    try:
        data = json.loads(text)
    except ValueError:
        return None
    if not isinstance(data, list):
        return None
    suffix = "@%s.iam.gserviceaccount.com" % project_id
    ids = []
    for item in data:
        if not isinstance(item, dict):
            return None
        email = item.get("email")
        if isinstance(email, str) and email.endswith(suffix):
            ids.append(email[:-len(suffix)])
    return ids


def left_accounts(ids, project, services):
    """[{"name", "component"}], sorted: the accounts `<project>-<component>` with no
    service of the same name, `<project>-ci` excluded."""
    left = []
    for name in sorted(set(ids)):
        component = common.component_of_service(name, project)
        if component is None or component == CI or name in services:
            continue
        left.append({"name": name, "component": component})
    return left


def run(args, ctx):
    problems, environment = validate(args)
    with_accounts = args.get("accounts") == "yes"

    def outputs(services, unread, accounts=None):
        """`services` null (never an empty list) when nothing is known of them."""
        o = {"services": services, "policyUnread": unread}
        if with_accounts:
            o["accounts"] = accounts
        return o

    if problems:
        return ctx.failed(problems, outputs(None, []))
    project_id, project, region = args["projectId"], args["project"], args["region"]
    c = ctx.read(list_command(project_id, region))
    if not c.ok:
        return ctx.failed(READ_FAILED % (project_id, region), outputs(None, []))
    found = parse_services(c.out)
    if found is None:
        return ctx.failed(ANSWER_FAILED % (project_id, region), outputs(None, []))

    services, unread, lines, resources = [], [], [], []
    for name in sorted(found):
        svc = found[name]
        component = tooling_component(svc, project, environment, project_id)
        entry = {"name": name, "component": component, "tooling": component is not None,
                 "database": has_database(svc), "publicMembers": None}
        resources.append({"type": "run-service",
                          "id": "%s/%s/%s" % (project_id, region, name), "name": name})
        if component is not None:
            lines.append(TOOLING_LINE % (name, component))
        else:
            lines.append(OTHER_LINE % name)
            policy = read_policy(ctx, project_id, region, name)
            if policy is None:
                unread.append(name)
                lines.append(POLICY_UNREAD)
            else:
                entry["publicMembers"] = public_members(policy)
                if entry["publicMembers"]:
                    lines.append(OPEN_LINE)
        services.append(entry)
    if not services:
        lines.append(NONE_LINE % (project_id, region))
    accounts = None
    if with_accounts:
        a = ctx.read(accounts_command(project_id))
        ids = parse_accounts(a.out, project_id) if a.ok else None
        if ids is None:
            return ctx.failed(lines + [ACCOUNTS_FAILED % project_id],
                              outputs(services, unread), resources=resources)
        accounts = left_accounts(ids, project, found)
        lines += [ACCOUNT_LINE % (x["name"], x["component"]) for x in accounts]
    return ctx.result("unchanged", outputs(services, unread, accounts),
                      resources=resources, lines=lines)

"""gcp_secret-describe: whether a secret of Secret Manager exists in a project and holds
an enabled version. Read-only.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_secret_describe.py) and its scenarios (secret-describe-*). Two
reads, in this order: the secret's container, then, only when it exists, its enabled
versions (at most one is listed). The value of a version is never read: this module
builds no `gcloud secrets versions access` command, and the read-only runner refuses
that command in this plugin whatever a module builds. Nothing of what gcloud answers is
printed: not its error text, not the secret's resource name (it holds the project's
number), not a version's name.

gcp_secret-setup uses read_state(), validate() and the two commands of this module."""

import json
import re

import aleogr_common as common

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "secret-describe"
RESULT_MODE = "plan"  # the skill has no mode: its block always says plan

# Matched in full (fullmatch): a `$` would let a final newline through.
_PROJECT_ID = re.compile(r"[a-z][a-z0-9-]{4,28}[a-z0-9]")
_SECRET = re.compile(r"[a-z][a-z0-9-]{0,62}")

MISSING = "missing"
EMPTY = "empty"
STORED = "stored"

UNUSABLE_NAME = ("secret is a name this tooling does not read: it is a word of the "
                 "command itself.")
MISSING_LINE = "The secret %s does not exist in %s."
API_OFF_LINE = ("The Secret Manager API is off in %s, so the secret %s is counted as "
                "missing.")
EMPTY_LINE = "The secret %s exists in %s and holds no enabled version: no value is stored."
STORED_LINE = ("The secret %s exists in %s and holds an enabled version. Its value was "
               "not read.")
READ_FAILED = ("The secret %s could not be read in %s. Check that the active gcloud "
               "account is signed in and may read the secrets of that project.")


def describe_command(project_id, name):
    return ["gcloud", "secrets", "describe", name, "--project=%s" % project_id,
            "--format=json"]


def versions_command(project_id, name):
    return ["gcloud", "secrets", "versions", "list", name, "--project=%s" % project_id,
            "--filter=state:ENABLED", "--limit=1", "--format=json"]


def validate(args):
    """None, or the one sentence of the first argument missing or wrong."""
    for key in ("projectId", "secret"):
        if not args.get(key):
            return "%s is missing." % key
    if not _PROJECT_ID.fullmatch(args["projectId"]):
        return "projectId is not a valid GCP project id."
    if not _SECRET.fullmatch(args["secret"]):
        return ("secret must have 1 to 63 lowercase letters, digits and hyphens, starting "
                "with a letter.")
    # A name such as `access` or `delete` makes a command no skill may run.
    for argv in (describe_command(args["projectId"], args["secret"]),
                 versions_command(args["projectId"], args["secret"])):
        if common.read_refusal(argv):
            return UNUSABLE_NAME
    return None


def api_off(text):
    """True when gcloud's error text says the API is not enabled in the project."""
    return ("SERVICE_DISABLED" in text
            or "has not been used in project" in text
            or "API [secretmanager.googleapis.com] not enabled" in text)


def _json(text):
    try:
        return json.loads(text)
    except ValueError:
        return None


def _labels(data):
    labels = data.get("labels")
    if not isinstance(labels, dict):
        return {}
    return dict((k, v) for k, v in labels.items()
                if isinstance(k, str) and isinstance(v, str))


class State(object):
    """What the two reads found. `secret` is MISSING, EMPTY, STORED or None (it could
    not be read); `off` is True when it is MISSING because the API is off; `labels` are
    the secret's own, when it exists."""

    def __init__(self, secret, off=False, labels=None):
        self.secret = secret
        self.off = off
        self.labels = labels or {}


def read_state(ctx, project_id, name):
    """The State of the secret `name` of `project_id`: one read, and a second one only
    when the secret exists."""
    c = ctx.read(describe_command(project_id, name))
    if not c.ok:
        text = c.text
        if api_off(text):
            return State(MISSING, off=True)
        if "PERMISSION_DENIED" in text:
            return State(None)
        if "NOT_FOUND" in text:
            return State(MISSING)
        return State(None)
    data = _json(c.out)
    full = data.get("name") if isinstance(data, dict) else None
    if not isinstance(full, str) or not full.endswith("/secrets/%s" % name):
        return State(None)
    labels = _labels(data)

    c = ctx.read(versions_command(project_id, name))
    if not c.ok:
        return State(None)
    versions = _json(c.out) if c.out.strip() else []
    if not isinstance(versions, list):
        return State(None)
    if not versions:
        return State(EMPTY, labels=labels)
    if any(isinstance(v, dict) and v.get("state") == "ENABLED" for v in versions):
        return State(STORED, labels=labels)
    return State(None)


def outputs(secret, name):
    return {"secret": secret, "name": name}


def resource(project_id, name, labels):
    return {"type": "secret", "id": "%s/%s" % (project_id, name), "name": name,
            "labels": dict(labels)}


def state_line(state, project_id, name):
    """The sentence of a State that was read."""
    if state.secret == MISSING:
        return (API_OFF_LINE % (project_id, name)) if state.off else (
            MISSING_LINE % (name, project_id))
    if state.secret == EMPTY:
        return EMPTY_LINE % (name, project_id)
    return STORED_LINE % (name, project_id)


def run(args, ctx):
    problem = validate(args)
    if problem:
        return ctx.failed(problem, outputs(None, None))
    project_id, name = args["projectId"], args["secret"]
    state = read_state(ctx, project_id, name)
    if state.secret is None:
        return ctx.failed(READ_FAILED % (name, project_id), outputs(None, name))
    resources = [] if state.secret == MISSING else [resource(project_id, name, state.labels)]
    return ctx.result("unchanged", outputs(state.secret, name), resources=resources,
                      lines=[state_line(state, project_id, name)])

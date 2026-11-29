"""gcp_secret-setup: create the empty container of a secret in Secret Manager when it is
missing (mode=apply), or say what a run would create (mode=plan, the default).

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_secret_setup.py) and its scenarios (secret-setup-*). The state is
read first, with the reads of gcp_secret-describe; the one write, `gcloud secrets
create`, runs only with mode=apply, only when the secret is missing, through ctx.write,
after the command passed this skill's allowlist of writes (checked in both modes, so a
plan never announces a write the apply refuses). After the create, and after a create
that answered that the secret already exists, the state is read again: nothing read
before the create is kept. A create refused because the API is off (or was enabled
moments ago and does not answer yet) ends `failed` with a sentence of its own and
`apiOff: true` in its outputs; this module does not wait: its caller does.

This module never adds, reads, disables or destroys a version, and builds no such
command. The value is stored by the owner, in a terminal, with the command of the item
`value`: it never passes through a skill. While no version is enabled the result
carries that item; a result that says `stored` never does."""

import importlib.util
import os
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "secret-setup"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply creates the empty secret, through ctx.write only

SKILL = "gcp_secret-setup"
COST = {"fixed": False,
        "notes": "free up to six active versions and ten thousand reads a month"}
LABELS = {"aleogr-platform": "shared"}


def _describe():
    """The module of gcp_secret-describe, loaded from its file under a name of its own
    (it works under the plugin's command and under the unit tests alike)."""
    name = "aleogr_cloud_gcp_secret_describe"
    if name not in sys.modules:
        path = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                            "gcp_secret_describe.py")
        spec = importlib.util.spec_from_file_location(name, path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[name] = module
        spec.loader.exec_module(module)
    return sys.modules[name]


D = _describe()

COST_LINE = ("A secret costs nothing here: Secret Manager is free up to six active "
             "versions and ten thousand reads a month.")
WHAT = ("the secret %s in %s, empty, with automatic replication and the label "
        "aleogr-platform=shared")
VALUE_LINE = ("No value is stored yet. The owner stores it by typing this command in a "
              "terminal and pasting the value at its prompt, then Enter and Ctrl-D; the "
              "value never passes through a skill:")
VALUE_LINE_PLAN = ("Once it exists, the owner stores the value by typing this command in "
                   "a terminal and pasting the value at its prompt, then Enter and "
                   "Ctrl-D; the value never passes through a skill:")
READ_FAILED = ("The secret %s could not be read in %s; nothing was changed. Check that "
               "the active gcloud account is signed in and may read the secrets of that "
               "project.")
CREATE_FAILED = ("The secret %s could not be created in %s; nothing was changed. Check "
                 "that the Secret Manager API is enabled there and that the active gcloud "
                 "account may create secrets in it.")
# The create refused because the API is off, or was enabled moments ago and does not
# answer yet (an enable takes a while to reach every part of Google Cloud). The result
# then carries `apiOff: true` in its outputs, so a caller that enabled the API in its
# own run can wait and try again (platform-apply does).
CREATE_API_OFF = ("The secret %s could not be created in %s because the Secret Manager "
                  "API is off there, or was enabled moments ago and does not answer yet; "
                  "nothing was changed. Wait a minute when it was just enabled, or enable "
                  "secretmanager.googleapis.com there, then run this again.")
APPEARED = "The secret was created by another run between the check and the create."
NOT_CONFIRMED = ("The create answered that the secret %s already exists in %s, but it "
                 "could not be read.")
CREATED_NOT_READ = "It could not be confirmed by reading it again."
# One fixed sentence for a create that this skill's allowlist of writes would refuse.
UNUSABLE = ("The secret cannot be created with these arguments: the create command is "
            "not one this skill may run; nothing was changed.")


def validate(args):
    """None, or the one sentence of the first argument missing or wrong."""
    problem = D.validate(args)
    if problem:
        return problem
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        return "mode must be plan or apply."
    return None


def create_command(project_id, name):
    return ["gcloud", "secrets", "create", name, "--project=%s" % project_id,
            "--replication-policy=automatic", "--labels=aleogr-platform=shared"]


def value_how(project_id, name):
    """The command the owner types to store the value (never run by a skill)."""
    return ('read -rs T && printf %%s "$T" | gcloud secrets versions add %s --project=%s '
            '--data-file=- ; unset T' % (name, project_id))


def value_item(project_id, name):
    return {"item": "value", "reason": "manual", "how": value_how(project_id, name)}


def _command_lines(first, project_id, name):
    return [first, "```bash", value_how(project_id, name), "```"]


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE

    def result(status, secret=None, name=None, resources=(), pending=(), lines=(),
               api_off=False):
        outputs = D.outputs(secret, name)
        if api_off:
            outputs["apiOff"] = True  # only on a create the API refused as off
        return ctx.result(status, outputs, resources=resources,
                          pending=pending, cost=dict(COST), lines=lines, mode=shown_mode)

    problem = validate(args)
    if problem:
        return result("failed", lines=[problem])
    project_id, name = args["projectId"], args["secret"]

    def found(state, status, first):
        """The result of a secret that exists (EMPTY or STORED), with `first` lines."""
        resources = [D.resource(project_id, name, state.labels)]
        if state.secret == D.STORED:
            return result(status, D.STORED, name, resources,
                          lines=first + [D.STORED_LINE % (name, project_id)])
        return result(status, D.EMPTY, name, resources,
                      pending=[value_item(project_id, name)],
                      lines=first + _command_lines(VALUE_LINE, project_id, name))

    # Step 1: the state.
    state = D.read_state(ctx, project_id, name)
    if state.secret is None:
        return result("failed", name=name, lines=[READ_FAILED % (name, project_id)])
    if state.secret != D.MISSING:
        return found(state, "unchanged",
                     ["The secret %s already exists in %s; nothing was changed."
                      % (name, project_id)])

    argv = create_command(project_id, name)
    if common.write_refusal(SKILL, argv, root=ctx.root):
        return result("failed", name=name, lines=[UNUSABLE])
    what = WHAT % (name, project_id)

    # Step 2: the plan ends here.
    if mode != "apply":
        return result("would-create", D.MISSING, name,
                      pending=[value_item(project_id, name)],
                      lines=[D.state_line(state, project_id, name), COST_LINE,
                             "A run with mode=apply would create %s." % what]
                      + _command_lines(VALUE_LINE_PLAN, project_id, name))

    # Step 3: create it.
    c = ctx.write(argv)
    if not c.ok:
        text = c.text
        if "ALREADY_EXISTS" not in text and "already exists" not in text:
            if D.api_off(text):
                return result("failed", name=name, api_off=True,
                              lines=[CREATE_API_OFF % (name, project_id)])
            return result("failed", name=name, lines=[CREATE_FAILED % (name, project_id)])
        after = D.read_state(ctx, project_id, name)
        if after.secret in (D.EMPTY, D.STORED):
            return found(after, "unchanged", [APPEARED])
        return result("failed", name=name, lines=[NOT_CONFIRMED % (name, project_id)])

    # Step 4: read it again; it was created, whatever this read shows.
    lines = [COST_LINE, "Created %s." % what]
    after = D.read_state(ctx, project_id, name)
    if after.secret == D.STORED:
        return found(after, "created", lines)
    if after.secret == D.EMPTY:
        return found(after, "created", lines)
    return result("created", D.EMPTY, name, [D.resource(project_id, name, LABELS)],
                  pending=[value_item(project_id, name)],
                  lines=lines + [CREATED_NOT_READ]
                  + _command_lines(VALUE_LINE, project_id, name))

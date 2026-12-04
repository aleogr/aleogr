"""gcp-cloud-sql_database-remove: an aleogr project's database of one environment on the
shared instance, copied to the copies bucket of the shared project, the copy read back,
then removed (mode=apply), or said (mode=plan, the default). The database is never
removed without its copy read back.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_cloud_sql_database_remove.py) and its scenarios
(database-remove-*).

1. `sharedProjectId` a GCP project id, `instance` an instance's name, `project` a
   project's name, `environment` dev, hom or prd. The database is `<project>_<environment>`
   (the project's `-` written `_`), as gcp-cloud-sql_database-create makes it: never
   `postgres`. Anything else is refused before any command runs.
2. The reads, in this order, in both modes:
   - the instance (`gcloud sql instances describe`, and its pending operations for
     ALWAYS with RUNNABLE, as gcp-cloud-sql_database-describe reads them): `running`,
     `stopped`, `starting`, `creating` or `unknown`; it also gives the instance's own
     account and its region, for the bucket;
   - only while it runs, the databases (`gcloud sql databases list`): the database
     `removable` or `absent`; otherwise `not-read` (a stopped instance refuses the list);
   - unless the database is `absent`, the copies bucket, judged by
     gcp-cloud-sql_copies-setup's own rules: `as declared` is required for the removal;
     otherwise the answer is `blocked`, with `The copies bucket of the shared project is
     not ready: run /aleogr:platform-plan, then /aleogr:platform-apply.`
3. mode=apply, through ctx.write only, each command checked against this skill's
   allowlist of writes in both modes first, only for a database `removable` with the
   bucket `as declared`: the copy (`gcloud sql export sql <instance>
   gs://<sharedProjectId>-aleogr-copies/<database>/<UTC time as YYYYMMDDTHHMMSSZ>.sql.gz
   --database=<database> --project=<sharedProjectId>`), then the copy read back (`gcloud
   storage objects describe`, its size above zero), then the delete (`gcloud sql
   databases delete ... --quiet`), then the databases listed again, which decides:
   `removed`, `absent` (gone though the delete failed) or `failed`. A copy that fails or
   cannot be read back ends `failed` with its sentence, and nothing after it runs: the
   database stays.
4. The answer of a removal: `copy` (the copy's path below the bucket), `keptUntil` (the
   day, 30 days after the copy, until which the bucket keeps it), and the two lines that
   bring it back, given as text for the owner, with `<shared project id>` left for them:
   `gcloud sql databases create <database> --instance=<instance> --project=<shared
   project id>`, then `gcloud sql import sql <instance> gs://<shared project
   id>-aleogr-copies/<copy> --database=<database> --project=<shared project id>`.
5. The status: plan `failed`, `blocked` (the bucket not ready, or the instance not
   running with mode=apply), `would-remove` or `unchanged`; apply `failed`, `blocked`,
   `removed` or `unchanged`.

The answer and the block never hold the shared project's id, the bucket's name or an
account."""

import datetime
import importlib.util
import json
import os
import re
import sys
import time

import aleogr_common as common

FAMILY = "db"
PROVIDER = "gcp-cloud-sql"
ACTION = "database-remove"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply copies then removes the database, through ctx.write only

PLUGIN = "aleogr-db-gcp-cloud-sql"
SKILL = "gcp-cloud-sql_database-remove"
COST = {"fixed": False, "notes": "a copy of a small database costs nothing measurable; it "
                                 "is kept 30 days"}
REQUIRED = ("sharedProjectId", "instance", "project", "environment")
ARGUMENTS = REQUIRED + ("mode",)
ENVIRONMENTS = ("dev", "hom", "prd")
KEPT_DAYS = 30

REMOVABLE, ABSENT, REMOVED, NOT_READ, FAILED = ("removable", "absent", "removed", "not-read",
                                                "failed")


def _sibling(name):
    """The module `name` of this plugin, loaded from its file under a name of its own
    (it works under the plugin's command and under the unit tests alike)."""
    key = "aleogr_db_%s" % name
    if key not in sys.modules:
        path = os.path.join(os.path.dirname(os.path.abspath(__file__)), name + ".py")
        spec = importlib.util.spec_from_file_location(key, path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[key] = module
        spec.loader.exec_module(module)
    return sys.modules[key]


C = _sibling("gcp_cloud_sql_copies_setup")

_PROJECT_ID = re.compile(r"[a-z][a-z0-9-]{4,28}[a-z0-9]")
_INSTANCE = re.compile(r"[a-z][a-z0-9-]{0,59}")
_PROJECT = re.compile(r"[a-z](?:[a-z0-9-]{0,12}[a-z0-9])?")
_REGION = re.compile(r"[a-z]+(?:-[a-z]+)+[0-9]+")

INSTANCE_FAILED = ("The instance %s of the shared project could not be read; nothing was "
                   "changed. Check that it exists and that the active gcloud account may read it.")
LIST_FAILED = ("The databases of the instance %s could not be read although it is running; "
               "nothing was changed.")
OPS_NOT_CHECKED = "Pending operations could not be checked."
NOT_READ_LINE = "The database %s was not read: the shared instance is %s."
ABSENT_LINE = "The database %s does not exist."
NOT_READY = ("The copies bucket of the shared project is not ready: run /aleogr:platform-plan, "
             "then /aleogr:platform-apply.")
WOULD = ("A run with mode=apply would copy the database %s to the copies bucket of the shared "
         "project, kept 30 days, read the copy back, then remove the database.")
COPY_FAILED = ("The copy of the database %s could not be made, so the database was not "
               "removed. Check that the instance may write to the copies bucket of the shared "
               "project (/aleogr:platform-plan).")
COPY_UNREAD = ("The copy of the database %s could not be read back in the copies bucket of the "
               "shared project, so the database was not removed.")
COPY_LINE = ("The copy of the database %s is %s in the copies bucket of the shared project, "
             "kept until %s.")
RESTORE = ("To bring it back, for the owner, in a terminal: make the database again, then "
           "import the copy:")
CREATE_LINE = "gcloud sql databases create %s --instance=%s --project=<shared project id>"
IMPORT_LINE = ("gcloud sql import sql %s gs://<shared project id>%s/%s --database=%s "
               "--project=<shared project id>")
REMOVED_LINE = "Removed the database %s."
GONE_LINE = ("The database %s is gone, though the delete of this run did not end well: it was "
             "read again and does not exist.")
STILL_LINE = ("The database %s is still there after its delete. Its copy is kept: a plan shows "
              "the state.")
NOT_CONFIRMED = ("The delete of the database %s ran, but the databases could not be read again. "
                 "Its copy is kept: a plan shows the state.")
UNUSABLE = ("The database %s cannot be copied or removed by this command with these values, "
            "so nothing was changed.")
NOTHING = "A run with mode=apply would change nothing."
CHANGED_NOTHING = "This run changed nothing."

AGAIN = "then run gcp-cloud-sql_database-remove again with the same arguments"
HOW_FAILED = ("read the state (gcp-cloud-sql_database-remove with the same arguments and "
              "mode=plan), fix what the answer names, " + AGAIN)
HOW_NOT_READY = "/aleogr:platform-plan, then /aleogr:platform-apply"
HOW_NOT_READ = "start the shared instance, " + AGAIN


# ---------------------------------------------------------------------------
# Arguments and commands


def validate(args):
    problems = []
    for key in args:
        if key not in ARGUMENTS:
            problems.append("%s is not an argument of %s." % (key, SKILL))
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    v = args.get("sharedProjectId")
    if v and not _PROJECT_ID.fullmatch(v):
        problems.append("sharedProjectId is not a GCP project id.")
    v = args.get("instance")
    if v and not _INSTANCE.fullmatch(v):
        problems.append("instance must have 1 to 60 lowercase letters, digits and hyphens, "
                        "starting with a letter.")
    v = args.get("project")
    if v and not _PROJECT.fullmatch(v):
        problems.append("project must have 1 to 14 lowercase letters, digits and hyphens, "
                        "starting with a letter and not ending with a hyphen.")
    v = args.get("environment")
    if v and v not in ENVIRONMENTS:
        problems.append("environment must be dev, hom or prd.")
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        problems.append("mode must be plan or apply.")
    return problems


def database_name(project, environment):
    return "%s_%s" % (project.replace("-", "_"), environment)


def now():
    """The time of the copy (unit tests replace it)."""
    return time.time()


def copy_names(when):
    """(the copy's path below the bucket without the database, the day it is kept until)."""
    t = datetime.datetime.fromtimestamp(when, datetime.timezone.utc)
    until = (t + datetime.timedelta(days=KEPT_DAYS)).strftime("%Y-%m-%d")
    return t.strftime("%Y%m%dT%H%M%SZ") + ".sql.gz", until


def object_of(shared, copy):
    return "%s/%s" % (C.bucket_of(shared), copy)


def list_command(shared, instance):
    return ["gcloud", "sql", "databases", "list", "--instance=%s" % instance,
            "--project=%s" % shared, "--format=value(name)"]


def export_command(shared, instance, database, copy):
    """The first write, as the plan of stage 6.1c-1 gives it."""
    return ["gcloud", "sql", "export", "sql", instance, object_of(shared, copy),
            "--database=%s" % database, "--project=%s" % shared]


def object_command(shared, copy):
    return ["gcloud", "storage", "objects", "describe", object_of(shared, copy),
            "--format=json"]


def delete_command(shared, instance, database):
    """The second write."""
    return ["gcloud", "sql", "databases", "delete", database, "--instance=%s" % instance,
            "--project=%s" % shared, "--quiet"]


# ---------------------------------------------------------------------------
# Reads


def _json(c):
    if not c.ok or not c.out.strip():
        return None
    try:
        data = json.loads(c.out)
    except ValueError:
        return None
    return data if isinstance(data, dict) else None


def read_instance(ctx, shared, instance):
    """(state, data, notes), or (None, None, []) for a read that failed."""
    data = _json(ctx.read(C.instance_command(shared, instance)))
    if data is None:
        return None, None, []
    settings = data.get("settings") if isinstance(data.get("settings"), dict) else {}
    policy = settings.get("activationPolicy")
    state = "unknown"
    if policy == "NEVER":
        state = "stopped"
    elif policy == "ALWAYS":
        state = {"RUNNABLE": "running", "PENDING_CREATE": "creating"}.get(data.get("state"),
                                                                          "starting")
    notes = []
    if state == "running":
        ops = ctx.read(["gcloud", "sql", "operations", "list", "--instance=%s" % instance,
                        "--project=%s" % shared, "--filter=status!=DONE", "--limit=10",
                        "--format=value(operationType,status)"])
        if not ops.ok:
            notes.append(OPS_NOT_CHECKED)
        elif any(line.split()[:1] == ["UPDATE"] for line in ops.out.splitlines()):
            state = "starting"
    return state, data, notes


def listed(ctx, shared, instance):
    """The names of the instance's databases, or None for a read that failed."""
    c = ctx.read(list_command(shared, instance))
    if not c.ok:
        return None
    return set(line.strip() for line in c.out.splitlines() if line.strip())


def copy_size(ctx, shared, copy):
    """The size of the copy read back, or None."""
    data = _json(ctx.read(object_command(shared, copy)))
    if data is None:
        return None
    try:
        return int(str(data.get("size")))
    except ValueError:
        return None


def bucket_state(ctx, shared, data):
    """(state of the copies bucket by gcp-cloud-sql_copies-setup's rules, or None, and the
    failed sentence)."""
    account = data.get("serviceAccountEmailAddress")
    region = data.get("region")
    if (not isinstance(account, str) or not C._CLOUD_SQL_SA.fullmatch(account)
            or not isinstance(region, str) or not _REGION.fullmatch(region)):
        return None, None
    state, _o, _differ, why = C.judge(ctx, {"sharedProjectId": shared, "region": region},
                                      account, C.lifecycle_rule(ctx))
    return state, why


# ---------------------------------------------------------------------------
# The run


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE
    o = {"database": None, "instanceState": None, "state": None, "copies": None,
         "copy": None, "keptUntil": None}
    problems = validate(args)
    if problems:
        return ctx.result("failed", o, cost=dict(COST), lines=problems, mode=shown_mode)
    shared, instance = args["sharedProjectId"], args["instance"]
    database = database_name(args["project"], args["environment"])
    o["database"] = database
    copy_file, until = copy_names(now())
    copy = "%s/%s" % (database, copy_file)

    def result(status, lines, pending=()):
        return ctx.result(status, dict(o), cost=dict(COST), lines=lines,
                          pending=list(pending), mode=shown_mode)

    def failed(lines):
        return result("failed", lines, [{"item": database, "reason": FAILED,
                                         "how": HOW_FAILED}])

    # Both writes, checked against the allowlist in both modes.
    for argv in (export_command(shared, instance, database, copy),
                 delete_command(shared, instance, database)):
        if common.write_refusal(SKILL, argv, root=ctx.root):
            return failed([UNUSABLE % database])

    state, data, notes = read_instance(ctx, shared, instance)
    if state is None:
        return failed([INSTANCE_FAILED % instance])
    o["instanceState"] = state
    lines = list(notes)
    if state == "running":
        names = listed(ctx, shared, instance)
        if names is None:
            return failed(lines + [LIST_FAILED % instance])
        o["state"] = REMOVABLE if database in names else ABSENT
    else:
        o["state"] = NOT_READ
    if o["state"] == ABSENT:
        lines.append(ABSENT_LINE % database)
        lines.append(CHANGED_NOTHING if mode == "apply" else NOTHING)
        return result("unchanged", lines)

    # The copies bucket: as declared, or nothing is copied or removed.
    copies, why = bucket_state(ctx, shared, data)
    o["copies"] = copies
    if copies is None and why:
        return failed(lines + [why])
    if copies != C.AS_DECLARED:
        if o["state"] == NOT_READ:
            lines.append(NOT_READ_LINE % (database, state))
        return result("blocked", lines + [NOT_READY], [
            {"item": "copies", "reason": "not ready", "how": HOW_NOT_READY}])

    if o["state"] == NOT_READ:
        lines.append(NOT_READ_LINE % (database, state))
        if mode == "apply":
            return result("blocked", lines, [
                {"item": "instance",
                 "reason": "The shared instance is %s: the database is copied and removed "
                           "only while it runs." % state, "how": HOW_NOT_READ}])
        return result("unchanged", lines)
    if mode != "apply":
        return result("would-remove", lines + [WOULD % database])

    # The copy, read back; only then the delete.
    if not ctx.write(export_command(shared, instance, database, copy)).ok:
        return failed(lines + [COPY_FAILED % database])
    size = copy_size(ctx, shared, copy)
    if size is None or size <= 0:
        return failed(lines + [COPY_UNREAD % database])
    o["copy"], o["keptUntil"] = copy, until
    told = [COPY_LINE % (database, copy, until), RESTORE,
            CREATE_LINE % (database, instance),
            IMPORT_LINE % (instance, common.COPIES_BUCKET_SUFFIX, copy, database)]
    d = ctx.write(delete_command(shared, instance, database))
    after = listed(ctx, shared, instance)
    if after is None:
        o["state"] = FAILED
        return failed(lines + [NOT_CONFIRMED % database] + told)
    if database in after:
        o["state"] = FAILED
        return failed(lines + [STILL_LINE % database] + told)
    o["state"] = REMOVED if d.ok else ABSENT
    return result("removed", lines + [REMOVED_LINE % database if d.ok else GONE_LINE % database]
                  + told)

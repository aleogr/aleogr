"""gcp-cloud-sql_copies-setup: the copies bucket of the shared project, where a database is
copied before it is removed (stage 6.1c-1): made when it is missing, with the instance's
own account allowed to write a copy and to read it back (mode=apply), or said as it is
(mode=plan, the default). It never changes or removes a bucket it finds.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_cloud_sql_copies_setup.py) and its scenarios (copies-setup-*).

1. `sharedProjectId` a GCP project id, `instance` an instance's name, `region` a Google
   Cloud region's name. Anything else is refused before any command runs.
2. The reads, in this order, in both modes:
   - the instance (`gcloud sql instances describe`), for its own service account
     (`serviceAccountEmailAddress`, `p<number>-<id>@gcp-sa-cloud-sql.iam.gserviceaccount.com`);
     it answers on a stopped instance too;
   - the bucket `gs://<sharedProjectId>-aleogr-copies` (`gcloud storage buckets
     describe`): absent when the read fails with `404` or `not found`; any other failure
     ends `failed`;
   - when it exists, the shared project's buckets (`gcloud storage buckets list
     --project=<sharedProjectId>`): a read that fails or is not a JSON list ends
     `failed`;
   - when it exists, its policy (`gcloud storage buckets get-iam-policy`).
3. The state:
   - `as declared`: among the shared project's buckets (a bucket name is global: a
     bucket of that name found by describe but absent from that list is another
     project's, `its project`), uniform access `true`,
     public access prevention `enforced`, `location` the region in capitals, the
     lifecycle rule exactly the plugin's (`scripts/copies-lifecycle.json`: objects
     deleted at 30 days), soft delete `0` or absent, no object versioning and no
     retention policy (either would keep a copy past 30 days), and the instance's
     account holding exactly `roles/storage.objectCreator`
     and `roles/storage.objectViewer`, each a binding of that one member with no
     condition;
   - `needs attention`: any setting different, any other member or role, a condition;
     the four bindings Google gives a new bucket (`roles/storage.legacyBucketOwner` and
     `roles/storage.legacyObjectOwner` to `projectEditor:` and `projectOwner:` of the
     shared project, `roles/storage.legacyBucketReader` and
     `roles/storage.legacyObjectReader` to its `projectViewer:`) are Google's, and
     accepted;
   - `missing`: the bucket does not exist, or it is as declared but for one or both of
     the instance's two roles (the creation of an earlier run whose binding was refused):
     the outputs' `missing` names what is missing.
4. mode=apply, through ctx.write only, each command checked against this skill's
   allowlist of writes in both modes first: on `missing`, the creation when the bucket is
   absent (`gcloud storage buckets create ... --soft-delete-duration=0
   --lifecycle-file=<the plugin's file>`), then each missing role (`gcloud storage buckets
   add-iam-policy-binding ... --format=none`), a binding refused because the bucket is
   not visible yet retried (at most 10 tries, 9 waits, through ctx.wait()); then the
   bucket and its policy are read again, and that read decides: `as declared` (status
   `updated`), or `failed`. On `as declared` nothing runs (`unchanged`); on `needs
   attention` nothing runs (`blocked`).

The answer and the block never hold the shared project's id, the bucket's name, an account, a member or an error text: the bucket is `the copies bucket of the shared
project`."""

import json
import re

import aleogr_common as common

FAMILY = "db"
PROVIDER = "gcp-cloud-sql"
ACTION = "copies-setup"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply makes the bucket and its two bindings, through ctx.write only

PLUGIN = "aleogr-db-gcp-cloud-sql"
SKILL = "gcp-cloud-sql_copies-setup"
COST = {"fixed": False,
        "notes": "an empty bucket costs nothing measurable; a copy is kept 30 days"}
ARGUMENTS = ("sharedProjectId", "instance", "region", "mode")
LIFECYCLE_FILE = ("scripts", "copies-lifecycle.json")

WRITER = "roles/storage.objectCreator"
READER = "roles/storage.objectViewer"
ROLES = (WRITER, READER)
# Google's own bindings on a new bucket: role -> the member kinds of the shared project.
LEGACY = {
    "roles/storage.legacyBucketOwner": ("projectEditor", "projectOwner"),
    "roles/storage.legacyObjectOwner": ("projectEditor", "projectOwner"),
    "roles/storage.legacyBucketReader": ("projectViewer",),
    "roles/storage.legacyObjectReader": ("projectViewer",),
}
TRIES = 10  # per role, the first one included (so at most 9 waits)
NOT_VISIBLE = ("404", "not found", "NOT_FOUND", "does not exist")

MISSING, AS_DECLARED, ATTENTION = "missing", "as declared", "needs attention"

_PROJECT_ID = re.compile(r"[a-z][a-z0-9-]{4,28}[a-z0-9]")
_INSTANCE = re.compile(r"[a-z][a-z0-9-]{0,59}")
_REGION = re.compile(r"[a-z]+(?:-[a-z]+)+[0-9]+")
_CLOUD_SQL_SA = re.compile(r"p[0-9]{1,20}-[a-z0-9]{1,30}@gcp-sa-cloud-sql\.iam\.gserviceaccount\.com")

THE_BUCKET = "the copies bucket of the shared project"
INSTANCE_FAILED = ("The instance %s of the shared project could not be read; nothing was "
                   "changed. Check that it exists and that the active gcloud account may read it.")
ACCOUNT_UNKNOWN = ("The instance %s does not give its own service account in the form this "
                   "tooling knows; nothing was changed.")
BUCKET_FAILED = ("The copies bucket of the shared project could not be read; nothing was "
                 "changed. Check that the active gcloud account may read the buckets of the "
                 "shared project.")
LIST_FAILED = ("The buckets of the shared project could not be listed; nothing was changed. "
               "Check that the active gcloud account may list the buckets of the shared "
               "project.")
POLICY_FAILED = ("The access policy of the copies bucket of the shared project could not be "
                 "read; nothing was changed.")
ABSENT_LINE = "The copies bucket of the shared project does not exist."
WOULD_MAKE = ("A run with mode=apply would make it in %s, with uniform access, public access "
              "prevention, no soft delete and copies kept 30 days, and let the instance %s "
              "write a copy in it and read it back.")
WOULD_GRANT = ("A run with mode=apply would let the instance %s %s (%s on the copies bucket "
               "of the shared project).")
AS_DECLARED_LINE = ("The copies bucket of the shared project is as declared: the instance %s "
                    "writes a copy in it and reads it back, and a copy is kept 30 days.")
ATTENTION_LINE = ("The copies bucket of the shared project needs attention: %s not what this "
                  "tooling makes. It is never changed by this tooling, and no copy is written "
                  "to it.")
MADE = "Made the copies bucket of the shared project in %s, copies kept 30 days."
CREATE_FAILED = ("The copies bucket of the shared project could not be made. Check that the "
                 "active gcloud account may create buckets in the shared project.")
CREATE_FAILED_BUT_EXISTS = ("The command that makes the copies bucket of the shared project "
                            "failed, but the bucket exists.")
GRANTED = "The instance %s may now %s (%s)."
GRANT_REFUSED = ("The instance %s could not be given %s on the copies bucket of the shared "
                 "project, refused after %s. Check that the active gcloud account may change "
                 "who has access to it.")
READ_BACK_FAILED = ("The copies bucket of the shared project could not be read back to "
                    "confirm it.")
READ_BACK_DIFFERS = ("The copies bucket of the shared project, read back, is %s, not as "
                     "declared.")
UNUSABLE = ("The copies bucket cannot be made by this command with these values, so nothing "
            "was changed.")
WHAT = {WRITER: "write a copy", READER: "read a copy back"}

AGAIN = "run gcp-cloud-sql_copies-setup again with the same arguments"
HOW_ATTENTION = ("look at the copies bucket of the shared project in the Cloud Storage page "
                 "of the shared project: %s not what this tooling makes, and this tooling "
                 "never changes it")
HOW_FAILED = "read the state (the same arguments with mode=plan), fix what it names, then " \
             + AGAIN


# ---------------------------------------------------------------------------
# Arguments and commands


def validate(args):
    problems = []
    for key in args:
        if key not in ARGUMENTS:
            problems.append("%s is not an argument of %s." % (key, SKILL))
    for key in ("sharedProjectId", "instance", "region"):
        if not args.get(key):
            problems.append("%s is missing." % key)
    v = args.get("sharedProjectId")
    if v and not _PROJECT_ID.fullmatch(v):
        problems.append("sharedProjectId is not a GCP project id.")
    v = args.get("instance")
    if v and not _INSTANCE.fullmatch(v):
        problems.append("instance must have 1 to 60 lowercase letters, digits and hyphens, "
                        "starting with a letter.")
    v = args.get("region")
    if v and not _REGION.fullmatch(v):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        problems.append("mode must be plan or apply.")
    return problems


def bucket_of(shared):
    return "gs://%s%s" % (shared, common.COPIES_BUCKET_SUFFIX)


def instance_command(shared, instance):
    return ["gcloud", "sql", "instances", "describe", instance, "--project=%s" % shared,
            "--format=json"]


def bucket_command(shared):
    return ["gcloud", "storage", "buckets", "describe", bucket_of(shared), "--format=json"]


def list_command(shared):
    """The buckets of the shared project only: a bucket name is global, so the copies
    bucket is the shared project's only when it is among them."""
    return ["gcloud", "storage", "buckets", "list", "--project=%s" % shared, "--format=json"]


def policy_command(shared):
    return ["gcloud", "storage", "buckets", "get-iam-policy", bucket_of(shared),
            "--format=json"]


def create_command(shared, region, lifecycle_file):
    """The first write, as the plan of stage 6.1c-1 gives it."""
    return ["gcloud", "storage", "buckets", "create", bucket_of(shared),
            "--project=%s" % shared, "--location=%s" % region, "--uniform-bucket-level-access",
            "--public-access-prevention", "--soft-delete-duration=0",
            "--lifecycle-file=%s" % lifecycle_file]


def binding_command(shared, account, role):
    """The second write, once per role."""
    return ["gcloud", "storage", "buckets", "add-iam-policy-binding", bucket_of(shared),
            "--member=serviceAccount:%s" % account, "--role=%s" % role, "--format=none"]


# ---------------------------------------------------------------------------
# Reads and judgement


def _json(c):
    if not c.ok or not c.out.strip():
        return None
    try:
        data = json.loads(c.out)
    except ValueError:
        return None
    return data if isinstance(data, dict) else None


def instance_account(ctx, shared, instance):
    """(account, sentence): the instance's own account, or None and why."""
    data = _json(ctx.read(instance_command(shared, instance)))
    if data is None:
        return None, INSTANCE_FAILED % instance
    account = data.get("serviceAccountEmailAddress")
    if not isinstance(account, str) or not _CLOUD_SQL_SA.fullmatch(account):
        return None, ACCOUNT_UNKNOWN % instance
    return account, None


def read_bucket(ctx, shared):
    """(exists, data): (False, None) absent; (True, dict); (None, None) a failed read."""
    c = ctx.read(bucket_command(shared))
    if not c.ok:
        text = c.text
        if "404" in text or "not found" in text.lower():
            return False, None
        return None, None
    data = _json(c)
    if data is None:
        return None, None
    return True, data


def lifecycle_rule(ctx):
    with open(ctx.plugin_path(*LIFECYCLE_FILE), encoding="utf-8") as f:
        return json.load(f)


def _zero(value):
    try:
        return int(str(value)) == 0
    except ValueError:
        return False


def shared_buckets(ctx, shared):
    """The names of the shared project's buckets (`gcloud storage buckets list
    --project=<shared>`; an empty answer is none), or None when the read fails or its
    answer is not a JSON list of objects."""
    c = ctx.read(list_command(shared))
    if not c.ok:
        return None
    if not c.out.strip():
        return []
    try:
        data = json.loads(c.out)
    except ValueError:
        return None
    if not isinstance(data, list) or not all(isinstance(x, dict) for x in data):
        return None
    return [x.get("name") for x in data]


def settings_differ(data, region, rule):
    """The settings of the bucket that are not this tooling's, as words."""
    differ = []
    if data.get("uniform_bucket_level_access") is not True:
        differ.append("its uniform access")
    if data.get("public_access_prevention") != "enforced":
        differ.append("its public access prevention")
    if data.get("location") != region.upper():
        differ.append("its location")
    if data.get("lifecycle_config") != rule:
        differ.append("its lifecycle rule")
    soft = data.get("soft_delete_policy")
    if soft not in (None, {}) and not (
            isinstance(soft, dict) and _zero(soft.get("retentionDurationSeconds"))):
        differ.append("its soft delete")
    # Object versioning or a retention policy would keep a copy past its 30 days.
    if data.get("versioning_enabled") not in (None, False):
        differ.append("its object versioning")
    if data.get("retention_policy") not in (None, {}):
        differ.append("its retention policy")
    return differ


def judge_policy(policy, shared, account):
    """(held, other): the roles of ROLES the instance's account holds as the tooling
    gives them, and whether the policy holds anything else than those and Google's
    legacy bindings of the shared project."""
    bindings = policy.get("bindings", []) if isinstance(policy, dict) else None
    if not isinstance(bindings, list):
        return [], True
    held, other = [], False
    member = "serviceAccount:%s" % account
    for b in bindings:
        if not isinstance(b, dict) or b.get("condition"):
            other = True
            continue
        role, members = b.get("role"), b.get("members")
        if not isinstance(members, list) or not members:
            other = True
            continue
        if role in ROLES:
            if members == [member] and role not in held:
                held.append(role)
            else:
                other = True
        elif role in LEGACY:
            allowed = ["%s:%s" % (kind, shared) for kind in LEGACY[role]]
            if any(m not in allowed for m in members):
                other = True
        else:
            other = True
    return [r for r in ROLES if r in held], other


def judge(ctx, args, account, rule):
    """(state, outputs, differ, failed sentence): the bucket read in full."""
    shared, region = args["sharedProjectId"], args["region"]
    exists, data = read_bucket(ctx, shared)
    o = {"state": None, "bucketExists": exists, "missing": [], "differs": []}
    if exists is None:
        return None, o, [], BUCKET_FAILED
    if not exists:
        o["state"] = MISSING
        o["missing"] = ["bucket"] + list(ROLES)
        return MISSING, o, [], None
    names = shared_buckets(ctx, shared)
    if names is None:
        return None, o, [], LIST_FAILED
    differ = settings_differ(data, region, rule)
    if bucket_of(shared)[len("gs://"):] not in names:
        differ.insert(0, "its project")
    policy = _json(ctx.read(policy_command(shared)))
    if policy is None:
        return None, o, [], POLICY_FAILED
    held, other = judge_policy(policy, shared, account)
    if other:
        differ.append("its access policy")
    o["differs"] = list(differ)
    if differ:
        o["state"] = ATTENTION
        return ATTENTION, o, differ, None
    o["missing"] = [r for r in ROLES if r not in held]
    o["state"] = MISSING if o["missing"] else AS_DECLARED
    return o["state"], o, [], None


def _are(differ):
    """`its location is` / `its location and its lifecycle rule are`."""
    if len(differ) == 1:
        return "%s is" % differ[0]
    return "%s and %s are" % (", ".join(differ[:-1]), differ[-1])


def _tries(n):
    return "%d %s" % (n, "try" if n == 1 else "tries")


# ---------------------------------------------------------------------------
# The run


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE
    empty = {"state": None, "bucketExists": None, "missing": [], "differs": []}
    problems = validate(args)
    if problems:
        return ctx.failed(problems, dict(empty), cost=dict(COST), mode=shown_mode)
    shared, instance, region = args["sharedProjectId"], args["instance"], args["region"]

    def result(status, o, lines, pending=()):
        return ctx.result(status, o, cost=dict(COST), lines=lines, pending=list(pending),
                          mode=shown_mode)

    def failed(o, lines):
        return result("failed", o, lines,
                      [{"item": "copies", "reason": "failed", "how": HOW_FAILED}])

    account, why = instance_account(ctx, shared, instance)
    if account is None:
        return failed(dict(empty), [why])
    rule = lifecycle_rule(ctx)
    lifecycle_file = ctx.plugin_path(*LIFECYCLE_FILE)

    # Every write this skill can make, checked against the allowlist in both modes.
    planned = [create_command(shared, region, lifecycle_file)] + [
        binding_command(shared, account, r) for r in ROLES]
    if any(common.write_refusal(SKILL, argv, root=ctx.root) for argv in planned):
        return failed(dict(empty), [UNUSABLE])

    state, o, differ, why = judge(ctx, args, account, rule)
    if state is None:
        return failed(o, [why])
    if state == ATTENTION:
        return result("blocked", o, [ATTENTION_LINE % _are(differ)], [
            {"item": "copies", "reason": "needs attention", "how": HOW_ATTENTION % _are(differ)}])
    if state == AS_DECLARED:
        return result("unchanged", o, [AS_DECLARED_LINE % instance])

    # Missing: the bucket, or one of the instance's roles on it.
    if mode != "apply":
        if not o["bucketExists"]:
            lines = [ABSENT_LINE, WOULD_MAKE % (region, instance)]
        else:
            lines = [WOULD_GRANT % (instance, WHAT[r], r) for r in o["missing"]]
        return result("would-update", o, lines)

    lines = []
    if not o["bucketExists"]:
        c = ctx.write(create_command(shared, region, lifecycle_file))
        if c.ok:
            lines.append(MADE % region)
        else:
            # The bucket may exist all the same: it is judged again in full, and only a
            # bucket as declared but for the instance's roles is given them.
            state, o, differ, why = judge(ctx, args, account, rule)
            if state is None or not o["bucketExists"]:
                return failed(o, [CREATE_FAILED])
            lines.append(CREATE_FAILED_BUT_EXISTS)
            if state == ATTENTION:
                return result("blocked", o, lines + [ATTENTION_LINE % _are(differ)], [
                    {"item": "copies", "reason": "needs attention",
                     "how": HOW_ATTENTION % _are(differ)}])
    for role in [r for r in ROLES if r in o["missing"]]:
        tries = 0
        while True:
            tries += 1
            c = ctx.write(binding_command(shared, account, role))
            if c.ok:
                lines.append(GRANTED % (instance, WHAT[role], role))
                break
            visible_later = any(w in c.text for w in NOT_VISIBLE)
            if not visible_later or tries >= TRIES or not ctx.wait():
                lines.append(GRANT_REFUSED % (instance, role, _tries(tries)))
                if ctx.wait_refused:
                    lines.append(common.WAIT_BUDGET_SENTENCE)
                    return result("pending", o, lines, [ctx.wait_budget_item()])
                return failed(o, lines)

    after, o2, differ, why = judge(ctx, args, account, rule)
    if after is None:
        return failed(o2, lines + [READ_BACK_FAILED])
    if after != AS_DECLARED:
        return failed(o2, lines + [READ_BACK_DIFFERS % after])
    return result("updated", o2, lines + [AS_DECLARED_LINE % instance])

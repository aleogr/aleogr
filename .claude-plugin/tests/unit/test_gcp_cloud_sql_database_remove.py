"""Unit tests of gcp-cloud-sql_database-remove (stage 6.1c-1): its golden writes, the copy
made and read back before the delete, a copy that fails or reads back empty keeping the
database, the copies bucket that must be as declared, a stopped instance, the list after
the delete that decides, and that the shared project's id, the bucket's name and the
instance's account are never printed. The scenarios database-remove-* cover the rest, in
the direct mode.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (each command passes the real allowlists); only execute() and the clock are
replaced. No provider command runs.
"""

import calendar
import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-db-gcp-cloud-sql"
SKILL = "gcp-cloud-sql_database-remove"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

S = "aleogr-shared-ab12"
I = "aleogr-shared"
SA = "p123456789012-abc123@gcp-sa-cloud-sql.iam.gserviceaccount.com"
BUCKET = "gs://%s-aleogr-copies" % S
DB = "demo_app_dev"
WHEN = calendar.timegm((2026, 12, 4, 15, 30, 0, 0, 0, 0))
COPY = "%s/20261204T153000Z.sql.gz" % DB
OBJECT = "%s/%s" % (BUCKET, COPY)
ARGS = {"sharedProjectId": S, "instance": I, "project": "demo-app", "environment": "dev",
        "mode": "apply"}

INSTANCE = "gcloud sql instances describe %s --project=%s --format=json" % (I, S)
OPS = ("gcloud sql operations list --instance=%s --project=%s --filter=status!=DONE "
       "--limit=10 --format=value(operationType,status)" % (I, S))
LIST = "gcloud sql databases list --instance=%s --project=%s --format=value(name)" % (I, S)
DESCRIBE = "gcloud storage buckets describe %s --format=json" % BUCKET
POLICY = "gcloud storage buckets get-iam-policy %s --format=json" % BUCKET
BUCKETS = "gcloud storage buckets list --project=%s --format=json" % S
EXPORT = "gcloud sql export sql %s %s --database=%s --project=%s" % (I, OBJECT, DB, S)
OBJ = "gcloud storage objects describe %s --format=json" % OBJECT
DELETE = "gcloud sql databases delete %s --instance=%s --project=%s --quiet" % (DB, I, S)


def ok(obj):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


RUNNING = {"name": I, "state": "RUNNABLE", "region": "us-central1",
           "serviceAccountEmailAddress": SA, "settings": {"activationPolicy": "ALWAYS"}}
STOPPED = dict(RUNNING, state="STOPPED", settings={"activationPolicy": "NEVER"})
RULE = {"rule": [{"action": {"type": "Delete"}, "condition": {"age": 30}}]}
GOOD = {"name": "%s-aleogr-copies" % S, "location": "US-CENTRAL1",
        "uniform_bucket_level_access": True, "public_access_prevention": "enforced",
        "lifecycle_config": RULE}
POLICY_OK = {"bindings": [
    {"role": "roles/storage.legacyBucketOwner",
     "members": ["projectEditor:" + S, "projectOwner:" + S]},
    {"role": "roles/storage.objectCreator", "members": ["serviceAccount:" + SA]},
    {"role": "roles/storage.objectViewer", "members": ["serviceAccount:" + SA]}]}
NOT_RUNNING = err("(gcloud.sql.databases.list) HTTPError 400: Invalid request: Invalid request "
                  "since instance is not running.")


class FakeContext(common.Context):
    def __init__(self, args, answers, read_only=False):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill,
                                args.get("mode") or skill.DEFAULT_MODE, args,
                                read_only=read_only)
        self.answers = dict((k, list(v)) for k, v in answers.items())
        self.ran = []
        self.writes = []

    def execute(self, argv, timeout=None, bearer=None):
        line = " ".join(argv)
        self.ran.append(line)
        if common.read_refusal(argv) is not None:
            self.writes.append(line)
        answers = self.answers.get(line)
        if not answers:
            return err("no answer")
        return answers.pop(0) if len(answers) > 1 else answers[0]


def present():
    """The database there, the bucket as declared; after the delete, the database gone."""
    return {INSTANCE: [ok(RUNNING)], OPS: [ok("")],
            LIST: [ok("postgres\n%s\n" % DB), ok("postgres\n")],
            DESCRIBE: [ok(GOOD)], BUCKETS: [ok([GOOD])], POLICY: [ok(POLICY_OK)],
            EXPORT: [ok("Exported [x] to [y].")], OBJ: [ok({"size": 456})],
            DELETE: [ok("Deleted database [%s]." % DB)]}


def run(answers, **over):
    args = {k: v for k, v in dict(ARGS, **over).items() if v is not None}
    ctx = FakeContext(args, answers)
    saved = skill.now
    skill.now = lambda: WHEN
    try:
        return skill.run(dict(args), ctx), ctx
    finally:
        skill.now = saved


def out(r):
    return r.block["outputs"]


def text_of(r):
    return common.render_answer(r)


class TestTheGoldenWrites(unittest.TestCase):
    def test_copied_read_back_then_removed(self):
        r, ctx = run(present())
        self.assertEqual(ctx.writes, [EXPORT, DELETE])
        self.assertEqual(ctx.ran, [INSTANCE, OPS, LIST, DESCRIBE, BUCKETS, POLICY, EXPORT, OBJ,
                                   DELETE, LIST])
        self.assertEqual(skill.export_command(S, I, DB, COPY), EXPORT.split(" "))
        self.assertEqual(skill.delete_command(S, I, DB), DELETE.split(" "))
        self.assertEqual((r.status, out(r)), ("removed", {
            "database": DB, "instanceState": "running", "state": "removed",
            "copies": "as declared", "copy": COPY, "keptUntil": "2027-01-03"}))
        self.assertEqual(r.lines, [
            skill.REMOVED_LINE % DB,
            skill.COPY_LINE % (DB, COPY, "2027-01-03"), skill.RESTORE,
            "gcloud sql databases create %s --instance=%s --project=<shared project id>"
            % (DB, I),
            "gcloud sql import sql %s gs://<shared project id>-aleogr-copies/%s "
            "--database=%s --project=<shared project id>" % (I, COPY, DB)])

    def test_they_are_this_skill_s_only_writes(self):
        for line in (EXPORT, DELETE):
            argv = line.split(" ")
            self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))
            for other in ("gcp-cloud-sql_access-remove", "gcp-cloud-sql_copies-setup",
                          "gcp-cloud-sql_database-create", "platform-apply", "project-apply"):
                self.assertIsNotNone(common.write_refusal(other, argv, root=ROOT))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        self.assertEqual(code.count("ctx.write("), 2)
        for word in ("ctx.run(", "subprocess", "os.environ", "print(", "c.err"):
            self.assertNotIn(word, code, word)

    def test_postgres_and_another_project_s_copy_are_refused(self):
        for argv in (skill.export_command(S, I, "postgres", "postgres/20261204T153000Z.sql.gz"),
                     skill.delete_command(S, I, "postgres"),
                     skill.export_command(S, I, DB, "other_dev/20261204T153000Z.sql.gz")):
            self.assertIsNotNone(common.write_refusal(SKILL, argv, root=ROOT), argv)

    def test_the_plan_writes_nothing(self):
        r, ctx = run(present(), mode=None)
        self.assertEqual(ctx.writes, [])
        self.assertEqual(ctx.ran, [INSTANCE, OPS, LIST, DESCRIBE, BUCKETS, POLICY])
        self.assertEqual((r.status, r.block["mode"]), ("would-remove", "plan"))
        self.assertEqual(out(r)["state"], "removable")
        self.assertEqual(r.lines, [skill.WOULD % DB])

    def test_read_only_refuses_the_writes(self):
        ctx = FakeContext(dict(ARGS), present(), read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(ARGS), ctx)
        self.assertEqual(ctx.writes, [])


class TestTheCopyFirst(unittest.TestCase):
    def test_a_copy_that_fails_keeps_the_database(self):
        a = present()
        a[EXPORT] = [err("(gcloud.sql.export.sql) HTTPError 403: not authorized " + S)]
        r, ctx = run(a)
        self.assertEqual(ctx.writes, [EXPORT])
        self.assertNotIn(DELETE, ctx.ran)
        self.assertEqual(r.status, "failed")
        self.assertEqual(r.lines, [skill.COPY_FAILED % DB])
        self.assertEqual((out(r)["copy"], out(r)["state"]), (None, "removable"))

    def test_a_copy_that_reads_back_empty_or_not_at_all_keeps_the_database(self):
        for answer in (ok({"size": 0}), ok({"size": "0"}), ok({}), err("404 not found")):
            with self.subTest(answer=answer):
                a = present()
                a[OBJ] = [answer]
                r, ctx = run(a)
                self.assertEqual(ctx.writes, [EXPORT])
                self.assertNotIn(DELETE, ctx.ran)
                self.assertEqual((r.status, r.lines), ("failed", [skill.COPY_UNREAD % DB]))

    def test_the_size_as_a_string_is_read(self):
        a = present()
        a[OBJ] = [ok({"size": "456"})]
        r, _ctx = run(a)
        self.assertEqual(r.status, "removed")


class TestTheListAfterTheDelete(unittest.TestCase):
    def test_gone_though_the_delete_failed(self):
        a = present()
        a[DELETE] = [err("(gcloud.sql.databases.delete) something")]
        r, _ctx = run(a)
        self.assertEqual((r.status, out(r)["state"]), ("removed", "absent"))
        self.assertEqual(r.lines[0], skill.GONE_LINE % DB)

    def test_still_there_fails_and_the_copy_is_named(self):
        a = present()
        a[LIST] = [ok(DB), ok(DB)]
        r, _ctx = run(a)
        self.assertEqual((r.status, out(r)["state"], out(r)["copy"]), ("failed", "failed", COPY))
        self.assertEqual(r.lines[0], skill.STILL_LINE % DB)

    def test_not_read_again_fails(self):
        a = present()
        a[LIST] = [ok(DB), err("boom")]
        r, _ctx = run(a)
        self.assertEqual((r.status, r.lines[0]), ("failed", skill.NOT_CONFIRMED % DB))


class TestTheStates(unittest.TestCase):
    def test_absent_changes_nothing_and_reads_no_bucket(self):
        for mode in ("plan", "apply"):
            with self.subTest(mode=mode):
                a = present()
                a[LIST] = [ok("postgres\n")]
                r, ctx = run(a, mode=mode)
                self.assertEqual(ctx.ran, [INSTANCE, OPS, LIST])
                self.assertEqual((r.status, out(r)["state"]), ("unchanged", "absent"))
                self.assertEqual(r.lines[0], skill.ABSENT_LINE % DB)

    def test_the_bucket_not_ready_blocks_in_both_modes(self):
        for desc, pol in ((err("gs://x not found: 404."), None),
                          (ok(dict(GOOD, location="EU")), ok(POLICY_OK)),
                          # Kept past 30 days.
                          (ok(dict(GOOD, versioning_enabled=True)), ok(POLICY_OK)),
                          (ok(dict(GOOD, retention_policy={"retentionPeriod": "1"})),
                           ok(POLICY_OK)),
                          (ok(GOOD), ok({"bindings": POLICY_OK["bindings"][:2]}))):
            for mode in ("plan", "apply"):
                with self.subTest(mode=mode, desc=desc):
                    a = present()
                    a[DESCRIBE] = [desc]
                    if pol is not None:
                        a[POLICY] = [pol]
                    r, ctx = run(a, mode=mode)
                    self.assertEqual(ctx.writes, [])
                    self.assertEqual(r.status, "blocked")
                    self.assertEqual(r.lines, [skill.NOT_READY])
                    self.assertEqual(r.block["pending"][0]["item"], "copies")

    def test_a_bucket_of_another_project_blocks_in_both_modes(self):
        # Found by describe, absent from the shared project's buckets: another project's.
        for mode in ("plan", "apply"):
            with self.subTest(mode=mode):
                a = present()
                a[BUCKETS] = [ok([])]
                r, ctx = run(a, mode=mode)
                self.assertEqual((ctx.writes, r.status, r.lines),
                                 ([], "blocked", [skill.NOT_READY]))

    def test_a_bucket_that_cannot_be_read_fails(self):
        a = present()
        a[DESCRIBE] = [err("PERMISSION_DENIED")]
        r, ctx = run(a)
        self.assertEqual((r.status, ctx.writes), ("failed", []))

    def test_stopped_is_not_read(self):
        a = present()
        a[INSTANCE] = [ok(STOPPED)]
        a[LIST] = [NOT_RUNNING]
        r, ctx = run(a, mode=None)
        self.assertEqual(ctx.ran, [INSTANCE, DESCRIBE, BUCKETS, POLICY])
        self.assertEqual((r.status, out(r)["state"], out(r)["instanceState"]),
                         ("unchanged", "not-read", "stopped"))
        r, ctx = run(a)
        self.assertEqual((r.status, ctx.writes), ("blocked", []))
        self.assertEqual(r.block["pending"][0]["item"], "instance")

    def test_a_pending_update_is_starting(self):
        a = present()
        a[OPS] = [ok("UPDATE\tRUNNING\n")]
        r, ctx = run(a)
        self.assertEqual((r.status, out(r)["instanceState"], ctx.writes),
                         ("blocked", "starting", []))

    def test_the_instance_unread_fails(self):
        a = present()
        a[INSTANCE] = [err("boom")]
        r, ctx = run(a)
        self.assertEqual((r.status, ctx.ran), ("failed", [INSTANCE]))

    def test_the_arguments(self):
        for over in ({"environment": "qa"}, {"project": "Demo"}, {"sharedProjectId": "x"},
                     {"instance": None}, {"other": "1"}, {"mode": "go"}):
            with self.subTest(over=over):
                r, ctx = run(present(), **over)
                self.assertEqual((r.status, ctx.ran), ("failed", []))


class TestNothingPrivateIsPrinted(unittest.TestCase):
    def test_no_shared_id_bucket_or_account(self):
        cases = [present()]
        a = present()
        a[EXPORT] = [err("(gcloud.sql.export.sql) %s %s %s" % (S, BUCKET, SA))]
        cases.append(a)
        for answers in cases:
            for mode in ("plan", "apply"):
                r, _ctx = run(answers, mode=mode)
                text = text_of(r) + json.dumps(r.block)
                for word in (S, BUCKET, SA, "gserviceaccount", "p123456789012"):
                    self.assertNotIn(word, text)


if __name__ == "__main__":
    unittest.main()

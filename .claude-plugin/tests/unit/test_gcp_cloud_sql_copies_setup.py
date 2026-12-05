"""Unit tests of gcp-cloud-sql_copies-setup (stage 6.1c-1): its golden writes, each state
of the copies bucket (missing, as declared, needs attention), Google's four legacy
bindings accepted and nothing else, a binding retried while the new bucket is not
visible, the read back that decides, and that the shared project's id, the bucket's name
and the instance's account are never printed. The scenarios copies-setup-* cover the
rest, in the direct mode.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (each command passes the real allowlists); only execute() is replaced. No
provider command runs.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-db-gcp-cloud-sql"
SKILL = "gcp-cloud-sql_copies-setup"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

S = "aleogr-shared-ab12"
R = "us-central1"
SA = "p123456789012-abc123@gcp-sa-cloud-sql.iam.gserviceaccount.com"
BUCKET = "gs://%s-aleogr-copies" % S
LIFECYCLE = os.path.join(ROOT, "scripts", "copies-lifecycle.json")
ARGS = {"sharedProjectId": S, "instance": "aleogr-shared", "region": R, "mode": "apply"}

INSTANCE = "gcloud sql instances describe aleogr-shared --project=%s --format=json" % S
DESCRIBE = "gcloud storage buckets describe %s --format=json" % BUCKET
POLICY = "gcloud storage buckets get-iam-policy %s --format=json" % BUCKET
BUCKETS = "gcloud storage buckets list --project=%s --format=json" % S
CREATE = ("gcloud storage buckets create %s --project=%s --location=%s "
          "--uniform-bucket-level-access --public-access-prevention --soft-delete-duration=0 "
          "--lifecycle-file=%s" % (BUCKET, S, R, LIFECYCLE))
WRITER = ("gcloud storage buckets add-iam-policy-binding %s --member=serviceAccount:%s "
          "--role=roles/storage.objectCreator --format=none" % (BUCKET, SA))
READER = ("gcloud storage buckets add-iam-policy-binding %s --member=serviceAccount:%s "
          "--role=roles/storage.objectViewer --format=none" % (BUCKET, SA))
SLEEP = "sleep 30"


def ok(obj):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


ABSENT = err("(gcloud.storage.buckets.describe) gs://%s-aleogr-copies not found: 404." % S)
DENIED = err("(gcloud.x) PERMISSION_DENIED: secret-text")
THE_INSTANCE = {"name": "aleogr-shared", "state": "STOPPED", "serviceAccountEmailAddress": SA,
                "settings": {"activationPolicy": "NEVER"}}
RULE = {"rule": [{"action": {"type": "Delete"}, "condition": {"age": 30}}]}
GOOD = {"name": "%s-aleogr-copies" % S, "storage_url": "%s/" % BUCKET,
        "location": "US-CENTRAL1", "location_type": "region",
        "uniform_bucket_level_access": True, "public_access_prevention": "enforced",
        "lifecycle_config": RULE, "default_storage_class": "STANDARD"}
LEGACY = [
    {"role": "roles/storage.legacyBucketOwner",
     "members": ["projectEditor:" + S, "projectOwner:" + S]},
    {"role": "roles/storage.legacyBucketReader", "members": ["projectViewer:" + S]},
    {"role": "roles/storage.legacyObjectOwner",
     "members": ["projectEditor:" + S, "projectOwner:" + S]},
    {"role": "roles/storage.legacyObjectReader", "members": ["projectViewer:" + S]},
]
OURS = [{"role": "roles/storage.objectCreator", "members": ["serviceAccount:" + SA]},
        {"role": "roles/storage.objectViewer", "members": ["serviceAccount:" + SA]}]


# The shared project's buckets, as `gcloud storage buckets list --format=json` gives them.
THE_LIST = [{"name": "%s-other" % S, "storage_url": "gs://%s-other/" % S},
            dict(GOOD)]


def policy(*extra):
    return {"bindings": LEGACY + OURS + list(extra), "etag": "CAE=", "kind": "storage#policy",
            "version": 1}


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
        if line == SLEEP:
            return ok("")
        answers = self.answers.get(line)
        if not answers:
            return err("no answer")
        return answers.pop(0) if len(answers) > 1 else answers[0]


def as_declared():
    return {INSTANCE: [ok(THE_INSTANCE)], DESCRIBE: [ok(GOOD)], BUCKETS: [ok(THE_LIST)],
            POLICY: [ok(policy())]}


def missing():
    """No bucket; after the creation and the two bindings, the bucket as declared."""
    return {INSTANCE: [ok(THE_INSTANCE)], DESCRIBE: [ABSENT, ok(GOOD)], BUCKETS: [ok(THE_LIST)],
            POLICY: [ok(policy())], CREATE: [ok("Creating %s/..." % BUCKET)],
            WRITER: [ok("")], READER: [ok("")]}


def run(answers, **over):
    common.reset_wait_budget()
    args = {k: v for k, v in dict(ARGS, **over).items() if v is not None}
    ctx = FakeContext(args, answers)
    return skill.run(dict(args), ctx), ctx


def out(r):
    return r.block["outputs"]


def text_of(r):
    return common.render_answer(r)


class TestTheGoldenWrites(unittest.TestCase):
    def test_missing_made_argument_for_argument_and_read_back(self):
        r, ctx = run(missing())
        self.assertEqual(ctx.writes, [CREATE, WRITER, READER])
        self.assertEqual(ctx.ran, [INSTANCE, DESCRIBE, CREATE, WRITER, READER, DESCRIBE, BUCKETS,
                                   POLICY])
        self.assertEqual(skill.create_command(S, R, LIFECYCLE), CREATE.split(" "))
        self.assertEqual(skill.binding_command(S, SA, "roles/storage.objectCreator"),
                         WRITER.split(" "))
        self.assertEqual((r.status, out(r)), ("updated", {
            "state": "as declared", "bucketExists": True, "missing": [], "differs": []}))
        self.assertEqual(r.lines, [
            skill.MADE % R,
            skill.GRANTED % ("aleogr-shared", "write a copy", "roles/storage.objectCreator"),
            skill.GRANTED % ("aleogr-shared", "read a copy back", "roles/storage.objectViewer"),
            skill.AS_DECLARED_LINE % "aleogr-shared"])

    def test_they_are_this_skill_s_only_writes(self):
        for line in (CREATE, WRITER, READER):
            argv = line.split(" ")
            self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))
            for other in ("gcp-cloud-sql_access-grant", "gcp-cloud-sql_database-remove",
                          "gcp-cloud-sql_instance-create", "platform-apply"):
                self.assertIsNotNone(common.write_refusal(other, argv, root=ROOT))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        self.assertEqual(code.count("ctx.write("), 2)
        for word in ("ctx.run(", "subprocess", "os.environ", "print(", "c.err"):
            self.assertNotIn(word, code, word)

    def test_the_plan_writes_nothing(self):
        r, ctx = run(missing(), mode=None)
        self.assertEqual(ctx.writes, [])
        self.assertEqual(ctx.ran, [INSTANCE, DESCRIBE])
        self.assertEqual((r.status, r.block["mode"]), ("would-update", "plan"))
        self.assertEqual(out(r), {"state": "missing", "bucketExists": False,
                                  "missing": ["bucket", "roles/storage.objectCreator",
                                              "roles/storage.objectViewer"], "differs": []})
        self.assertEqual(r.lines, [skill.ABSENT_LINE, skill.WOULD_MAKE % (R, "aleogr-shared")])

    def test_read_only_refuses_the_writes(self):
        args = dict(ARGS)
        ctx = FakeContext(args, missing(), read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(args), ctx)
        self.assertEqual(ctx.writes, [])


class TestTheStates(unittest.TestCase):
    def test_as_declared_changes_nothing_in_both_modes(self):
        for mode in ("plan", "apply"):
            with self.subTest(mode=mode):
                r, ctx = run(as_declared(), mode=mode)
                self.assertEqual(ctx.writes, [])
                self.assertEqual(ctx.ran, [INSTANCE, DESCRIBE, BUCKETS, POLICY])
                self.assertEqual((r.status, out(r)["state"]), ("unchanged", "as declared"))
                self.assertEqual(r.lines, [skill.AS_DECLARED_LINE % "aleogr-shared"])

    def test_the_soft_delete_absent_or_zero(self):
        for soft in (None, {}, {"retentionDurationSeconds": "0"},
                     {"retentionDurationSeconds": 0, "effectiveTime": "x"}):
            with self.subTest(soft=soft):
                a = as_declared()
                good = dict(GOOD)
                if soft is not None:
                    good["soft_delete_policy"] = soft
                a[DESCRIBE] = [ok(good)]
                r, ctx = run(a)
                self.assertEqual(out(r)["state"], "as declared")

    def test_a_setting_that_differs_needs_attention_and_nothing_runs(self):
        cases = [("uniform_bucket_level_access", False, "its uniform access"),
                 ("public_access_prevention", "inherited", "its public access prevention"),
                 ("location", "US", "its location"),
                 ("location", "us-central1", "its location"),
                 ("lifecycle_config", None, "its lifecycle rule"),
                 ("lifecycle_config", {"rule": [{"action": {"type": "Delete"},
                                                 "condition": {"age": 7}}]},
                  "its lifecycle rule"),
                 ("soft_delete_policy", {"retentionDurationSeconds": "604800"},
                  "its soft delete")]
        for key, value, words in cases:
            for mode in ("plan", "apply"):
                with self.subTest(key=key, value=value, mode=mode):
                    a = as_declared()
                    bad = dict(GOOD)
                    bad[key] = value
                    a[DESCRIBE] = [ok(bad)]
                    r, ctx = run(a, mode=mode)
                    self.assertEqual(ctx.writes, [])
                    self.assertEqual((r.status, out(r)["state"], out(r)["differs"]),
                                     ("blocked", "needs attention", [words]))
                    self.assertEqual(r.lines, [skill.ATTENTION_LINE % ("%s is" % words)])
                    self.assertEqual(r.block["pending"][0]["reason"], "needs attention")

    def test_a_bucket_of_another_project_needs_attention(self):
        # A bucket name is global: one that describe finds but that is not among the
        # shared project's buckets is another project's.
        for buckets in ([], [{"name": "%s-other" % S}], [{"storage_url": BUCKET + "/"}]):
            for mode in ("plan", "apply"):
                with self.subTest(buckets=buckets, mode=mode):
                    a = as_declared()
                    a[BUCKETS] = [ok(buckets)]
                    r, ctx = run(a, mode=mode)
                    self.assertEqual(ctx.writes, [])
                    self.assertEqual((r.status, out(r)["state"], out(r)["differs"]),
                                     ("blocked", "needs attention", ["its project"]))
                    self.assertEqual(r.lines, [skill.ATTENTION_LINE % "its project is"])
                    self.assertNotIn(S, text_of(r))
        # An empty answer is no bucket.
        a = as_declared()
        a[BUCKETS] = [ok("")]
        r, ctx = run(a)
        self.assertEqual(out(r)["differs"], ["its project"])
        # Named first, beside a setting that differs.
        a = as_declared()
        a[BUCKETS] = [ok([])]
        a[DESCRIBE] = [ok(dict(GOOD, versioning_enabled=True))]
        r, ctx = run(a)
        self.assertEqual(out(r)["differs"], ["its project", "its object versioning"])

    def test_versioning_or_retention_needs_attention(self):
        for key, value, words in (("versioning_enabled", True, "its object versioning"),
                                  ("versioning_enabled", "true", "its object versioning"),
                                  ("retention_policy", {"retentionPeriod": "86400"},
                                   "its retention policy"),
                                  ("retention_policy", "x", "its retention policy")):
            with self.subTest(key=key, value=value):
                a = as_declared()
                a[DESCRIBE] = [ok(dict(GOOD, **{key: value}))]
                r, ctx = run(a)
                self.assertEqual(ctx.writes, [])
                self.assertEqual((r.status, out(r)["differs"]), ("blocked", [words]))
        for key, value in (("versioning_enabled", False), ("versioning_enabled", None),
                           ("retention_policy", None), ("retention_policy", {})):
            with self.subTest(key=key, value=value):
                a = as_declared()
                a[DESCRIBE] = [ok(dict(GOOD, **{key: value}))]
                r, ctx = run(a)
                self.assertEqual(out(r)["state"], "as declared")

    def test_google_s_legacy_bindings_alone_are_accepted(self):
        for legacy in (LEGACY, LEGACY[:2], []):
            with self.subTest(legacy=len(legacy)):
                a = as_declared()
                a[POLICY] = [ok({"bindings": legacy + OURS})]
                r, ctx = run(a)
                self.assertEqual(out(r)["state"], "as declared")

    def test_anything_else_on_the_policy_needs_attention(self):
        other = [
            {"role": "roles/storage.objectViewer", "members": ["user:someone@example.com"]},
            {"role": "roles/storage.objectAdmin", "members": ["serviceAccount:" + SA]},
            {"role": "roles/storage.legacyBucketReader", "members": ["allUsers"]},
            {"role": "roles/storage.legacyObjectOwner",
             "members": ["projectEditor:other-project-1"]},
            {"role": "roles/storage.legacyBucketOwner", "members": ["projectViewer:" + S]},
            {"role": "roles/storage.objectCreator",
             "members": ["serviceAccount:p999-x@gcp-sa-cloud-sql.iam.gserviceaccount.com"]},
        ]
        for extra in other:
            with self.subTest(extra=extra):
                a = as_declared()
                a[POLICY] = [ok(policy(extra))]
                r, ctx = run(a)
                self.assertEqual(ctx.writes, [])
                self.assertEqual((r.status, out(r)["differs"]),
                                 ("blocked", ["its access policy"]))
        # The instance's role with another member beside it, or with a condition.
        for ours in ([{"role": "roles/storage.objectCreator",
                       "members": ["serviceAccount:" + SA, "user:a@example.com"]}, OURS[1]],
                     [dict(OURS[0], condition={"expression": "true"}), OURS[1]]):
            a = as_declared()
            a[POLICY] = [ok({"bindings": LEGACY + ours})]
            r, ctx = run(a)
            self.assertEqual((r.status, ctx.writes), ("blocked", []))
        # Two settings and the policy: named together.
        a = as_declared()
        bad = dict(GOOD, location="EU", uniform_bucket_level_access=False)
        a[DESCRIBE] = [ok(bad)]
        a[POLICY] = [ok(policy(other[0]))]
        r, ctx = run(a)
        self.assertEqual(r.lines, [skill.ATTENTION_LINE % (
            "its uniform access, its location and its access policy are")])

    def test_one_role_missing_is_granted_alone(self):
        a = as_declared()
        a[POLICY] = [ok({"bindings": LEGACY + OURS[:1]}), ok(policy())]
        a[READER] = [ok("")]
        r, ctx = run(a, mode="plan")
        self.assertEqual((r.status, out(r)["missing"]),
                         ("would-update", ["roles/storage.objectViewer"]))
        self.assertEqual(r.lines, [skill.WOULD_GRANT % ("aleogr-shared", "read a copy back",
                                                        "roles/storage.objectViewer")])
        a[POLICY] = [ok({"bindings": LEGACY + OURS[:1]}), ok(policy())]
        r, ctx = run(a)
        self.assertEqual(ctx.writes, [READER])
        self.assertEqual((r.status, out(r)["state"]), ("updated", "as declared"))


class TestTheRun(unittest.TestCase):
    def test_a_binding_refused_while_the_bucket_is_not_visible_is_retried(self):
        a = missing()
        a[WRITER] = [err("HTTPError 404: The specified bucket does not exist."),
                     err("NOT_FOUND"), ok("")]
        r, ctx = run(a)
        self.assertEqual(ctx.ran.count(WRITER), 3)
        self.assertEqual(ctx.ran.count(SLEEP), 2)
        self.assertEqual(r.status, "updated")

    def test_the_poll_ends_after_ten_tries(self):
        a = missing()
        a[WRITER] = [err("HTTPError 404: The specified bucket does not exist.")]
        r, ctx = run(a)
        self.assertEqual((ctx.ran.count(WRITER), ctx.ran.count(SLEEP)), (10, 9))
        self.assertEqual(r.status, "failed")
        self.assertNotIn(READER, ctx.ran)
        self.assertIn(skill.GRANT_REFUSED % ("aleogr-shared", "roles/storage.objectCreator",
                                             "10 tries"), r.lines)

    def test_another_refusal_is_not_retried(self):
        a = missing()
        a[WRITER] = [DENIED]
        r, ctx = run(a)
        self.assertEqual((ctx.ran.count(WRITER), ctx.ran.count(SLEEP)), (1, 0))
        self.assertEqual(r.status, "failed")
        self.assertNotIn("secret-text", text_of(r))

    def test_the_wait_budget_spent_ends_pending(self):
        a = missing()
        a[WRITER] = [err("not found")]
        common.reset_wait_budget()
        args = dict(ARGS)
        ctx = FakeContext(args, a)
        common._waited[0] = common.WAIT_BUDGET_SECONDS
        try:
            r = skill.run(dict(args), ctx)
        finally:
            common.reset_wait_budget()
        self.assertEqual(r.status, "pending")
        self.assertIn(common.WAIT_BUDGET_SENTENCE, r.lines)

    def test_a_create_that_fails(self):
        a = missing()
        a[CREATE] = [DENIED]
        a[DESCRIBE] = [ABSENT]
        r, ctx = run(a)
        self.assertEqual((r.status, ctx.writes), ("failed", [CREATE]))
        self.assertIn(skill.CREATE_FAILED, r.lines)
        # It failed but the bucket exists, as declared but for the roles: they are given.
        a = missing()
        a[CREATE] = [DENIED]
        a[POLICY] = [ok({"bindings": LEGACY}), ok(policy())]
        r, ctx = run(a)
        self.assertEqual(ctx.writes, [CREATE, WRITER, READER])
        self.assertEqual(r.status, "updated")
        self.assertIn(skill.CREATE_FAILED_BUT_EXISTS, r.lines)
        # It failed and a bucket that is not the tooling's is there: nothing more.
        a = missing()
        a[CREATE] = [DENIED]
        a[DESCRIBE] = [ABSENT, ok(dict(GOOD, location="EU"))]
        a[POLICY] = [ok({"bindings": LEGACY})]
        r, ctx = run(a)
        self.assertEqual((r.status, ctx.writes), ("blocked", [CREATE]))

    def test_the_read_back_decides(self):
        a = missing()
        a[DESCRIBE] = [ABSENT, DENIED]
        r, ctx = run(a)
        self.assertEqual(r.status, "failed")
        self.assertIn(skill.READ_BACK_FAILED, r.lines)
        a = missing()
        a[POLICY] = [ok({"bindings": LEGACY + OURS[:1]})]
        r, ctx = run(a)
        self.assertEqual(r.status, "failed")
        self.assertIn(skill.READ_BACK_DIFFERS % "missing", r.lines)

    def test_failed_reads(self):
        for answers, line in (({INSTANCE: [DENIED]}, skill.INSTANCE_FAILED % "aleogr-shared"),
                              ({INSTANCE: [ok({"name": "x"})]},
                               skill.ACCOUNT_UNKNOWN % "aleogr-shared"),
                              ({INSTANCE: [ok(dict(THE_INSTANCE,
                                                   serviceAccountEmailAddress="a@b.com"))]},
                               skill.ACCOUNT_UNKNOWN % "aleogr-shared"),
                              ({DESCRIBE: [DENIED]}, skill.BUCKET_FAILED),
                              ({DESCRIBE: [ok("not json")]}, skill.BUCKET_FAILED),
                              ({BUCKETS: [DENIED]}, skill.LIST_FAILED),
                              ({BUCKETS: [ok("not json")]}, skill.LIST_FAILED),
                              ({BUCKETS: [ok({"name": "x"})]}, skill.LIST_FAILED),
                              ({BUCKETS: [ok(["x"])]}, skill.LIST_FAILED),
                              ({POLICY: [DENIED]}, skill.POLICY_FAILED)):
            with self.subTest(line=line):
                a = as_declared()
                a.update(answers)
                r, ctx = run(a)
                self.assertEqual((r.status, ctx.writes), ("failed", []))
                self.assertEqual(r.lines, [line])
                self.assertNotIn("secret-text", text_of(r))


class TestTheArguments(unittest.TestCase):
    def refused(self, sentence, **over):
        r, ctx = run(as_declared(), **over)
        self.assertEqual((r.status, ctx.ran), ("failed", []))
        self.assertIn(sentence, r.lines)

    def test_refusals(self):
        self.refused("sharedProjectId is missing.", sharedProjectId=None)
        self.refused("sharedProjectId is not a GCP project id.", sharedProjectId="X")
        self.refused("instance is missing.", instance=None)
        self.refused("region is missing.", region=None)
        self.refused("region is not a Google Cloud region name (such as us-central1).",
                     region="US")
        self.refused("mode must be plan or apply.", mode="yes")
        self.refused("bucket is not an argument of gcp-cloud-sql_copies-setup.", bucket="x")


class TestNothingPrivateIsPrinted(unittest.TestCase):
    def test_no_project_bucket_or_account(self):
        for answers in (missing(), as_declared()):
            r, ctx = run(answers)
            a = as_declared()
            a[POLICY] = [ok(policy({"role": "roles/storage.admin",
                                    "members": ["user:owner@example.com"]}))]
            r2, ctx = run(a)
            for text in (text_of(r), text_of(r2)):
                for word in (S, "aleogr-copies", "@", "gserviceaccount", "123456789012",
                             "ERROR", "gs://"):
                    self.assertNotIn(word, text)


if __name__ == "__main__":
    unittest.main()

"""Unit tests of gcp_secret-describe: its two reads, word for word, its states in the
order of its rules, that nothing of gcloud's answer is printed, and that the table of
reads accepts those two commands and nothing else of `gcloud secrets` (never a value,
a version changed, a deletion or a policy). The scenarios secret-describe-* cover the
rest, in the direct mode.

The skill's run() is given a context whose execute() (where ctx.read runs a command the
read-only runner accepted) answers from a dict, so no provider command runs.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_commands, plugin_root  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_secret-describe"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P = "demo-shared-ab12"
N = "cloudflare-dns"
ARGS = {"projectId": P, "secret": N}

GOLDEN_DESCRIBE = "gcloud secrets describe %s --project=%s --format=json" % (N, P)
GOLDEN_VERSIONS = ("gcloud secrets versions list %s --project=%s --filter=state:ENABLED "
                   "--limit=1 --format=json" % (N, P))

SECRET = {"createTime": "2026-11-29T12:00:00.000000Z", "etag": "\"0000000000000000\"",
          "labels": {"aleogr-platform": "shared"},
          "name": "projects/123456789012/secrets/%s" % N,
          "replication": {"automatic": {}}}
VERSION = {"createTime": "2026-11-29T12:05:00.000000Z", "etag": "\"0000000000000001\"",
           "name": "projects/123456789012/secrets/%s/versions/7" % N,
           "replicationStatus": {"automatic": {}}, "state": "ENABLED"}

NOT_FOUND = ("ERROR: (gcloud.secrets.describe) NOT_FOUND: Secret "
             "[projects/123456789012/secrets/%s] not found or has no versions." % N)
API_OFF = ("ERROR: (gcloud.secrets.describe) PERMISSION_DENIED: Secret Manager API has not "
           "been used in project %s before or it is disabled. Enable it by visiting "
           "https://console.developers.google.com/apis/api/secretmanager.googleapis.com/"
           "overview?project=%s then retry.\n  reason: SERVICE_DISABLED" % (P, P))
DENIED = ("ERROR: (gcloud.secrets.describe) PERMISSION_DENIED: Permission "
          "'secretmanager.secrets.get' denied for resource 'projects/%s/secrets/%s' (or it "
          "may not exist)." % (P, N))


def ok(obj):
    return common.Completed(0, json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", text)


class FakeContext(common.Context):
    """ctx.read is the real one (it asks the read-only runner's allowlist); only the
    place a command runs is replaced."""

    def __init__(self, args, answers):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill, "plan", args)
        self.answers = answers
        self.ran = []

    def execute(self, argv, timeout=None):
        line = " ".join(argv)
        self.ran.append(line)
        return self.answers.get(line, common.Completed(1, "", "ERROR: no answer"))


def run(describe=None, versions=None, **over):
    args = dict(ARGS, **over)
    args = {k: v for k, v in args.items() if v is not None}
    answers = {}
    if describe is not None:
        answers[GOLDEN_DESCRIBE] = describe
    if versions is not None:
        answers[GOLDEN_VERSIONS] = versions
    ctx = FakeContext(args, answers)
    return skill.run(dict(args), ctx), ctx


def outputs(r):
    return r.block["outputs"]


class TestGoldenReads(unittest.TestCase):
    def test_the_two_reads_word_for_word_and_in_order(self):
        r, ctx = run(ok(SECRET), ok([VERSION]))
        self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE, GOLDEN_VERSIONS])
        self.assertEqual(skill.describe_command(P, N), GOLDEN_DESCRIBE.split(" "))
        self.assertEqual(skill.versions_command(P, N), GOLDEN_VERSIONS.split(" "))
        self.assertEqual(r.status, "unchanged")
        self.assertEqual(outputs(r), {"secret": "stored", "name": N})

    def test_the_block(self):
        r, _ = run(ok(SECRET), ok([]))
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("cloud", "gcp", "secret-describe", "plan", "unchanged"))
        self.assertEqual(b["resources"], [{"type": "secret", "id": "%s/%s" % (P, N),
                                           "name": N,
                                           "labels": {"aleogr-platform": "shared"}}])
        self.assertEqual(b["outputs"], {"secret": "empty", "name": N})
        self.assertEqual(b["cost"], common.READ_ONLY_COST)
        self.assertEqual(b["pending"], [])

    def test_the_module_writes_nothing(self):
        self.assertFalse(getattr(skill, "WRITES", False))
        self.assertNotIn(SKILL, common.WRITE_SHAPES)
        with open(skill.__file__, encoding="utf-8") as f:
            text = f.read()
        self.assertNotIn("ctx.write", text)
        self.assertNotIn("read_secret", text)
        self.assertNotIn('"access"', text)


class TestStates(unittest.TestCase):
    def test_missing(self):
        r, ctx = run(err(NOT_FOUND))
        self.assertEqual((r.status, outputs(r)), ("unchanged", {"secret": "missing", "name": N}))
        self.assertEqual(r.lines, [skill.MISSING_LINE % (N, P)])
        self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE], "the versions of a missing secret")
        self.assertEqual(r.block["resources"], [])

    def test_the_api_that_is_off_is_missing(self):
        for text in (API_OFF,
                     "ERROR: PERMISSION_DENIED ...\n  reason: SERVICE_DISABLED",
                     "ERROR: Secret Manager API has not been used in project x before or it "
                     "is disabled.",
                     "API [secretmanager.googleapis.com] not enabled on project [%s]." % P):
            with self.subTest(text=text):
                r, ctx = run(err(text))
                self.assertEqual((r.status, outputs(r)["secret"]), ("unchanged", "missing"))
                self.assertEqual(r.lines, [skill.API_OFF_LINE % (P, N)])
                self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE])

    def test_rules_in_order(self):
        """The API that is off wins over PERMISSION_DENIED, which wins over NOT_FOUND."""
        for text, secret in (
                ("PERMISSION_DENIED ... reason: SERVICE_DISABLED NOT_FOUND", "missing"),
                ("PERMISSION_DENIED: denied (or it may not exist) NOT_FOUND", None),
                ("NOT_FOUND: Secret not found", "missing"),
                ("network unreachable", None),
                ("", None)):
            with self.subTest(text=text):
                r, _ = run(err("ERROR: " + text))
                self.assertEqual(outputs(r)["secret"], secret)
                self.assertEqual(r.status, "failed" if secret is None else "unchanged")

    def test_empty(self):
        for versions in (ok([]), common.Completed(0, "", ""), common.Completed(0, "\n", ""),
                         common.Completed(0, "[]\n", "Listed 0 items.\n")):
            with self.subTest(versions=versions):
                r, _ = run(ok(SECRET), versions)
                self.assertEqual((r.status, outputs(r)["secret"]), ("unchanged", "empty"))
                self.assertEqual(r.lines, [skill.EMPTY_LINE % (N, P)])

    def test_stored(self):
        r, _ = run(ok(SECRET), ok([VERSION]))
        self.assertEqual((r.status, outputs(r)["secret"]), ("unchanged", "stored"))
        self.assertEqual(r.lines, [skill.STORED_LINE % (N, P)])

    def test_text_without_a_non_zero_exit_is_not_a_refusal(self):
        r, _ = run(common.Completed(0, json.dumps(SECRET), "NOT_FOUND SERVICE_DISABLED"),
                   ok([VERSION]))
        self.assertEqual(outputs(r)["secret"], "stored")

    def test_failed_reads(self):
        cases = [
            ("denied", err(DENIED), None),
            ("another failure", err("ERROR: (gcloud.secrets.describe) UNAVAILABLE"), None),
            ("not installed", common.Completed(127, "", "gcloud: command not found"), None),
            ("not JSON", common.Completed(0, "Updated property", ""), None),
            ("no output", common.Completed(0, "", ""), None),
            ("a list", ok([SECRET]), None),
            ("no name", ok({"labels": {}}), None),
            ("another secret", ok(dict(SECRET, name="projects/1/secrets/other")), None),
            ("a name that only ends alike",
             ok(dict(SECRET, name="projects/1/secrets/x-" + N)), None),
            ("versions refused", ok(SECRET), err("ERROR: PERMISSION_DENIED")),
            ("versions not found", ok(SECRET), err("ERROR: NOT_FOUND")),
            ("versions not JSON", ok(SECRET), common.Completed(0, "nope", "")),
            ("versions an object", ok(SECRET), ok({"state": "ENABLED"})),
            ("a version that is not enabled", ok(SECRET), ok([dict(VERSION, state="DISABLED")])),
            ("a version with no state", ok(SECRET), ok([{"name": "x"}])),
            ("versions of strings", ok(SECRET), ok(["ENABLED"])),
        ]
        for name, describe, versions in cases:
            with self.subTest(case=name):
                r, _ = run(describe, versions)
                self.assertEqual(r.status, "failed")
                self.assertEqual(outputs(r), {"secret": None, "name": N})
                self.assertEqual(r.lines, [skill.READ_FAILED % (N, P)])
                self.assertEqual(r.block["resources"], [])
                self.assertEqual(r.block["pending"], [])

    def test_labels_that_are_not_text_are_left_out(self):
        r, _ = run(ok(dict(SECRET, labels={"a": "b", "n": 1, "o": {"x": "y"}})), ok([]))
        self.assertEqual(r.block["resources"][0]["labels"], {"a": "b"})
        r, _ = run(ok(dict(SECRET, labels=["x"])), ok([]))
        self.assertEqual(r.block["resources"][0]["labels"], {})


class TestNothingOfTheAnswerIsPrinted(unittest.TestCase):
    WORDS = ("123456789012", "versions/7", "etag", "0000000000000001", "createTime",
             "PERMISSION_DENIED", "NOT_FOUND", "SERVICE_DISABLED", "secretmanager.secrets",
             "console.developers", "has not been used", "may not exist", "ERROR")

    def test_in_every_state(self):
        for describe, versions in ((ok(SECRET), ok([VERSION])), (ok(SECRET), ok([])),
                                   (err(NOT_FOUND), None), (err(API_OFF), None),
                                   (err(DENIED), None),
                                   (ok(SECRET), err(DENIED))):
            r, _ = run(describe, versions)
            text = common.render_answer(r) + common.render_json(r)
            for word in self.WORDS:
                with self.subTest(word=word, status=r.status, secret=outputs(r)["secret"]):
                    self.assertNotIn(word, text)

    def test_a_value_printed_by_a_stand_in_is_not_repeated(self):
        # The reads never ask for a value; even a describe that printed one (a field
        # this module does not know) leaves it out of the answer.
        key = "fixture-key-000000000000000000000000"
        r, _ = run(ok(dict(SECRET, payload=key)), ok([dict(VERSION, payload=key)]))
        self.assertEqual(outputs(r)["secret"], "stored")
        self.assertNotIn(key, common.render_answer(r) + common.render_json(r))


class TestArguments(unittest.TestCase):
    def test_nothing_runs(self):
        cases = [({"projectId": None}, "projectId is missing."),
                 ({"secret": None}, "secret is missing."),
                 ({"secret": ""}, "secret is missing."),
                 ({"projectId": "Bad"}, "projectId is not a valid GCP project id."),
                 ({"projectId": "demo-shared-"}, "projectId is not a valid GCP project id."),
                 ({"projectId": P + "\n"}, "projectId is not a valid GCP project id."),
                 ({"secret": "Cloudflare"}, "secret must have 1 to 63"),
                 ({"secret": "cloudflare_dns"}, "secret must have 1 to 63"),
                 ({"secret": "1password"}, "secret must have 1 to 63"),
                 ({"secret": "a" * 64}, "secret must have 1 to 63"),
                 ({"secret": "x --format=value(payload.data)"}, "secret must have 1 to 63"),
                 ({"secret": "x/versions/1"}, "secret must have 1 to 63"),
                 ({"secret": "x\n"}, "secret must have 1 to 63"),
                 ({"secret": "-x"}, "secret must have 1 to 63")]
        for over, line in cases:
            with self.subTest(over=over):
                r, ctx = run(ok(SECRET), ok([VERSION]), **over)
                self.assertEqual(r.status, "failed")
                self.assertTrue(r.lines[0].startswith(line), r.lines)
                self.assertEqual(ctx.ran, [])
                self.assertEqual(outputs(r), {"secret": None, "name": None})

    def test_a_name_that_is_a_word_of_a_refused_command(self):
        # `gcloud secrets describe access` would look like the read of a value, and
        # `... delete` like a deletion: refused in the skill's own words, nothing run.
        for name in ("access", "delete", "set-iam-policy", "set-password"):
            with self.subTest(name=name):
                r, ctx = run(ok(SECRET), ok([VERSION]), secret=name)
                self.assertEqual((r.status, r.lines, ctx.ran),
                                 ("failed", [skill.UNUSABLE_NAME], []))

    def test_the_longest_name(self):
        name = "a" * 63
        ctx = FakeContext({"projectId": P, "secret": name}, {})
        r = skill.run({"projectId": P, "secret": name}, ctx)
        self.assertEqual(len(ctx.ran), 1)
        self.assertEqual(r.status, "failed")


def g(text):
    return ["gcloud"] + text.split(" ")


# What the table of reads must refuse of `gcloud secrets`, in every plugin's command.
REFUSED_READS = [
    # the value
    "secrets versions access latest --secret=%s --project=%s" % (N, P),
    "secrets versions access 1 --secret=%s --project=%s" % (N, P),
    "secrets versions access latest --secret=%s --project=%s --format=json" % (N, P),
    "beta secrets versions access latest --secret=%s --project=%s" % (N, P),
    "secrets versions access projects/%s/secrets/%s/versions/1" % (P, N),
    # a version changed
    "secrets versions add %s --project=%s --data-file=-" % (N, P),
    "secrets versions add %s --project=%s --data-file=/etc/hostname" % (N, P),
    "secrets versions destroy 1 --secret=%s --project=%s" % (N, P),
    "secrets versions disable 1 --secret=%s --project=%s" % (N, P),
    "secrets versions enable 1 --secret=%s --project=%s" % (N, P),
    # the secret changed or removed
    "secrets delete %s --project=%s" % (N, P),
    "secrets delete %s --project=%s --quiet" % (N, P),
    "secrets update %s --project=%s --update-labels=a=b" % (N, P),
    "secrets create %s --project=%s --replication-policy=automatic "
    "--labels=aleogr-platform=shared" % (N, P),
    "secrets create %s --project=%s --data-file=-" % (N, P),
    # its policy
    "secrets set-iam-policy %s policy.json --project=%s" % (N, P),
    "secrets add-iam-policy-binding %s --project=%s --member=user:o@example.dev "
    "--role=roles/secretmanager.secretAccessor" % (N, P),
    "secrets remove-iam-policy-binding %s --project=%s --member=user:o@example.dev "
    "--role=roles/secretmanager.secretAccessor" % (N, P),
    "secrets get-iam-policy %s --project=%s --format=json" % (N, P),
    # other reads of secrets: none is needed, so none is allowed
    "secrets list --project=%s" % P,
    "secrets list --project=%s --format=json" % P,
    "secrets versions describe 1 --secret=%s --project=%s" % (N, P),
    "secrets versions describe 1 --secret=%s --project=%s --format=json" % (N, P),
    "secrets locations list --project=%s" % P,
    "secrets replication get %s --project=%s" % (N, P),
    # the two reads, with anything else
    "secrets describe %s --project=%s" % (N, P),
    "secrets describe %s --format=json" % N,
    "secrets describe %s --format=json --project=%s" % (N, P),
    "secrets describe %s --project=%s --format=json --verbosity=debug" % (N, P),
    "secrets describe %s --project=%s --format=value(name)" % (N, P),
    "secrets describe %s --project=%s --format=json extra" % (N, P),
    "secrets describe %s %s --project=%s --format=json" % (N, N, P),
    "secrets describe projects/%s/secrets/%s --project=%s --format=json" % (P, N, P),
    "secrets describe Cloudflare --project=%s --format=json" % P,
    "secrets describe %s --project=Bad --format=json" % N,
    "secrets describe %s --project %s --format=json" % (N, P),
    "secrets describe %s --project=%s --location=us-central1 --format=json" % (N, P),
    "secrets describe access --project=%s --format=json" % P,
    "beta secrets describe %s --project=%s --format=json" % (N, P),
    "secrets versions list %s --project=%s" % (N, P),
    "secrets versions list %s --project=%s --format=json" % (N, P),
    "secrets versions list %s --project=%s --limit=1 --format=json" % (N, P),
    "secrets versions list %s --project=%s --filter=state:ENABLED --format=json" % (N, P),
    "secrets versions list %s --project=%s --filter=state:ENABLED --limit=1" % (N, P),
    "secrets versions list %s --project=%s --filter=state:DISABLED --limit=1 --format=json"
    % (N, P),
    "secrets versions list %s --project=%s --filter=state:ENABLED --limit=100 --format=json"
    % (N, P),
    "secrets versions list %s --project=%s --filter=state:ENABLED --limit=1 "
    "--format=value(payload.data)" % (N, P),
    "secrets versions list %s --project=%s --filter=state:ENABLED --limit=1 --format=json "
    "--uri" % (N, P),
    "secrets versions list --project=%s --filter=state:ENABLED --limit=1 --format=json" % P,
    "secrets versions list access --project=%s --filter=state:ENABLED --limit=1 --format=json"
    % P,
]

# The commands that print a value, change a version, remove the secret or touch its
# policy: refused as a write too, for every skill that has an allowlist of writes.
NEVER_A_WRITE = [
    "secrets versions access latest --secret=%s --project=%s" % (N, P),
    "secrets versions access 1 --secret=%s --project=%s" % (N, P),
    "secrets versions add %s --project=%s --data-file=-" % (N, P),
    "secrets versions destroy 1 --secret=%s --project=%s" % (N, P),
    "secrets versions destroy 1 --secret=%s --project=%s --quiet" % (N, P),
    "secrets versions disable 1 --secret=%s --project=%s" % (N, P),
    "secrets delete %s --project=%s" % (N, P),
    "secrets delete %s --project=%s --quiet" % (N, P),
    "secrets update %s --project=%s --update-labels=a=b" % (N, P),
    "secrets set-iam-policy %s policy.json --project=%s" % (N, P),
    "secrets add-iam-policy-binding %s --project=%s --member=user:o@example.dev "
    "--role=roles/secretmanager.secretAccessor" % (N, P),
    "secrets add-iam-policy-binding %s --project=%s "
    "--member=serviceAccount:demo-ci@%s.iam.gserviceaccount.com "
    "--role=roles/secretmanager.secretAccessor" % (N, P, P),
]


class TestTheTableOfReads(unittest.TestCase):
    def test_the_two_reads_are_reads_of_every_command(self):
        for cmd in (GOLDEN_DESCRIBE.split(" "), GOLDEN_VERSIONS.split(" ")):
            self.assertIsNone(common.read_refusal(cmd), cmd)
            self.assertIsNone(common.read_use_refusal(cmd), cmd)
            for plugin in plugin_commands():
                self.assertIsNone(common.read_use_refusal(cmd, plugin), plugin)
            # A read is never given the key, and is not the hidden read of a value.
            self.assertIsNotNone(common.read_use_refusal(cmd, None, None, secret=True))
            self.assertIsNotNone(common.read_use_refusal(
                cmd, None, common.Hidden("fixture-key-000000000000000000000000", "<key>")))

    def test_names_at_the_limits(self):
        for name in ("a", "a" * 63, "a-1", "x9"):
            self.assertIsNone(common.read_refusal(skill.describe_command(P, name)), name)
            self.assertIsNone(common.read_refusal(skill.versions_command(P, name)), name)
        for name in ("", "a" * 64, "A", "9a", "a_b", "a.b", "-a", "a b", "a\n"):
            self.assertIsNotNone(common.read_refusal(skill.describe_command(P, name)), name)
            self.assertIsNotNone(common.read_refusal(skill.versions_command(P, name)), name)

    def test_nothing_else_of_gcloud_secrets_is_a_read(self):
        commands = [None] + plugin_commands()
        self.assertEqual(len(commands), 8)
        for text in REFUSED_READS:
            # The one read of a value is the DNS command's, hidden (test_key.py).
            dns_only = text == REFUSED_READS[0]
            for plugin in commands:
                if dns_only and plugin == common.DNS_COMMAND:
                    continue
                with self.subTest(cmd=text, plugin=plugin):
                    self.assertIsNotNone(common.read_refusal(g(text), plugin))
                    self.assertFalse(common.is_read(g(text), plugin))

    def test_the_value_is_never_plain_text_in_any_command(self):
        for text in REFUSED_READS[:5]:
            for plugin in [None] + plugin_commands():
                with self.subTest(cmd=text, plugin=plugin):
                    self.assertIsNotNone(common.read_use_refusal(g(text), plugin))

    def test_the_context_of_this_plugin_refuses_them_before_running(self):
        ctx = FakeContext(dict(ARGS), {})
        for text in REFUSED_READS:
            with self.subTest(cmd=text):
                with self.assertRaises(common.ReadRefused):
                    ctx.read(g(text))
                with self.assertRaises(common.ReadRefused):
                    ctx.run(g(text))
        for text in REFUSED_READS[:5]:
            with self.subTest(secret=text):
                with self.assertRaises(common.ReadRefused):
                    ctx.read_secret(g(text))
        self.assertEqual(ctx.ran, [])

    def test_no_skill_may_write_them(self):
        skills = sorted(common.WRITE_SHAPES) + ["github_ci-setup", "project-declare", SKILL]
        self.assertIn("gcp_secret-setup", skills)
        for text in NEVER_A_WRITE:
            for name in skills:
                with self.subTest(cmd=text, skill=name):
                    self.assertIsNotNone(common.write_refusal(name, g(text)))
                    self.assertIsNotNone(common.write_refusal(
                        name, g(text), plugin=common.DNS_COMMAND))

    def test_the_wide_refusals_name_them(self):
        refused = common.always_refused
        self.assertEqual(refused(g(NEVER_A_WRITE[0])), "gcloud secrets ... access")
        self.assertEqual(refused(g("secrets delete %s --project=%s" % (N, P))),
                         "gcloud ... delete")
        self.assertEqual(refused(g("secrets set-iam-policy %s p.json" % N)),
                         "gcloud ... set-iam-policy")


if __name__ == "__main__":
    unittest.main()

"""Unit tests of gcp_secret-setup: its golden write (the create, argument for argument,
and that it is this skill's only), its gates (every path that must not write builds no
write command), the item `value` (there whenever no version is enabled, never when one
is), and the paths no scenario covers. The scenarios secret-setup-* cover the rest, in
the direct mode.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (so each command passes the real allowlists); only execute(), the place a
command runs, is replaced: it answers the reads from a list per command and records the
write. No provider command runs.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_secret-setup"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P = "demo-shared-ab12"
N = "cloudflare-dns"
ARGS = {"projectId": P, "secret": N, "mode": "apply"}

# The write, word for word, as the plan of stage 5a-1 gives it (task 2).
GOLDEN_CREATE = ("gcloud secrets create %s --project=%s --replication-policy=automatic "
                 "--labels=aleogr-platform=shared" % (N, P))
GOLDEN_DESCRIBE = "gcloud secrets describe %s --project=%s --format=json" % (N, P)
GOLDEN_VERSIONS = ("gcloud secrets versions list %s --project=%s --filter=state:ENABLED "
                   "--limit=1 --format=json" % (N, P))
# The command of the item `value`: the owner's, never run by a skill.
# `read -rs` takes the pasted value without showing it on the terminal.
GOLDEN_HOW = ('read -rs T && printf %%s "$T" | gcloud secrets versions add %s --project=%s '
              '--data-file=- ; unset T' % (N, P))
VALUE_ITEM = {"item": "value", "reason": "manual", "how": GOLDEN_HOW}

SECRET = {"labels": {"aleogr-platform": "shared"},
          "name": "projects/123456789012/secrets/%s" % N, "replication": {"automatic": {}}}
VERSION = {"name": "projects/123456789012/secrets/%s/versions/7" % N, "state": "ENABLED"}
RESOURCE = {"type": "secret", "id": "%s/%s" % (P, N), "name": N,
            "labels": {"aleogr-platform": "shared"}}


def ok(obj):
    return common.Completed(0, json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


MISSING = err("(gcloud.secrets.describe) NOT_FOUND: Secret [projects/123456789012/secrets/%s] "
              "not found or has no versions." % N)
API_OFF = err("PERMISSION_DENIED: Secret Manager API has not been used in project %s before "
              "or it is disabled.\n  reason: SERVICE_DISABLED" % P)
DENIED = err("(gcloud.secrets.describe) PERMISSION_DENIED: Permission "
             "'secretmanager.secrets.get' denied (or it may not exist).")
CREATED = common.Completed(0, "", "Created secret [%s].\n" % N)
CONFLICT = err("(gcloud.secrets.create) Resource in projects [%s] is the subject of a "
               "conflict: Secret [projects/123456789012/secrets/%s] already exists." % (P, N))
ALREADY = err("(gcloud.secrets.create) ALREADY_EXISTS: Secret exists.")


class FakeContext(common.Context):
    def __init__(self, args, describes, versions, write, read_only=False):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill,
                                args.get("mode") or skill.DEFAULT_MODE, args,
                                read_only=read_only)
        self.answers = {GOLDEN_DESCRIBE: list(describes), GOLDEN_VERSIONS: list(versions)}
        self.write_answer = write
        self.ran = []
        self.writes = []

    def execute(self, argv, timeout=None):
        line = " ".join(argv)
        self.ran.append(line)
        if common.read_refusal(argv) is None:
            answers = self.answers.get(line)
            return answers.pop(0) if answers else common.Completed(1, "", "ERROR: no answer")
        # Reached only through ctx.write, after the allowlist of writes accepted argv.
        self.writes.append(list(argv))
        return self.write_answer


def run(describes=(MISSING,), versions=(), write=CREATED, **over):
    args = dict(ARGS, **over)
    args = {k: v for k, v in args.items() if v is not None}
    ctx = FakeContext(args, describes, versions, write)
    return skill.run(dict(args), ctx), ctx


def outputs(r):
    return r.block["outputs"]


class TestGoldenCommands(unittest.TestCase):
    def test_the_create_argument_for_argument(self):
        r, ctx = run(describes=(MISSING, ok(SECRET)), versions=(ok([]),))
        self.assertEqual(ctx.writes, [GOLDEN_CREATE.split(" ")])
        self.assertEqual(ctx.writes, [[
            "gcloud", "secrets", "create", "cloudflare-dns", "--project=demo-shared-ab12",
            "--replication-policy=automatic", "--labels=aleogr-platform=shared"]])
        self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE, GOLDEN_CREATE, GOLDEN_DESCRIBE,
                                   GOLDEN_VERSIONS])
        self.assertEqual(ctx.writes_run, [GOLDEN_CREATE])
        self.assertIsNone(common.write_refusal(SKILL, ctx.writes[0], root=ROOT))
        self.assertEqual(r.status, "created")

    def test_the_block_of_a_create(self):
        r, _ = run(describes=(MISSING, ok(SECRET)), versions=(ok([]),))
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("cloud", "gcp", "secret-setup", "apply", "created"))
        self.assertEqual(b["resources"], [RESOURCE])
        self.assertEqual(b["outputs"], {"secret": "empty", "name": N})
        self.assertEqual(b["cost"], skill.COST)
        self.assertEqual(b["cost"]["fixed"], False)
        self.assertEqual(b["pending"], [VALUE_ITEM])
        self.assertEqual(r.lines[:2], [skill.COST_LINE, "Created %s." % (skill.WHAT % (N, P))])
        self.assertEqual(r.lines[-3:], ["```bash", GOLDEN_HOW, "```"])

    def test_the_create_is_this_skill_s_only(self):
        argv = skill.create_command(P, N)
        self.assertEqual(argv, GOLDEN_CREATE.split(" "))
        for name in common.WRITE_SHAPES:
            self.assertEqual(common.write_refusal(name, argv) is None, name == SKILL, name)
        self.assertEqual(len(common.WRITE_SHAPES[SKILL]), 1)
        self.assertEqual(common.WRITE_TOOLS[SKILL], "gcloud")
        self.assertIsNotNone(common.read_refusal(argv), "the create is not a read")

    def test_neighbours_of_the_create_are_refused(self):
        create = GOLDEN_CREATE.split(" ")
        neighbours = [
            create + ["--data-file=-"],
            create + ["--data-file=/etc/hostname"],
            create + ["--quiet"],
            create[:5] + ["--replication-policy=user-managed", "--locations=us-central1"]
            + create[6:],
            create[:6],
            create[:5] + create[6:],
            create[:6] + ["--labels=aleogr-platform=other"],
            create[:6] + ["--labels=aleogr-platform=shared,x=y"],
            create[:4] + create[5:],
            create[:4] + ["--project", P] + create[5:],
            create[:3] + ["Cloudflare"] + create[4:],
            create[:3] + ["projects/%s/secrets/%s" % (P, N)] + create[4:],
            create[:3] + ["a" * 64] + create[4:],
            create[:3] + ["access"] + create[4:],
            create[:3] + ["delete"] + create[4:],
            create[:1] + ["beta"] + create[1:],
            create[:5] + ["--expire-time=2027-01-01T00:00:00Z"] + create[5:],
            create[:5] + ["--kms-key-name=x"] + create[5:],
            [create[0], create[1], create[2], create[3], create[5], create[4], create[6]],
            ["gcloud", "secrets", "update", N, "--project=%s" % P,
             "--update-labels=aleogr-platform=shared"],
        ]
        for argv in neighbours:
            with self.subTest(argv=" ".join(argv)):
                self.assertIsNotNone(common.write_refusal(SKILL, argv, root=ROOT))

    def test_what_this_skill_never_does(self):
        """It never adds, reads, disables or destroys a version, never deletes the
        secret and never touches its policy: refused by its allowlist, and by ctx.write
        before anything runs."""
        never = [
            GOLDEN_HOW,
            "gcloud secrets versions add %s --project=%s --data-file=/etc/hostname" % (N, P),
            "gcloud secrets versions access latest --secret=%s --project=%s" % (N, P),
            "gcloud secrets versions access 1 --secret=%s --project=%s" % (N, P),
            "gcloud secrets versions destroy 1 --secret=%s --project=%s" % (N, P),
            "gcloud secrets versions disable 1 --secret=%s --project=%s" % (N, P),
            "gcloud secrets versions enable 1 --secret=%s --project=%s" % (N, P),
            "gcloud secrets delete %s --project=%s" % (N, P),
            "gcloud secrets delete %s --project=%s --quiet" % (N, P),
            "gcloud secrets set-iam-policy %s policy.json --project=%s" % (N, P),
            "gcloud secrets add-iam-policy-binding %s --project=%s "
            "--member=user:o@example.dev --role=roles/secretmanager.secretAccessor" % (N, P),
            "gcloud secrets remove-iam-policy-binding %s --project=%s "
            "--member=user:o@example.dev --role=roles/secretmanager.secretAccessor" % (N, P),
            "gcloud secrets update %s --project=%s --remove-labels=aleogr-platform" % (N, P),
        ]
        ctx = FakeContext(dict(ARGS), (), (), CREATED)
        self.assertTrue(ctx.writable)
        for text in never:
            argv = text.split(" ")
            with self.subTest(cmd=text):
                self.assertIsNotNone(common.write_refusal(SKILL, argv, root=ROOT))
                with self.assertRaises(common.WriteRefused):
                    ctx.write(argv)
                with self.assertRaises((common.WriteRefused, common.ReadRefused)):
                    ctx.run(argv)
                with self.assertRaises(common.ReadRefused):
                    ctx.read(argv)
        self.assertEqual((ctx.ran, ctx.writes, ctx.writes_run), ([], [], []))

    def test_the_module_builds_no_command_on_a_version_but_the_list(self):
        for name in (SKILL, "gcp_secret-describe"):
            with open(load_skill(PLUGIN, name).__file__, encoding="utf-8") as f:
                text = f.read()
            code = "\n".join(l for l in text.split("\n") if not l.strip().startswith("#"))
            for word in ('"access"', '"destroy"', '"disable"', '"delete"', '"add"',
                         "read_secret", "common.run(", "subprocess"):
                self.assertNotIn(word, code, (name, word))
        # The command of the item is text for the owner, never an argv.
        self.assertIsInstance(skill.value_how(P, N), str)


class TestGates(unittest.TestCase):
    """No write command is built unless mode=apply, the arguments are valid and the read
    found the secret missing."""

    def assert_no_write(self, r, ctx, status):
        self.assertEqual(r.status, status)
        self.assertEqual((ctx.writes, ctx.writes_run), ([], []))
        self.assertEqual(r.block["cost"], skill.COST)

    def test_mode_absent_is_a_plan(self):
        r, ctx = run(mode=None)
        self.assert_no_write(r, ctx, "would-create")
        self.assertEqual(r.block["mode"], "plan")
        self.assertEqual(outputs(r), {"secret": "missing", "name": N})
        self.assertEqual(r.block["resources"], [])
        self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE])

    def test_mode_plan_says_what_it_would_create(self):
        r, ctx = run(mode="plan")
        self.assert_no_write(r, ctx, "would-create")
        self.assertEqual(r.lines[:3], [
            "The secret %s does not exist in %s." % (N, P), skill.COST_LINE,
            "A run with mode=apply would create the secret %s in %s, empty, with automatic "
            "replication and the label aleogr-platform=shared." % (N, P)])
        self.assertEqual(r.block["pending"], [VALUE_ITEM])

    def test_the_plan_with_the_api_off(self):
        r, ctx = run(describes=(API_OFF,), mode="plan")
        self.assert_no_write(r, ctx, "would-create")
        self.assertEqual(outputs(r)["secret"], "missing")
        self.assertIn("The Secret Manager API is off in %s" % P, r.lines[0])

    def test_mode_with_another_value(self):
        for mode in ("Apply", "yes", "", "dry-run"):
            with self.subTest(mode=mode):
                r, ctx = run(mode=mode)
                self.assert_no_write(r, ctx, "failed")
                self.assertEqual(r.block["mode"], "plan")
                self.assertEqual(r.lines, ["mode must be plan or apply."])
                self.assertEqual(ctx.ran, [])

    def test_read_only_refuses_the_write(self):
        ctx = FakeContext(dict(ARGS), (), (), CREATED, read_only=True)
        self.assertFalse(ctx.writable)
        with self.assertRaises(common.WriteRefused):
            ctx.write(skill.create_command(P, N))
        self.assertEqual(ctx.writes, [])

    def test_a_plan_s_context_refuses_the_write(self):
        ctx = FakeContext(dict(ARGS, mode="plan"), (), (), CREATED)
        with self.assertRaises(common.WriteRefused):
            ctx.write(skill.create_command(P, N))
        self.assertEqual(ctx.writes, [])

    def test_arguments(self):
        cases = [({"projectId": None}, "projectId is missing."),
                 ({"secret": None}, "secret is missing."),
                 ({"projectId": "Bad-id"}, "projectId is not a valid GCP project id."),
                 ({"secret": "Cloudflare"}, "secret must have 1 to 63"),
                 ({"secret": "a" * 64}, "secret must have 1 to 63"),
                 ({"secret": "x --data-file=-"}, "secret must have 1 to 63"),
                 ({"secret": "access"}, "secret is a name this tooling does not read"),
                 ({"secret": "delete"}, "secret is a name this tooling does not read")]
        for over, line in cases:
            with self.subTest(over=over):
                r, ctx = run(**over)
                self.assert_no_write(r, ctx, "failed")
                self.assertTrue(r.lines[0].startswith(line), r.lines)
                self.assertEqual(ctx.ran, [])
                self.assertEqual(outputs(r), {"secret": None, "name": None})
                self.assertEqual(r.block["pending"], [])

    def test_the_read_failed(self):
        for answer in (DENIED, err("UNAVAILABLE"), common.Completed(0, "not json", ""),
                       common.Completed(127, "", "gcloud: command not found")):
            for mode in ("plan", "apply"):
                with self.subTest(answer=answer, mode=mode):
                    r, ctx = run(describes=(answer,), mode=mode)
                    self.assert_no_write(r, ctx, "failed")
                    self.assertEqual(r.lines, [skill.READ_FAILED % (N, P)])
                    self.assertEqual(outputs(r), {"secret": None, "name": N})
                    self.assertEqual(r.block["pending"], [])

    def test_the_versions_could_not_be_read(self):
        r, ctx = run(describes=(ok(SECRET),), versions=(err("PERMISSION_DENIED"),))
        self.assert_no_write(r, ctx, "failed")
        self.assertEqual(r.block["pending"], [])

    def test_an_existing_secret_is_never_touched(self):
        for mode in ("plan", "apply"):
            for versions, secret in ((ok([]), "empty"), (ok([VERSION]), "stored")):
                with self.subTest(mode=mode, secret=secret):
                    r, ctx = run(describes=(ok(SECRET),), versions=(versions,), mode=mode)
                    self.assert_no_write(r, ctx, "unchanged")
                    self.assertEqual(r.block["mode"], mode)
                    self.assertEqual(outputs(r), {"secret": secret, "name": N})
                    self.assertEqual(r.block["resources"], [RESOURCE])
                    self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE, GOLDEN_VERSIONS])
                    self.assertEqual(r.lines[0], "The secret %s already exists in %s; nothing "
                                                 "was changed." % (N, P))

    def test_an_existing_secret_with_other_labels_is_left_as_it_is(self):
        other = dict(SECRET, labels={"team": "x"})
        r, ctx = run(describes=(ok(other),), versions=(ok([]),))
        self.assert_no_write(r, ctx, "unchanged")
        self.assertEqual(r.block["resources"][0]["labels"], {"team": "x"})


class TestTheItemValue(unittest.TestCase):
    """The item `value`, with the command that stores it, is in the result whenever the
    run read that no version is enabled, and never when one is."""

    def assert_item(self, r, present):
        text = common.render_answer(r)
        if present:
            self.assertEqual(r.block["pending"], [VALUE_ITEM])
            self.assertIn("```bash\n%s\n```" % GOLDEN_HOW, text)
        else:
            self.assertEqual(r.block["pending"], [])
            self.assertNotIn("versions add", text)
            self.assertNotIn("data-file", text)

    def test_how_is_the_plan_s_command(self):
        self.assertEqual(skill.value_how(P, N), GOLDEN_HOW)
        self.assertEqual(skill.value_item(P, N), VALUE_ITEM)
        self.assertIn(" --data-file=- ", GOLDEN_HOW,
                      "the value is typed at the prompt, never an argument or a file")
        self.assertTrue(GOLDEN_HOW.startswith("read -rs T && "),
                        "the pasted value is not shown on the terminal")

    def test_present_while_no_version_is_enabled(self):
        cases = {
            "plan, missing": dict(mode="plan"),
            "plan, the API off": dict(describes=(API_OFF,), mode="plan"),
            "plan, empty": dict(describes=(ok(SECRET),), versions=(ok([]),), mode="plan"),
            "apply, empty": dict(describes=(ok(SECRET),), versions=(ok([]),)),
            "apply, created": dict(describes=(MISSING, ok(SECRET)), versions=(ok([]),)),
            "apply, created, not read again": dict(describes=(MISSING, DENIED)),
            "apply, created, still read as missing": dict(describes=(MISSING, MISSING)),
            "apply, appeared, empty": dict(describes=(MISSING, ok(SECRET)), versions=(ok([]),),
                                           write=CONFLICT),
        }
        for name, kw in cases.items():
            with self.subTest(case=name):
                r, _ = run(**kw)
                self.assertNotEqual(r.status, "failed")
                self.assertNotEqual(outputs(r)["secret"], "stored")
                self.assert_item(r, True)

    def test_absent_when_stored(self):
        cases = {
            "plan": dict(describes=(ok(SECRET),), versions=(ok([VERSION]),), mode="plan"),
            "apply": dict(describes=(ok(SECRET),), versions=(ok([VERSION]),)),
            "appeared": dict(describes=(MISSING, ok(SECRET)), versions=(ok([VERSION]),),
                             write=ALREADY),
            "created and stored at once": dict(describes=(MISSING, ok(SECRET)),
                                               versions=(ok([VERSION]),)),
        }
        for name, kw in cases.items():
            with self.subTest(case=name):
                r, _ = run(**kw)
                self.assertEqual(outputs(r)["secret"], "stored")
                self.assert_item(r, False)

    def test_absent_when_the_run_failed(self):
        # Nothing is known to hold a value in: the item would name a command that fails.
        for kw in (dict(describes=(DENIED,)), dict(write=err("PERMISSION_DENIED")),
                   dict(describes=(MISSING, DENIED), write=CONFLICT), dict(mode="x")):
            r, _ = run(**kw)
            self.assertEqual(r.status, "failed")
            self.assert_item(r, False)


class TestPaths(unittest.TestCase):
    def test_a_create_that_fails_says_only_the_sentence(self):
        for text in ("(gcloud.secrets.create) PERMISSION_DENIED: Permission "
                     "'secretmanager.secrets.create' denied for resource 'projects/%s'" % P,
                     "INVALID_ARGUMENT", ""):
            with self.subTest(text=text):
                r, ctx = run(write=err(text))
                self.assertEqual(r.status, "failed")
                self.assertEqual(r.lines, [skill.CREATE_FAILED % (N, P)])
                self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE, GOLDEN_CREATE],
                                 "nothing is read again after a create that failed")
                self.assertEqual(outputs(r), {"secret": None, "name": N})
                self.assertEqual(r.block["resources"], [])
                out = common.render_answer(r)
                for word in ("PERMISSION_DENIED", "SERVICE_DISABLED", "secretmanager.secrets",
                             "INVALID_ARGUMENT", "ERROR"):
                    self.assertNotIn(word, out)

    def test_a_create_refused_because_the_api_is_off_says_so(self):
        # The API is off, or was enabled moments ago and does not answer yet: a sentence
        # of its own and `apiOff` in the outputs, so a caller that enabled it can wait
        # and try again. Nothing of gcloud's text, nothing read again, no item value.
        for text in ("Secret Manager API has not been used in project x\n reason: "
                     "SERVICE_DISABLED",
                     "PERMISSION_DENIED: Secret Manager API has not been used in project %s "
                     "before or it is disabled." % P,
                     "API [secretmanager.googleapis.com] not enabled on project [%s]" % P):
            for describes in ((MISSING,), (API_OFF,)):
                with self.subTest(text=text, describes=describes):
                    r, ctx = run(describes=describes, write=err(text))
                    self.assertEqual(r.status, "failed")
                    self.assertEqual(r.lines, [skill.CREATE_API_OFF % (N, P)])
                    self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE, GOLDEN_CREATE])
                    self.assertEqual(outputs(r), {"secret": None, "name": N, "apiOff": True})
                    self.assertEqual(r.block["resources"], [])
                    self.assertEqual(r.block["pending"], [])
                    out = common.render_answer(r)
                    for word in ("PERMISSION_DENIED", "SERVICE_DISABLED", "ERROR",
                                 "has not been used"):
                        self.assertNotIn(word, out)

    def test_api_off_is_in_the_outputs_of_no_other_ending(self):
        for kw in (dict(describes=(MISSING, ok(SECRET)), versions=(ok([]),)),
                   dict(describes=(ok(SECRET),), versions=(ok([VERSION]),)),
                   dict(describes=(DENIED,)), dict(mode="plan"), dict(describes=(API_OFF,),
                                                                      mode="plan"),
                   dict(write=err("PERMISSION_DENIED: denied"))):
            with self.subTest(kw=kw):
                r, _ = run(**kw)
                self.assertNotIn("apiOff", outputs(r))

    def test_already_exists_is_read_again_by_text(self):
        for write in (CONFLICT, ALREADY,
                      common.Completed(1, "ALREADY_EXISTS", ""),
                      common.Completed(2, "", "ERROR: Secret [x] already exists.")):
            with self.subTest(write=write):
                r, ctx = run(describes=(MISSING, ok(SECRET)), versions=(ok([]),), write=write)
                self.assertEqual(r.status, "unchanged")
                self.assertEqual(r.lines[0], skill.APPEARED)
                self.assertEqual(ctx.ran, [GOLDEN_DESCRIBE, GOLDEN_CREATE, GOLDEN_DESCRIBE,
                                           GOLDEN_VERSIONS])
                self.assertEqual(len(ctx.writes), 1, "the create is not tried again")
                self.assertEqual(outputs(r), {"secret": "empty", "name": N})
                self.assertEqual(r.block["resources"], [RESOURCE])
                out = common.render_answer(r)
                for word in ("ALREADY_EXISTS", "conflict", "123456789012"):
                    self.assertNotIn(word, out)

    def test_already_exists_with_a_zero_exit_is_a_create(self):
        r, _ = run(describes=(MISSING, ok(SECRET)), versions=(ok([]),),
                   write=common.Completed(0, "", "note: already exists"))
        self.assertEqual(r.status, "created")

    def test_appeared_but_not_confirmed(self):
        for again in (DENIED, MISSING, API_OFF, common.Completed(0, "nope", ""),
                      ok(dict(SECRET, name="projects/1/secrets/other"))):
            with self.subTest(again=again):
                r, ctx = run(describes=(MISSING, again), write=CONFLICT)
                self.assertEqual(r.status, "failed")
                self.assertEqual(r.lines, [skill.NOT_CONFIRMED % (N, P)])
                self.assertEqual(outputs(r), {"secret": None, "name": N})
                self.assertEqual(len(ctx.writes), 1)

    def test_nothing_read_before_the_create_is_kept(self):
        # The first read said missing; the result after the create is what the second
        # read shows (here: another run stored a value at once).
        r, _ = run(describes=(MISSING, ok(dict(SECRET, labels={"aleogr-platform": "shared",
                                                               "more": "x"}))),
                   versions=(ok([VERSION]),))
        self.assertEqual(r.status, "created")
        self.assertEqual(outputs(r)["secret"], "stored")
        self.assertEqual(r.block["resources"][0]["labels"],
                         {"aleogr-platform": "shared", "more": "x"})

    def test_created_whatever_the_second_read_shows(self):
        for again, versions in ((DENIED, ()), (MISSING, ()), (API_OFF, ()),
                                (ok(SECRET), (err("UNAVAILABLE"),))):
            with self.subTest(again=again):
                r, ctx = run(describes=(MISSING, again), versions=versions)
                self.assertEqual(r.status, "created")
                self.assertEqual(outputs(r), {"secret": "empty", "name": N})
                self.assertEqual(r.block["resources"], [RESOURCE])
                self.assertIn(skill.CREATED_NOT_READ, r.lines)
                self.assertEqual(r.block["pending"], [VALUE_ITEM])
                self.assertEqual(len(ctx.writes), 1)

    def test_the_cost_line_comes_before_the_create_is_reported(self):
        r, _ = run(describes=(MISSING, ok(SECRET)), versions=(ok([]),))
        self.assertLess(r.lines.index(skill.COST_LINE),
                        [i for i, l in enumerate(r.lines) if l.startswith("Created")][0])

    def test_nothing_of_gcloud_s_answer_is_printed(self):
        key = "fixture-key-000000000000000000000000"
        secret = dict(SECRET, payload=key, etag="\"0000000000000000\"")
        version = dict(VERSION, payload=key)
        for kw in (dict(describes=(MISSING, ok(secret)), versions=(ok([version]),)),
                   dict(describes=(ok(secret),), versions=(ok([version]),), mode="plan"),
                   dict(describes=(MISSING, ok(secret)), versions=(ok([]),), write=CONFLICT)):
            r, _ = run(**kw)
            text = common.render_answer(r) + common.render_json(r)
            for word in (key, "123456789012", "versions/7", "etag", "0000000000000000"):
                self.assertNotIn(word, text)

    def test_through_the_real_ending_of_a_run(self):
        ctx = FakeContext(dict(ARGS), (MISSING, ok(SECRET)), (ok([]),), CREATED)
        result, code, why = common.run_skill(skill, dict(ARGS), ctx)
        self.assertEqual((result.status, code, why), ("created", common.EXIT_OK, None))
        doc = json.loads(common.render_json(result))
        self.assertEqual(doc["outputs"], {"secret": "empty", "name": N})
        self.assertEqual(doc["pending"], [VALUE_ITEM])


if __name__ == "__main__":
    unittest.main()

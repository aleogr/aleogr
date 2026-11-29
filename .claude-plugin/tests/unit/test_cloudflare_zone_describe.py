"""Unit tests of cloudflare_zone-describe: its rules, and that the key is in no output.

Two kinds of test:

- the rules, with a Context whose two places a command runs (execute, execute_secret) are
  replaced, so no provider command runs while ctx.read and ctx.read_secret still check
  every command against the allowlist of this plugin's command;
- the command itself (bin/aleogr-dns-cloudflare, a process), with the fake curl of
  tests/bin and a stand-in gcloud that prints its error text on its standard error, as
  the real one does. The fake gcloud of tests/bin prints a failing response on its
  standard output, which the read of a secret drops: the states of a key that is not
  stored are therefore proven here and not by a scenario.

The scenarios zone-describe-* cover the rest, in the direct mode.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-dns-cloudflare"
SKILL = "cloudflare_zone-describe"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)
TESTS_BIN = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..",
                                          "bin"))

KEY = "fixture-key-000000000000000000000000"
ZONE_ID = "0123456789abcdef0123456789abcdef"
PID = "demo-shared-1"
ARGS = {"projectId": PID, "secret": "cloudflare-dns", "domain": "example.dev"}
SECRET_READ = ["gcloud", "secrets", "versions", "access", "latest",
               "--secret=cloudflare-dns", "--project=demo-shared-1"]
CURL_READ = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30",
             "--config", "-", "--request", "GET",
             "https://api.cloudflare.com/client/v4/zones?name=example.dev"]

NOT_FOUND = ("ERROR: (gcloud.secrets.versions.access) NOT_FOUND: Secret "
             "[projects/111111111111/secrets/cloudflare-dns] not found or has no versions.")
DISABLED = ("ERROR: (gcloud.secrets.versions.access) FAILED_PRECONDITION: Secret Version "
            "[projects/111111111111/secrets/cloudflare-dns/versions/1] is in DISABLED state.")
DESTROYED = DISABLED.replace("DISABLED", "DESTROYED")
API_OFF = ("ERROR: (gcloud.secrets.versions.access) PERMISSION_DENIED: Secret Manager API "
           "has not been used in project demo-shared-1 before or it is disabled.\n"
           "  reason: SERVICE_DISABLED")
DENIED = ("ERROR: (gcloud.secrets.versions.access) PERMISSION_DENIED: Permission "
          "'secretmanager.versions.access' denied for resource "
          "'projects/demo-shared-1/secrets/cloudflare-dns/versions/latest' (or it may not "
          "exist).")


def zones(*names, **more):
    data = {"success": True, "errors": [], "messages": [],
            "result": [{"id": ZONE_ID, "name": n, "status": "active"} for n in names]}
    data.update(more)
    return json.dumps(data)


REFUSED = json.dumps({"success": False, "result": None,
                      "errors": [{"code": 10000, "message": "Authentication error"}]})


class FakeContext(common.Context):
    """The secret's read answers `secret` (a Completed and a value); curl answers `curl`."""

    def __init__(self, secret, curl=None, args=ARGS):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill, "plan", dict(args))
        self.secret, self.curl = secret, curl
        self.calls = []

    def execute_secret(self, argv, timeout=None):
        self.calls.append(("secret", list(argv), None))
        return self.secret

    def execute(self, argv, timeout=None, bearer=None):
        assert common.read_use_refusal(argv, PLUGIN, bearer) is None, argv
        self.calls.append(("read", list(argv), bearer))
        return self.curl


def stored(value=KEY):
    return common.Completed(0, "", ""), common.Hidden(value, common.KEY_SHOWN)


def unread(text, code=1):
    return common.Completed(code, "", text), None


def run_skill(secret, curl=None, args=ARGS):
    ctx = FakeContext(secret, curl, args)
    return skill.run(dict(args), ctx), ctx


def answered(text, code=0, err=""):
    return run_skill(stored(), common.Completed(code, text, err))


def shown(result):
    return common.render_answer(result) + "\n" + json.dumps(result.block)


class TestArguments(unittest.TestCase):
    def check_refused(self, args, sentence):
        r, ctx = run_skill(stored(), common.Completed(0, zones("example.dev"), ""), args)
        self.assertEqual((r.status, ctx.calls, r.block["outputs"]),
                         ("failed", [], {"key": None}))
        self.assertIn(sentence, r.lines[0])
        self.assertEqual(len(r.lines), 1)

    def test_each_argument_is_required(self):
        for name in ("projectId", "secret", "domain"):
            with self.subTest(missing=name):
                args = dict(ARGS)
                del args[name]
                self.check_refused(args, "%s is missing." % name)
                self.check_refused(dict(ARGS, **{name: ""}), "%s is missing." % name)

    def test_invalid_project_id(self):
        for bad in ("Bad-project", "a-b", "demo-shared-", "1demo-shared", "demo_shared_1",
                    "demo-shared-1 --impersonate-service-account=x", "x" * 31,
                    PID + "\n"):
            with self.subTest(projectId=bad):
                self.check_refused(dict(ARGS, projectId=bad), "projectId is not valid")

    def test_invalid_secret(self):
        for bad in ("Cloudflare", "1dns", "-dns", "cloudflare_dns", "a b", "a/b",
                    "projects/x/secrets/y", "a" * 64, "dns\n"):
            with self.subTest(secret=bad):
                self.check_refused(dict(ARGS, secret=bad), "secret is not valid")

    def test_invalid_domain(self):
        for bad in ("Example.dev", "example.DEV", "example", "example.", ".example.dev",
                    "example..dev", "-example.dev", "example-.dev", "example.dev.",
                    "example.d", "example.d3v", "example.dev/zones", "example.dev&name=x",
                    "example.dev?x=1", "example.dev#x", "exa mple.dev", "example.dev\n",
                    "*.example.dev", "ex_ample.dev", "a" * 64 + ".dev", "example.dev:443",
                    "user@example.dev", "exämple.dev", "%65xample.dev",
                    ".".join(["a" * 60] * 4) + ".example.dev"):
            with self.subTest(domain=bad):
                self.check_refused(dict(ARGS, domain=bad), "domain is not valid")

    def test_valid_domains_reach_the_read(self):
        for good in ("example.dev", "a.example.dev", "ex-ample.co.uk", "1example.dev",
                     "a" * 63 + ".dev", "xn--exmple-cua.dev"):
            with self.subTest(domain=good):
                r, ctx = run_skill(stored(), common.Completed(0, zones(good), ""),
                                   dict(ARGS, domain=good))
                self.assertEqual(r.block["outputs"], {"key": "ready"})
                self.assertEqual(ctx.calls[1][1][-1],
                                 "https://api.cloudflare.com/client/v4/zones?name=" + good)


class TestCommands(unittest.TestCase):
    def test_the_two_reads_argument_for_argument(self):
        r, ctx = answered(zones("example.dev"))
        self.assertEqual([c[:2] for c in ctx.calls],
                         [("secret", SECRET_READ), ("read", CURL_READ)])
        self.assertEqual(CURL_READ[1:-1], list(common.CURL_GET))
        self.assertEqual(r.status, "unchanged")

    def test_the_key_goes_to_curl_as_the_hidden_value_read(self):
        secret = stored()
        _, ctx = run_skill(secret, common.Completed(0, zones("example.dev"), ""))
        self.assertIs(ctx.calls[1][2], secret[1])
        self.assertIsNone(ctx.calls[0][2])
        for _, argv, _b in ctx.calls:
            self.assertNotIn(KEY, " ".join(argv))
            self.assertNotIn(KEY, common.show_command(argv))

    def test_both_reads_are_on_this_command_s_allowlist_only(self):
        key = common.Hidden(KEY, common.KEY_SHOWN)
        self.assertIsNone(common.read_use_refusal(SECRET_READ, PLUGIN, None, secret=True))
        self.assertIsNone(common.read_use_refusal(CURL_READ, PLUGIN, key))
        for other in ("aleogr", "aleogr-cloud-gcp", None):
            self.assertIsNotNone(common.read_use_refusal(SECRET_READ, other, None, secret=True))
            self.assertIsNotNone(common.read_use_refusal(CURL_READ, other, key))

    def test_the_module_never_reads_the_value_and_writes_nothing(self):
        with open(skill.__file__, encoding="utf-8") as f:
            text = f.read()
        code = text.split('"""', 2)[2]
        for word in (".value", "ctx.write", "ctx.run(", "print(", "open(", "subprocess",
                     "os.environ", "c.err", "POST", "PUT", "PATCH", "DELETE"):
            self.assertNotIn(word, code, word)
        self.assertFalse(getattr(skill, "WRITES", False))
        self.assertNotIn(SKILL, common.WRITE_SHAPES)


class TestTheSecret(unittest.TestCase):
    def test_not_stored_never_asks_cloudflare(self):
        for text in (NOT_FOUND, DISABLED, DESTROYED, API_OFF,
                     "ERROR: Secret [x] not found or has no versions.",
                     "ERROR: NOT_FOUND: Secret Version [x/versions/latest] not found."):
            with self.subTest(text=text):
                r, ctx = run_skill(unread(text), common.Completed(0, zones("example.dev"), ""))
                self.assertEqual((r.status, r.block["outputs"]),
                                 ("unchanged", {"key": "not stored"}))
                self.assertEqual(r.lines, [skill.NOT_STORED % ("cloudflare-dns", PID)])
                self.assertEqual([c[0] for c in ctx.calls], ["secret"])

    def test_another_failure_is_failed_and_never_asks_cloudflare(self):
        for text, code in ((DENIED, 1), ("", 1), ("gcloud: timed out", 124),
                           ("gcloud: command not found", 127),
                           ("ERROR: (gcloud.secrets.versions.access) You do not currently "
                            "have an active account selected.", 1),
                           ("ERROR: FAILED_PRECONDITION: the billing account is closed", 1),
                           ("ERROR: UNAVAILABLE", 1)):
            with self.subTest(text=text):
                r, ctx = run_skill(unread(text, code),
                                   common.Completed(0, zones("example.dev"), ""))
                self.assertEqual((r.status, r.block["outputs"]), ("failed", {"key": None}))
                self.assertEqual(r.lines, [skill.SECRET_FAILED % ("cloudflare-dns", PID)])
                self.assertEqual([c[0] for c in ctx.calls], ["secret"])

    def test_the_error_text_is_never_shown(self):
        for text in (NOT_FOUND, DISABLED, API_OFF, DENIED):
            r, _ = run_skill(unread(text))
            for word in ("111111111111", "NOT_FOUND", "FAILED_PRECONDITION", "PERMISSION",
                         "SERVICE_DISABLED", "ERROR", "versions/"):
                self.assertNotIn(word, shown(r))

    def test_exit_zero_with_the_words_of_an_error_is_a_stored_value(self):
        """Only a failed read is classified: the value is never matched against a text."""
        r, ctx = run_skill((common.Completed(0, "", NOT_FOUND), common.Hidden(KEY, "<key>")),
                           common.Completed(0, zones("example.dev"), ""))
        self.assertEqual(r.block["outputs"], {"key": "ready"})

    def test_a_stored_value_that_is_not_a_token(self):
        for value in ("", "short", KEY + " ", " " + KEY, "my token is " + KEY, KEY + "\n",
                      KEY + "\r\n", "Bearer " + KEY, KEY + '"\nurl = "https://example.dev',
                      KEY + "\noutput = /tmp/x", "k" * 201, "kéy-000000000000000000000000",
                      KEY + "\x00"):
            with self.subTest(value=repr(value)):
                r, ctx = run_skill(stored(value),
                                   common.Completed(0, zones("example.dev"), ""))
                self.assertEqual((r.status, r.block["outputs"]),
                                 ("unchanged", {"key": "refused"}))
                self.assertEqual(r.lines, [skill.NOT_A_TOKEN % "cloudflare-dns"])
                self.assertEqual([c[0] for c in ctx.calls], ["secret"])
                if value:
                    self.assertNotIn(value, shown(r))
                self.assertNotIn(KEY, shown(r))

    def test_a_value_that_is_not_hidden_is_wrapped_before_it_is_used(self):
        """ctx.read_secret wraps a plain string; the module passes what it was given."""
        r, ctx = run_skill((common.Completed(0, "", ""), KEY),
                           common.Completed(0, zones("example.dev"), ""))
        self.assertIsInstance(ctx.calls[1][2], common.Hidden)
        self.assertEqual(r.block["outputs"], {"key": "ready"})


class TestTheAnswer(unittest.TestCase):
    def test_ready_only_for_exactly_one_zone_of_that_name(self):
        r, _ = answered(zones("example.dev"))
        self.assertEqual((r.status, r.block["outputs"], r.lines),
                         ("unchanged", {"key": "ready"}, [skill.READY % "example.dev"]))
        r, _ = answered(zones("example.dev", result_info={"count": 1}) + "\n")
        self.assertEqual(r.block["outputs"], {"key": "ready"})

    def test_refused_by_cloudflare(self):
        for text in (REFUSED, json.dumps({"success": False}),
                     json.dumps({"success": False, "result": [{"name": "example.dev"}]}),
                     json.dumps({"success": False, "errors": [], "result": []})):
            with self.subTest(text=text):
                r, _ = answered(text)
                self.assertEqual((r.status, r.block["outputs"]),
                                 ("unchanged", {"key": "refused"}))
                self.assertEqual(r.lines,
                                 [skill.KEY_REFUSED % ("example.dev", "cloudflare-dns")])

    def test_no_zone_is_refused_in_its_own_words(self):
        r, _ = answered(zones())
        self.assertEqual((r.status, r.block["outputs"]), ("unchanged", {"key": "refused"}))
        self.assertEqual(r.lines, [skill.NO_ZONE % ("cloudflare-dns", "example.dev")])

    def test_anything_else_is_failed(self):
        for text in ("", "   ", "not json", "<html>502</html>", "null", "[]", "true", "1",
                     '"success"', "{}", '{"success": true}', '{"result": []}',
                     '{"success": "true", "result": []}', '{"success": 1, "result": []}',
                     '{"success": null, "result": []}', '{"success": "false"}',
                     '{"success": 0}', '{"success": true, "result": null}',
                     '{"success": true, "result": {"name": "example.dev"}}',
                     '{"success": true, "result": ["example.dev"]}',
                     '{"success": true, "result": [{}]}',
                     '{"success": true, "result": [{"name": null}]}',
                     zones("example.dev", "example.dev"), zones("example.dev", "other.example"),
                     zones("other.example"), zones("Example.dev"), zones("www.example.dev"),
                     zones("example.dev."), zones("example.dev") + zones("example.dev"),
                     zones("example.dev")[:-1]):
            with self.subTest(text=text):
                r, _ = answered(text)
                self.assertEqual((r.status, r.block["outputs"]), ("failed", {"key": None}))
                self.assertEqual(r.lines, [skill.ANSWER_FAILED % "example.dev"])

    def test_a_curl_that_fails_is_failed_whatever_it_printed(self):
        for code, out, err in ((6, "", "curl: (6) Could not resolve host"),
                               (28, "", "curl: (28) Operation timed out"),
                               (1, zones("example.dev"), ""), (22, REFUSED, ""),
                               (127, "", "curl: command not found"), (124, "", "")):
            with self.subTest(code=code):
                r, ctx = answered(out, code, err)
                self.assertEqual((r.status, r.block["outputs"]), ("failed", {"key": None}))
                self.assertEqual(r.lines, [skill.CURL_FAILED % "example.dev"])
                self.assertEqual(len(ctx.calls), 2)

    def test_nothing_of_the_answer_is_shown(self):
        extra = {"errors": [{"code": 9109, "message": "Secret message of Cloudflare"}],
                 "messages": ["Another message"]}
        for text, err in ((zones("example.dev", **extra), ""), (zones(**extra), ""),
                          (zones("other.example", **extra), ""),
                          (json.dumps(dict(extra, success=False)), ""),
                          ("<html>Secret message of Cloudflare %s</html>" % ZONE_ID, ""),
                          ("", "curl: (6) Secret message of Cloudflare")):
            for code in (0, 1):
                with self.subTest(text=text, code=code):
                    r, _ = answered(text, code, err)
                    for word in (ZONE_ID, "Secret message", "Another message", "9109",
                                 "other.example", "html", "active", "curl: ("):
                        self.assertNotIn(word, shown(r))

    def test_the_key_echoed_by_the_answer_is_never_shown(self):
        """Whatever curl prints back, on either stream, with any exit."""
        for text in (zones("example.dev", messages=[KEY]), zones(messages=[KEY]),
                     json.dumps({"success": False, "errors": [{"message": "Bearer " + KEY}]}),
                     "Authorization: Bearer " + KEY, KEY,
                     zones("example.dev").replace(ZONE_ID, KEY)):
            for code, out, err in ((0, text, ""), (0, text, KEY), (1, text, text),
                                   (1, "", 'header = "Authorization: Bearer %s"' % KEY)):
                with self.subTest(text=text, code=code):
                    r, ctx = answered(out, code, err)
                    self.assertNotIn(KEY, shown(r))
                    self.assertNotIn("fixture-key", shown(r))
                    self.assertNotIn(common.KEY_SHOWN, shown(r))
                    self.assertIn(r.block["outputs"]["key"], ("ready", "refused", None))

    def test_an_answer_whose_zone_name_is_the_key_is_not_ready(self):
        """The runner writes the key `<key>` in what curl printed: a zone can never be
        matched through it."""
        args = dict(ARGS)
        r, _ = run_skill(stored(), common.Completed(0, zones(KEY), ""), args)
        self.assertEqual(r.block["outputs"], {"key": None})

    def test_the_result_block(self):
        for r in (answered(zones("example.dev"))[0], answered(REFUSED)[0],
                  answered("x")[0], run_skill(unread(NOT_FOUND))[0],
                  run_skill(stored(), None, dict(ARGS, domain="X"))[0]):
            b = r.block
            self.assertEqual((b["family"], b["provider"], b["action"], b["mode"]),
                             ("dns", "cloudflare", "zone-describe", "plan"))
            self.assertEqual((list(b["outputs"]), b["resources"], b["pending"]),
                             (["key"], [], []))
            self.assertIn(b["outputs"]["key"], ("ready", "not stored", "refused", None))
            self.assertEqual(b["status"], "failed" if b["outputs"]["key"] is None
                             else "unchanged")


STAND_IN_GCLOUD = """#!/bin/sh
# A gcloud that answers as the real one does: a value on its standard output, an error
# on its standard error.
echo "$*" >> "$FAKE_LOG"
[ -f "$STAND_IN/gcloud.out" ] && cat "$STAND_IN/gcloud.out"
[ -f "$STAND_IN/gcloud.err" ] && cat "$STAND_IN/gcloud.err" >&2
exit "$(cat "$STAND_IN/gcloud.code")"
"""
CURL_RESPONSE = ("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_GET_"
                 "https:__api.cloudflare.com_client_v4_zones?name=example.dev.txt")
CURL_LINE = ("curl --disable --silent --show-error --max-time 30 --config - --request GET "
             "https://api.cloudflare.com/client/v4/zones?name=example.dev <<< header = "
             '"Authorization: Bearer %s"' % KEY)
SECRET_LINE = "secrets versions access latest --secret=cloudflare-dns --project=demo-shared-1"


class TestTheCommand(unittest.TestCase):
    """bin/aleogr-dns-cloudflare as a process: the real runners, the fake curl."""

    def setUp(self):
        self.folder = tempfile.mkdtemp(prefix="aleogr-zone-")
        self.addCleanup(shutil.rmtree, self.folder, ignore_errors=True)
        self.bins = os.path.join(self.folder, "bin")
        self.responses = os.path.join(self.folder, "responses")
        self.cwd = os.path.join(self.folder, "cwd")
        for d in (self.bins, self.responses, self.cwd):
            os.makedirs(d)
        self.log = os.path.join(self.folder, "log")
        self.script("gcloud", STAND_IN_GCLOUD)
        self.script("curl", '#!/bin/sh\nexec "%s/curl" "$@"\n' % TESTS_BIN)

    def script(self, name, text):
        path = os.path.join(self.bins, name)
        with open(path, "w") as f:
            f.write(text)
        os.chmod(path, 0o755)

    def put(self, name, text):
        with open(os.path.join(self.folder, name), "w") as f:
            f.write(text)

    def run_command(self, gcloud=(0, KEY + "\n", ""), curl=None, curl_fails=False,
                    args=ARGS, options=()):
        """(exit code, stdout, stderr, call log) of one run; `curl` is the fake's answer."""
        if os.path.exists(self.log):
            os.remove(self.log)
        for name in os.listdir(self.responses):
            os.remove(os.path.join(self.responses, name))
        self.put("gcloud.code", "%d\n" % gcloud[0])
        self.put("gcloud.out", gcloud[1])
        self.put("gcloud.err", gcloud[2])
        if curl is not None:
            name = CURL_RESPONSE + (".exit1" if curl_fails else "")
            with open(os.path.join(self.responses, name), "w") as f:
                f.write(curl)
        env = dict(os.environ, PATH=self.bins + os.pathsep + os.environ["PATH"],
                   FAKE_LOG=self.log, FAKE_RESPONSES=self.responses, STAND_IN=self.folder,
                   PYTHONDONTWRITEBYTECODE="1")
        for name in ("FAKE_STDIN", "FAKE_AFTER", "FAKE_FOLDER"):
            env.pop(name, None)
        argv = ([os.path.join(ROOT, "bin", PLUGIN)] + list(options) + [SKILL]
                + ["%s=%s" % kv for kv in args.items()])
        p = subprocess.run(argv, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                           stderr=subprocess.PIPE, cwd=self.cwd, env=env, timeout=120)
        calls = []
        if os.path.exists(self.log):
            with open(self.log) as f:
                calls = f.read().splitlines()
        return p.returncode, p.stdout.decode("utf-8"), p.stderr.decode("utf-8"), calls

    CASES = (
        # name, gcloud (code, out, err), curl's answer, curl fails, key, status, curl runs
        ("ready", (0, KEY + "\n", ""), zones("example.dev"), False, "ready", "unchanged", True),
        ("ready, pasted with a carriage return", (0, KEY + "\r\n", ""), zones("example.dev"),
         False, "ready", "unchanged", True),
        ("ready, the key echoed", (0, KEY + "\n", ""), zones("example.dev", messages=[KEY]),
         False, "ready", "unchanged", True),
        ("ready, gcloud warns", (0, KEY + "\n", "WARNING: %s was read\n" % KEY),
         zones("example.dev"), False, "ready", "unchanged", True),
        ("refused", (0, KEY + "\n", ""), REFUSED, False, "refused", "unchanged", True),
        ("refused, the key echoed", (0, KEY + "\n", ""),
         json.dumps({"success": False, "errors": [{"message": "Bearer " + KEY}]}), False,
         "refused", "unchanged", True),
        ("no zone", (0, KEY + "\n", ""), zones(), False, "refused", "unchanged", True),
        ("not json, the key echoed", (0, KEY + "\n", ""),
         "<html>Authorization: Bearer %s</html>" % KEY, False, None, "failed", True),
        ("no answer", (0, KEY + "\n", ""), "", False, None, "failed", True),
        ("curl fails", (0, KEY + "\n", ""), "curl: (6) Could not resolve host\n", True,
         None, "failed", True),
        ("curl fails, the key echoed", (0, KEY + "\n", ""),
         'curl: (26) header = "Authorization: Bearer %s"\n' % KEY, True, None, "failed", True),
        ("not a token", (0, "my token is %s\n" % KEY, ""), zones("example.dev"), False,
         "refused", "unchanged", False),
        ("two lines", (0, "%s\n%s\n" % (KEY, KEY), ""), zones("example.dev"), False,
         "refused", "unchanged", False),
        ("an empty value", (0, "", ""), zones("example.dev"), False, "refused", "unchanged",
         False),
        ("the secret is missing", (1, "", NOT_FOUND + "\n"), zones("example.dev"), False,
         "not stored", "unchanged", False),
        ("the version is disabled", (1, "", DISABLED + "\n"), zones("example.dev"), False,
         "not stored", "unchanged", False),
        ("the API is off", (1, "", API_OFF + "\n"), zones("example.dev"), False,
         "not stored", "unchanged", False),
        ("the read is denied", (1, "", DENIED + "\n"), zones("example.dev"), False, None,
         "failed", False),
        ("a failed read that printed the key", (1, KEY + "\n", "ERROR: UNAVAILABLE\n"),
         zones("example.dev"), False, None, "failed", False),
        ("a failed read whose stdout says NOT_FOUND", (1, NOT_FOUND + "\n", ""),
         zones("example.dev"), False, None, "failed", False),
    )

    def test_every_state_and_the_key_in_no_output(self):
        for name, gcloud, curl, fails, key, status, curl_runs in self.CASES:
            for options in ((), ("--json",), ("--read-only",), ("--read-only", "--json")):
                with self.subTest(case=name, options=options):
                    code, out, err, calls = self.run_command(gcloud, curl, fails,
                                                             options=options)
                    self.assertEqual(code, 0, err)
                    # The key: nowhere, in any form the fixtures hold.
                    for text in (out, err):
                        self.assertNotIn(KEY, text)
                        self.assertNotIn("fixture-key", text)
                        self.assertNotIn("Bearer", text)
                        self.assertNotIn(ZONE_ID, text)
                    # The commands shown are the commands run, and no other.
                    plus = [line for line in err.splitlines() if line.startswith("+ ")]
                    want = ["+ gcloud " + SECRET_LINE]
                    if curl_runs:
                        want.append("+ " + " ".join(CURL_READ[:-1])
                                    + " 'https://api.cloudflare.com/client/v4/zones"
                                      "?name=example.dev'")
                    self.assertEqual(plus, want)
                    self.assertEqual(calls, [SECRET_LINE] + ([CURL_LINE] if curl_runs else []))
                    if "--json" in options:
                        doc = json.loads(out)
                        self.assertEqual((doc["status"], doc["outputs"]),
                                         (status, {"key": key}))
                        self.assertNotIn("key>", out)
                    else:
                        self.assertIn('"status": "%s"' % status, out)
                        self.assertIn('"key": %s' % json.dumps(key), out)
                        self.assertIn("```aleogr-result", out)

    def test_invalid_arguments_run_nothing(self):
        for args in (dict(ARGS, domain="Example.dev"), dict(ARGS, secret="a b"),
                     dict(ARGS, projectId="x"), {"projectId": PID, "domain": "example.dev"}):
            with self.subTest(args=args):
                code, out, err, calls = self.run_command(args=args, options=("--json",),
                                                         curl=zones("example.dev"))
                doc = json.loads(out)
                self.assertEqual((code, calls, doc["status"], doc["outputs"]),
                                 (0, [], "failed", {"key": None}))
                self.assertNotIn("+ ", err)

    def test_mode_apply_writes_nothing(self):
        """The skill has no mode: `mode=apply` changes nothing of what runs."""
        code, out, err, calls = self.run_command(curl=zones("example.dev"),
                                                 args=dict(ARGS, mode="apply"))
        self.assertNotIn(KEY, out + err)
        for line in calls:
            self.assertTrue(line == SECRET_LINE or line == CURL_LINE, line)

    def test_the_fake_gcloud_s_failing_answer_of_the_secret_s_read_is_on_its_standard_error(self):
        """Why a scenario can show the not stored states (zone-describe-not-stored,
        -disabled, -api-off): the fake prints a `.exit1` response of `gcloud secrets
        versions access` on its standard error, where gcloud writes its errors, and
        nothing on its standard output, which the read of a secret drops. Every other
        failing response of the fake stays on its standard output."""
        name = "secrets_versions_access.txt.exit1"
        with open(os.path.join(self.responses, name), "w") as f:
            f.write(NOT_FOUND + "\n")
        with open(os.path.join(self.responses, "secrets_describe.txt.exit1"), "w") as f:
            f.write(NOT_FOUND + "\n")
        env = dict(os.environ, FAKE_LOG=self.log, FAKE_RESPONSES=self.responses)
        p = subprocess.run([os.path.join(TESTS_BIN, "gcloud")] + SECRET_READ[1:],
                           stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                           stderr=subprocess.PIPE, env=env, timeout=30)
        self.assertEqual((p.returncode, p.stdout), (1, b""))
        self.assertIn(b"NOT_FOUND", p.stderr)
        other = subprocess.run([os.path.join(TESTS_BIN, "gcloud"), "secrets", "describe",
                                "cloudflare-dns", "--project=" + PID, "--format=json"],
                               stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                               stderr=subprocess.PIPE, env=env, timeout=30)
        self.assertEqual((other.returncode, other.stderr), (1, b""))
        self.assertIn(b"NOT_FOUND", other.stdout)

if __name__ == "__main__":
    unittest.main()

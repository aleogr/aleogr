"""Unit tests of what the shared module holds for the key of the DNS provider: the reads
of one plugin's command (PLUGIN_READS), the hidden read of a secret (read_secret), the
one standard input the runner builds (bearer=), the key's validation, and the fake curl
of the scenarios. Also the skeleton of the plugin aleogr-dns-cloudflare.

Run: python3 -m unittest discover -s .claude-plugin/tests/unit
No provider is reached: the runner's tests use stand-in commands in a temporary folder.
The only key is the fictitious one of the fixtures.
"""

import copy
import io
import json
import os
import pickle
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.dont_write_bytecode = True

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from helpers import PLUGINS, plugin_commands, plugin_root  # noqa: E402

import aleogr_common as common  # noqa: E402

DNS = "aleogr-dns-cloudflare"
OTHERS = [n for n in plugin_commands() if n != DNS]
KEY = "fixture-key-000000000000000000000000"
URL = "https://api.cloudflare.com/client/v4/zones?name=example.dev"
SECRET = ["gcloud", "secrets", "versions", "access", "latest", "--secret=cloudflare-dns",
          "--project=demo-shared-1"]
CURL = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30", "--config", "-", "--request",
        "GET", URL]
STDIN = 'header = "Authorization: Bearer %s"\n' % KEY
TESTS_BIN = os.path.normpath(os.path.join(HERE, "..", "bin"))


def key():
    return common.Hidden(KEY, "<key>")


# Commands beside the two shapes: each is refused in the DNS plugin's command too.
SECRET_NEIGHBOURS = [
    SECRET + ["--format=json"],
    SECRET + ["--out-file=/tmp/x"],
    SECRET[:-1],
    SECRET[:-2] + [SECRET[-1]],
    SECRET[:5] + [SECRET[6], SECRET[5]],
    SECRET[:4] + ["1"] + SECRET[5:],
    SECRET[:5] + ["--secret=Cloudflare"] + SECRET[6:],
    SECRET[:5] + ["--secret", "cloudflare-dns"] + SECRET[6:],
    SECRET[:5] + ["--secret=" + "a" * 64] + SECRET[6:],
    SECRET[:6] + ["--project=x"],
    ["gcloud", "beta"] + SECRET[1:],
    ["gcloud", "alpha"] + SECRET[1:],
    ["gcloud", "secrets", "versions", "access", "latest", "--secret=cloudflare-dns"],
    ["gcloud", "secrets", "versions", "access", "--secret=cloudflare-dns",
     "--project=demo-shared-1", "latest"],
    ["gcloud", "secrets", "versions", "access", "projects/demo-shared-1/secrets/x/versions/1"],
    SECRET + ["--impersonate-service-account=a@demo-shared-1.iam.gserviceaccount.com"],
]
CURL_NEIGHBOURS = [
    ["curl", URL],
    ["curl", "--disable", "--silent", "--show-error", "--max-time", "30", "--request", "GET", URL],
    CURL[:-3] + ["--request", "POST", URL],
    CURL[:-3] + ["--request", "DELETE", URL],
    CURL[:-1],
    CURL + ["--output", "x"],
    CURL + [URL],
    CURL[:-1] + ["--header", "X: y", URL],
    CURL[:5] + ["--config", "/tmp/x"] + CURL[7:],
    ["curl", "--verbose"] + CURL[1:],
    CURL[:3] + ["--max-time", "300"] + CURL[5:],
    CURL[:-1] + ["http://api.cloudflare.com/client/v4/zones?name=example.dev"],
    CURL[:-1] + ["https://api.cloudflare.com.example.dev/client/v4/zones?name=example.dev"],
    CURL[:-1] + ["https://example.dev/client/v4/zones?name=example.dev"],
    CURL[:-1] + [URL + "&per_page=50"],
    CURL[:-1] + [URL + " --output x"],
    CURL[:-1] + [URL + "\n--output x"],
    CURL[:-1] + ["https://api.cloudflare.com/client/v4/zones"],
    CURL[:-1] + ["https://api.cloudflare.com/client/v4/zones?name="],
    CURL[:-1] + ["https://api.cloudflare.com/client/v4/zones/abc/dns_records?name=a.example.dev"],
    CURL[:-1] + ["https://api.cloudflare.com/client/v4/user/tokens/verify"],
]


class TestPluginReads(unittest.TestCase):
    def test_the_two_reads_are_of_the_dns_command_only(self):
        self.assertEqual(sorted(common.PLUGIN_READS), [DNS])
        self.assertEqual(sorted(common.PLUGIN_READS[DNS]), ["curl", "gcloud"])
        self.assertIsNone(common.read_refusal(SECRET, DNS))
        self.assertIsNone(common.read_refusal(CURL, DNS))
        self.assertTrue(common.is_read(CURL, DNS))
        self.assertEqual(len(OTHERS), 6)
        for plugin in [None, "", "no-such-plugin"] + OTHERS:
            with self.subTest(plugin=plugin):
                # As an unknown command is refused, and a gcloud command off the list.
                self.assertEqual(common.read_refusal(CURL, plugin),
                                 "curl is not a provider command")
                self.assertEqual(common.read_refusal(["no-such-tool", "x"], plugin),
                                 "no-such-tool is not a provider command")
                self.assertEqual(common.read_refusal(SECRET, plugin),
                                 "not on the allowlist of reads")
                self.assertFalse(common.is_read(CURL, plugin))

    def test_the_arguments_exactly(self):
        for cmd in SECRET_NEIGHBOURS + CURL_NEIGHBOURS:
            with self.subTest(cmd=cmd):
                self.assertIsNotNone(common.read_refusal(cmd, DNS))
                self.assertIsNotNone(common.read_use_refusal(cmd, DNS, key()))
                self.assertIsNotNone(common.read_use_refusal(cmd, DNS, None, secret=True))

    def test_the_shared_reads_are_every_commands(self):
        for plugin in [None, DNS] + OTHERS:
            for cmd in ("gcloud projects describe demo-12 --format=json", "gh --version",
                        "git status", "go version", "sleep 30"):
                with self.subTest(plugin=plugin, cmd=cmd):
                    self.assertIsNone(common.read_refusal(cmd.split(" "), plugin))
                    self.assertIsNone(common.read_use_refusal(cmd.split(" "), plugin))

    def test_a_secret_is_never_a_read_of_the_shared_table(self):
        # Whatever READS comes to hold, a command that prints a secret's value is not
        # looked for in it.
        wide = dict(common.READS, gcloud=common.READS["gcloud"] + [("secrets",)])
        with mock.patch.object(common, "READS", wide):
            # (`secrets describe` has an exact shape of its own in READS since task 2,
            # which answers first: the control is a command only the wide entry opens.)
            self.assertIsNone(common.read_refusal(
                ["gcloud", "secrets", "list", "--project=demo-12"]))
            for plugin in [None] + OTHERS:
                self.assertIsNotNone(common.read_refusal(SECRET, plugin), plugin)
            for cmd in SECRET_NEIGHBOURS:
                self.assertIsNotNone(common.read_refusal(cmd, DNS), cmd)

    def test_how_each_kind_runs(self):
        use = common.read_use_refusal
        self.assertIsNone(use(SECRET, DNS, None, secret=True))
        self.assertIsNone(use(CURL, DNS, key()))
        self.assertEqual(use(SECRET, DNS), "a secret's value read as plain text")
        self.assertEqual(use(CURL, DNS), "curl without the key on its standard input")
        self.assertEqual(use(CURL, DNS, None, secret=True), "curl is not the read of a secret")
        self.assertEqual(use(SECRET, DNS, key()), "a standard input for gcloud")
        self.assertEqual(use(["gh", "--version"], DNS, key()), "a standard input for gh")
        self.assertEqual(use(["gcloud", "projects", "list"], DNS, None, secret=True),
                         "not the read of a secret")
        for plugin in [None] + OTHERS:
            self.assertIsNotNone(use(SECRET, plugin, None, secret=True), plugin)
            self.assertIsNotNone(use(CURL, plugin, key()), plugin)

    def test_curl_is_a_provider_tool(self):
        self.assertEqual(common.PROVIDER_TOOLS, ("gcloud", "gh", "git", "go", "curl"))


BAD_KEYS = ["", "short", "a" * 19, "a" * 201, KEY + "\n", KEY + "\r", " " + KEY, KEY + " x",
            KEY + '"', KEY + "\\", KEY + '"\nurl = "https://example.dev', "kéy" * 10,
            KEY + "\nheader = \"X: y\"", KEY + "$", KEY + "="]


class TestKey(unittest.TestCase):
    def test_a_well_formed_key(self):
        for value in (KEY, "a" * 20, "A_b-9" * 40):
            self.assertIsNone(common.key_refusal(common.Hidden(value)))
        self.assertEqual(common.bearer_input(key()), STDIN.encode("ascii"))

    def test_a_bad_key_is_refused_without_being_shown(self):
        for value in BAD_KEYS:
            with self.subTest(n=len(value)):
                why = common.key_refusal(common.Hidden(value))
                self.assertIsNotNone(why)
                if value:
                    self.assertNotIn(value, why)
                self.assertIsNotNone(common.read_use_refusal(CURL, DNS, common.Hidden(value)))

    def test_a_key_that_is_not_hidden_is_refused(self):
        for value in (KEY, KEY.encode("ascii"), None, 7):
            why = common.key_refusal(value)
            self.assertEqual(why, "the key is not a hidden value")
        self.assertEqual(common.read_use_refusal(CURL, DNS, KEY), "the key is not a hidden value")

    def test_the_hidden_value_shows_as_its_placeholder(self):
        h = key()
        self.assertEqual((str(h), repr(h), "%s" % h, "%r" % (h,)), ("<key>",) * 4)
        self.assertNotIn(KEY, repr([h, {"k": h}, (h,)]))
        with self.assertRaises(TypeError):
            json.dumps({"key": h})


SKILL = "demo_record-add"
POST = ["curl", "--disable", "--silent", "--request", "POST", "https://api.cloudflare.com/client/v4/x"]


class WriteShape(object):
    """A write shape of a skill made up for the tests: a curl command."""

    def __enter__(self):
        common.WRITE_SHAPES[SKILL] = [tuple(POST[1:])]
        common.WRITE_TOOLS[SKILL] = "curl"
        return self

    def __exit__(self, *exc):
        del common.WRITE_SHAPES[SKILL]
        del common.WRITE_TOOLS[SKILL]


class TestWrites(unittest.TestCase):
    def test_a_secret_is_never_a_write(self):
        self.assertEqual(common.always_refused(SECRET), "gcloud secrets ... access")
        for cmd in [SECRET] + SECRET_NEIGHBOURS[:12]:
            self.assertIsNotNone(common.always_refused(cmd), cmd)
        for skill in sorted(common.WRITE_SHAPES):
            for plugin in [None, DNS] + OTHERS:
                with self.subTest(skill=skill, plugin=plugin):
                    self.assertIsNotNone(common.write_refusal(skill, SECRET, plugin=plugin))
                    self.assertIsNotNone(common.write_refusal(skill, CURL, plugin=plugin,
                                                              bearer=key()))

    def test_two_skills_write_with_curl(self):
        # cloudflare_record-add, since stage 5a-2 (its shape: test_address_shapes.py),
        # and cloudflare_record-remove, since stage 6.1a (test_writes.py).
        self.assertEqual([skill for skill in sorted(common.WRITE_SHAPES)
                          if common.WRITE_TOOLS.get(skill) == "curl"],
                         ["cloudflare_record-add", "cloudflare_record-remove"])

    def test_a_curl_write_is_of_the_dns_command_and_takes_the_key(self):
        with WriteShape():
            self.assertIsNone(common.write_refusal(SKILL, POST, plugin=DNS, bearer=key()))
            self.assertEqual(common.write_refusal(SKILL, POST, plugin=DNS),
                             "curl without the key on its standard input")
            self.assertEqual(common.write_refusal(SKILL, POST, plugin=DNS, bearer=KEY),
                             "the key is not a hidden value")
            self.assertIsNotNone(common.write_refusal(SKILL, POST, plugin=DNS,
                                                      bearer=common.Hidden("short")))
            self.assertIsNotNone(common.write_refusal(SKILL, POST + ["x"], plugin=DNS,
                                                      bearer=key()))
            for plugin in [None] + OTHERS:
                self.assertEqual(common.write_refusal(SKILL, POST, plugin=plugin, bearer=key()),
                                 "curl is not a provider command")

    def test_no_other_tool_is_given_a_standard_input(self):
        argv = ["gh", "variable", "set", "A", "--repo", "o/r", "--body", common.Hidden("v")]
        self.assertIsNone(common.write_refusal("github_variables-set", argv))
        self.assertEqual(common.write_refusal("github_variables-set", argv, bearer=key()),
                         "a standard input for gh")
        with self.assertRaises(common.WriteRefused) as e:
            common.run_write("github_variables-set", argv, bearer=key())
        self.assertNotIn(KEY, str(e.exception))


# Stand-ins: what each does is chosen by STAND_IN_MODE in the environment. Each records
# its arguments and what it was given on its standard input.
GCLOUD = r"""#!/bin/sh
echo "$0 $*" >> "$STAND_IN_DIR/ran"
cat > "$STAND_IN_DIR/gcloud.stdin"
case "$STAND_IN_MODE" in
  fail) printf '%s\n' "$STAND_IN_KEY"
        echo 'ERROR: (gcloud.secrets.versions.access) NOT_FOUND: Secret not found' >&2
        exit 1 ;;
  crlf) printf '%s\r\n' "$STAND_IN_KEY" ;;
  bare) printf '%s' "$STAND_IN_KEY" ;;
  two) printf '%s\n\n' "$STAND_IN_KEY" ;;
  *) printf '%s\n' "$STAND_IN_KEY"; echo 'a warning' >&2 ;;
esac
"""
CURL_STAND_IN = r"""#!/bin/sh
echo "$0 $*" >> "$STAND_IN_DIR/ran"
cat > "$STAND_IN_DIR/curl.stdin"
case "$STAND_IN_MODE" in
  echo) cat "$STAND_IN_DIR/curl.stdin"; cat "$STAND_IN_DIR/curl.stdin" >&2 ;;
  fail) echo 'curl: (22) The requested URL returned error: 403' >&2
        cat "$STAND_IN_DIR/curl.stdin" >&2; cat "$STAND_IN_DIR/curl.stdin"; exit 22 ;;
  slow) sleep 30 ;;
  *) echo '{"success": true, "result": [{"name": "example.dev"}]}' ;;
esac
"""


class StandIns(object):
    def __init__(self, mode="ok", secret=KEY):
        self.mode, self.secret = mode, secret

    def __enter__(self):
        self.dir = tempfile.mkdtemp(prefix="aleogr-key-")
        for tool, text in (("gcloud", GCLOUD), ("curl", CURL_STAND_IN)):
            p = os.path.join(self.dir, tool)
            with open(p, "w") as f:
                f.write(text)
            os.chmod(p, 0o755)
        self.old = dict(os.environ)
        os.environ.update(PATH=self.dir + os.pathsep + "/usr/bin" + os.pathsep + "/bin",
                          STAND_IN_DIR=self.dir, STAND_IN_MODE=self.mode,
                          STAND_IN_KEY=self.secret)
        return self

    def read(self, name):
        path = os.path.join(self.dir, name)
        if not os.path.exists(path):
            return None
        with open(path) as f:
            return f.read()

    def ran(self):
        return (self.read("ran") or "").splitlines()

    def __exit__(self, *exc):
        os.environ.clear()
        os.environ.update(self.old)
        shutil.rmtree(self.dir, ignore_errors=True)


def texts(*things):
    """Every text a caller can get out of `things`."""
    out = []
    for t in things:
        out += [str(t), repr(t)]
        if isinstance(t, common.Completed):
            out += [t.out, t.err, t.text, str(tuple(t))]
        if isinstance(t, BaseException):
            out += [str(a) for a in t.args] + [repr(t.__context__), repr(t.__cause__),
                                               repr(getattr(t, "shown", "")),
                                               repr(getattr(t, "argv", ""))]
    return "\n".join(out)


class TestRunner(unittest.TestCase):
    def test_the_secret_is_read_hidden(self):
        for mode, secret in (("ok", KEY), ("crlf", KEY), ("bare", KEY), ("two", KEY),
                             ("ok", "not a key at all")):
            with self.subTest(mode=mode, secret=secret), StandIns(mode, secret) as s:
                err = io.StringIO()
                got = common.run_read_secret(SECRET, stream=err, plugin=DNS)
                done, value = got
                self.assertEqual(err.getvalue(), "+ " + " ".join(SECRET) + "\n")
                self.assertEqual(tuple(done), (0, "", ""))
                self.assertIsInstance(value, common.Hidden)
                self.assertEqual(value.value, secret + ("\n" if mode == "two" else ""))
                self.assertEqual(value.shown, "<key>")
                self.assertNotIn(secret, texts(got, done, value) + err.getvalue())
                self.assertEqual(s.read("gcloud.stdin"), "", "its standard input is closed")
                self.assertEqual(len(s.ran()), 1)

    def test_a_secret_that_cannot_be_read(self):
        with StandIns("fail") as s:
            err = io.StringIO()
            got = common.run_read_secret(SECRET, stream=err, plugin=DNS)
            done, value = got
            self.assertIsNone(value)
            self.assertEqual((done.code, done.out), (1, ""))
            self.assertIn("NOT_FOUND", done.err)
            self.assertIn("NOT_FOUND", done.text)
            # What it printed on stdout is dropped, whatever it was.
            self.assertNotIn(KEY, texts(got, done) + err.getvalue())
            self.assertEqual(len(s.ran()), 1)

    def test_a_secret_is_never_read_as_plain_text(self):
        with StandIns() as s:
            for plugin in [None, DNS] + OTHERS:
                with self.subTest(plugin=plugin):
                    err = io.StringIO()
                    with self.assertRaises(common.ReadRefused):
                        common.run_read(SECRET, stream=err, plugin=plugin)
                    with self.assertRaises(common.ReadRefused):
                        common.run_read(SECRET, stream=err, plugin=plugin, bearer=key())
                    with self.assertRaises(common.WriteRefused):
                        common.run_write("gcp_environment-create", SECRET, stream=err,
                                         plugin=plugin)
                    if plugin != DNS:
                        with self.assertRaises(common.ReadRefused):
                            common.run_read_secret(SECRET, stream=err, plugin=plugin)
                    self.assertEqual(err.getvalue(), "")
            for cmd in (["gcloud", "projects", "list"], CURL, ["sh", "-c", "true"]):
                with self.assertRaises(common.ReadRefused):
                    common.run_read_secret(cmd, plugin=DNS)
                with self.assertRaises(common.ReadRefused):
                    common.run_secret(cmd, stream=io.StringIO())
            self.assertEqual(s.ran(), [], "a refused command ran")

    def test_curl_is_given_the_one_line_and_nothing_else(self):
        with StandIns() as s:
            err = io.StringIO()
            done = common.run_read(CURL, stream=err, plugin=DNS, bearer=key())
            self.assertEqual(s.read("curl.stdin"), STDIN)
            self.assertEqual(err.getvalue(), "+ " + common.show_command(CURL) + "\n")
            self.assertTrue(done.ok)
            self.assertEqual(json.loads(done.out)["success"], True)
            self.assertNotIn(KEY, texts(done) + err.getvalue())
            self.assertEqual(s.ran(), [os.path.join(s.dir, "curl") + " " + " ".join(CURL[1:])],
                             "the key is no argument")

    def test_the_key_is_in_no_text_when_curl_prints_it_back(self):
        for mode, code in (("echo", 0), ("fail", 22)):
            with self.subTest(mode=mode), StandIns(mode) as s:
                err = io.StringIO()
                done = common.run_read(CURL, stream=err, plugin=DNS, bearer=key())
                self.assertEqual(s.read("curl.stdin"), STDIN)
                self.assertEqual(done.code, code)
                self.assertIn('header = "Authorization: Bearer <key>"', done.out)
                self.assertIn('header = "Authorization: Bearer <key>"', done.err)
                if mode == "fail":
                    self.assertIn("returned error: 403", done.text)
                self.assertNotIn(KEY, texts(done) + err.getvalue())

    def test_curl_is_refused_without_the_key_and_in_every_other_command(self):
        with StandIns() as s:
            err = io.StringIO()
            with self.assertRaises(common.ReadRefused):
                common.run_read(CURL, stream=err, plugin=DNS)
            for plugin in [None] + OTHERS:
                with self.assertRaises(common.ReadRefused) as e:
                    common.run_read(CURL, stream=err, plugin=plugin, bearer=key())
                self.assertNotIn(KEY, texts(e.exception))
            for cmd in CURL_NEIGHBOURS:
                with self.assertRaises(common.ReadRefused) as e:
                    common.run_read(cmd, stream=err, plugin=DNS, bearer=key())
                self.assertNotIn(KEY, texts(e.exception))
            self.assertEqual((err.getvalue(), s.ran()), ("", []))

    def test_a_bad_key_is_refused_before_anything_runs(self):
        with StandIns() as s:
            for value in BAD_KEYS + [KEY]:
                bearer = value if value == KEY else common.Hidden(value, "<key>")
                with self.subTest(n=len(value)):
                    err = io.StringIO()
                    for call in (lambda: common.run_read(CURL, stream=err, plugin=DNS,
                                                         bearer=bearer),
                                 lambda: common.run(CURL, stream=err, bearer=bearer)):
                        with self.assertRaises(common.ReadRefused) as e:
                            call()
                        if value:
                            self.assertNotIn(value, texts(e.exception))
                    self.assertEqual(err.getvalue(), "")
            self.assertEqual(s.ran(), [])
            self.assertIsNone(s.read("curl.stdin"))

    def test_no_other_tool_is_given_a_standard_input(self):
        with StandIns() as s:
            err = io.StringIO()
            read = ["gcloud", "projects", "list"]
            for call in (lambda: common.run_read(read, stream=err, plugin=DNS, bearer=key()),
                         lambda: common.run(read, stream=err, bearer=key()),
                         lambda: common.run(["sh", "-c", "cat"], stream=err, bearer=key())):
                with self.assertRaises(common.ReadRefused) as e:
                    call()
                self.assertNotIn(KEY, texts(e.exception))
            self.assertEqual((err.getvalue(), s.ran()), ("", []))
            # Without it the standard input is closed, as it always was.
            done = common.run_read(read, stream=err, plugin=DNS)
            self.assertTrue(done.ok)
            self.assertEqual(s.read("gcloud.stdin"), "")

    def test_the_time_limit_shows_the_command_and_never_the_key(self):
        with StandIns("slow"), mock.patch.object(common, "_bounded", lambda t: (0.2, True)):
            with self.assertRaises(common.TimeLimit) as e:
                common.run_read(CURL, stream=io.StringIO(), plugin=DNS, bearer=key())
            self.assertEqual(e.exception.shown, common.show_command(CURL))
            self.assertIsNone(e.exception.__context__)
            self.assertNotIn(KEY, texts(e.exception))
        with StandIns("slow"), mock.patch.object(common, "_bounded", lambda t: (0.2, False)):
            done = common.run_read(CURL, stream=io.StringIO(), plugin=DNS, bearer=key())
            self.assertEqual((done.code, done.out), (124, ""))
            self.assertNotIn(KEY, texts(done))


class Module(object):
    """A skill made up for the tests: it reads the key, then asks Cloudflare, and puts
    in its answer every text it was given."""
    FAMILY, PROVIDER, ACTION = "dns", "cloudflare", "demo"
    how = "read"

    @classmethod
    def run(cls, args, ctx):
        done, value = ctx.read_secret(SECRET)
        seen = [done.out, done.err, done.text, str(done), repr(done), str(value), repr(value),
                "%s" % (value,)]
        if value is None:
            return ctx.failed(seen, {"seen": seen})
        if cls.how == "plain":
            ctx.read(SECRET)
        if cls.how == "leak":
            return ctx.result("unchanged", {"key": value})
        if cls.how == "raise":
            raise RuntimeError("a bug that holds %s" % value.value)
        if cls.how == "argument":
            ctx.read(CURL[:-1] + [value, URL], bearer=value)
        c = ctx.read(CURL, bearer=value)
        seen += [c.out, c.err, c.text, str(c), repr(c)]
        return ctx.result("unchanged", {"seen": seen}, lines=seen)


class TestCommand(unittest.TestCase):
    """A whole command of the DNS plugin: its answer, its result block and its stderr."""

    def run_command(self, how="read", mode="ok", plugin=DNS, json_mode=False):
        module = type("M", (Module,), {"how": how})
        inv = common.Invocation("demo", {}, json_mode=json_mode)
        out, err = io.StringIO(), io.StringIO()
        with StandIns(mode) as s, mock.patch.object(sys, "stderr", err):
            code = common.run_command(plugin, plugin_root(plugin), inv, module, "plan", out, err)
            return code, out.getvalue(), err.getvalue(), s.ran(), s.read("curl.stdin")

    def test_the_key_is_in_no_output(self):
        for mode in ("ok", "echo", "fail", "crlf"):
            for json_mode in (False, True):
                with self.subTest(mode=mode, json=json_mode):
                    code, out, err, ran, stdin = self.run_command(mode=mode, json_mode=json_mode)
                    self.assertEqual(code, 0)
                    self.assertNotIn(KEY, out + err)
                    self.assertIn("+ " + " ".join(SECRET) + "\n", err)
                    if mode == "fail":
                        self.assertEqual((len(ran), stdin), (1, None))
                        self.assertIn('"status": "failed"', out)
                    else:
                        self.assertEqual((len(ran), stdin), (2, STDIN))
                        self.assertIn("+ " + common.show_command(CURL) + "\n", err)
                        self.assertIn("<key>", out)

    def test_a_refusal_and_a_bug_show_nothing_of_it(self):
        for how, why in (("plain", "refused, not a read"), ("argument", "refused, not a read"),
                         ("raise", "unexpected error"), ("leak", "unexpected error")):
            with self.subTest(how=how):
                code, out, err, ran, stdin = self.run_command(how=how)
                self.assertEqual(code, 70)
                self.assertNotIn(KEY, out + err)
                self.assertIn("%s: demo: %s\n" % (DNS, why), err)
                self.assertIn('"status": "failed"', out)
                self.assertEqual((len(ran), stdin), (1, None), "only the secret was read")

    def test_every_other_command_refuses_the_read_of_the_secret(self):
        for plugin in OTHERS:
            with self.subTest(plugin=plugin):
                code, out, err, ran, _ = self.run_command(plugin=plugin)
                self.assertEqual(code, 70)
                self.assertIn("%s: demo: refused, not a read\n" % plugin, err)
                self.assertEqual(ran, [])
                self.assertNotIn("+ ", err)


class TestContext(unittest.TestCase):
    """ctx with its two places a command runs replaced, as a skill's unit tests do."""

    def ctx(self, plugin=DNS, module=None, mode="plan"):
        ctx = common.Context(plugin, plugin_root(plugin), SKILL, module or Module, mode, {})
        ctx.calls = []

        def execute(argv, timeout=None, **kw):
            ctx.calls.append((list(argv), kw))
            return common.Completed(0, "printed %s back" % KEY, "and %s here" % KEY)

        def execute_secret(argv, timeout=None):
            ctx.calls.append((list(argv), "secret"))
            return ctx.secret
        ctx.execute, ctx.execute_secret = execute, execute_secret
        ctx.secret = (common.Completed(0, "", ""), key())
        return ctx

    def test_read_secret(self):
        ctx = self.ctx()
        done, value = ctx.read_secret(SECRET)
        self.assertEqual((tuple(done), value.value, str(value)), ((0, "", ""), KEY, "<key>"))
        # Whatever a replaced execute_secret gives back, no text is the value.
        ctx.secret = (common.Completed(0, KEY, KEY), KEY)
        done, value = ctx.read_secret(SECRET)
        self.assertIsInstance(value, common.Hidden)
        self.assertNotIn(KEY, texts(done, value))
        ctx.secret = (common.Completed(1, KEY, "ERROR: NOT_FOUND"), None)
        done, value = ctx.read_secret(SECRET)
        self.assertEqual((tuple(done), value), ((1, "", "ERROR: NOT_FOUND"), None))
        self.assertEqual([c[1] for c in ctx.calls], ["secret"] * 3)

    def test_the_secret_is_refused_everywhere_else(self):
        for plugin in [DNS] + OTHERS:
            ctx = self.ctx(plugin)
            for call in (lambda: ctx.read(SECRET), lambda: ctx.run(SECRET),
                         lambda: ctx.read(SECRET, bearer=key())):
                with self.assertRaises(common.ReadRefused):
                    call()
            if plugin != DNS:
                with self.assertRaises(common.ReadRefused):
                    ctx.read_secret(SECRET)
            for cmd in SECRET_NEIGHBOURS + [CURL, ["gcloud", "projects", "list"]]:
                with self.assertRaises(common.ReadRefused):
                    ctx.read_secret(cmd)
            self.assertEqual(ctx.calls, [])

    def test_the_secret_is_refused_by_the_writing_runner(self):
        class Writer(Module):
            WRITES = True
        with WriteShape():
            for plugin in [DNS] + OTHERS:
                ctx = self.ctx(plugin, Writer, "apply")
                self.assertTrue(ctx.writable)
                with self.assertRaises(common.WriteRefused):
                    ctx.write(SECRET)
                # ctx.run: a read of the DNS command, refused as plain text; in every
                # other command not a read, and refused as a write.
                with self.assertRaises(common.ReadRefused if plugin == DNS
                                       else common.WriteRefused):
                    ctx.run(SECRET)
                self.assertEqual((ctx.calls, ctx.writes_run), ([], []))

    def test_bearer_on_the_read_and_the_writing_runner(self):
        class Writer(Module):
            WRITES = True
        with WriteShape():
            ctx = self.ctx(DNS, Writer, "apply")
            k = key()
            for done in (ctx.read(CURL, bearer=k), ctx.run(CURL, bearer=k),
                         ctx.write(POST, bearer=k), ctx.run(POST, bearer=k)):
                self.assertEqual(done.out, "printed <key> back")
                self.assertEqual(done.err, "and <key> here")
            self.assertEqual(ctx.calls, [(CURL, {"bearer": k})] * 2 + [(POST, {"bearer": k})] * 2)
            self.assertEqual(ctx.writes_run, [common.show_command(POST)] * 2)
            del ctx.calls[:]
            for call in (lambda: ctx.read(CURL), lambda: ctx.read(POST, bearer=k),
                         lambda: ctx.read(["gh", "--version"], bearer=k)):
                with self.assertRaises(common.ReadRefused) as e:
                    call()
                self.assertNotIn(KEY, texts(e.exception))
            for call in (lambda: ctx.write(POST), lambda: ctx.run(POST),
                         lambda: ctx.write(POST, bearer=common.Hidden("short")),
                         lambda: ctx.write(POST, bearer=KEY),
                         lambda: ctx.write(CURL, bearer=k)):
                with self.assertRaises(common.WriteRefused) as e:
                    call()
                self.assertNotIn(KEY, texts(e.exception))
            self.assertEqual(ctx.calls, [])
            # A run that may not write refuses the write, with the key or without.
            reader = self.ctx(DNS, Writer, "plan")
            with self.assertRaises(common.WriteRefused):
                reader.write(POST, bearer=k)
            with self.assertRaises(common.ReadRefused):
                reader.run(POST, bearer=k)
            self.assertEqual(reader.calls, [])
            for plugin in OTHERS:
                other = self.ctx(plugin, Writer, "apply")
                with self.assertRaises(common.WriteRefused):
                    other.write(POST, bearer=k)
                with self.assertRaises(common.ReadRefused):
                    other.read(CURL, bearer=k)
                self.assertEqual(other.calls, [])

    def test_a_command_with_no_key_runs_as_it_always_did(self):
        ctx = self.ctx()
        ctx.read(["gcloud", "projects", "list"])
        self.assertEqual(ctx.calls, [(["gcloud", "projects", "list"], {})],
                         "execute is given bearer= only for a command that has one")


class TestSkeleton(unittest.TestCase):
    def call(self, *args):
        p = subprocess.run([os.path.join(PLUGINS, DNS, "bin", DNS)] + list(args),
                           stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                           stderr=subprocess.PIPE, cwd=tempfile.gettempdir(),
                           env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1"))
        return p.returncode, p.stdout.decode(), p.stderr.decode()

    def test_the_command_is_of_the_suite(self):
        self.assertEqual(self.call("--suite"), (0, common.suite_digest() + "\n", ""))

    def test_a_skill_it_does_not_have(self):
        # No skill yet. A name with no shell and no module is unknown (exit 2), as in
        # every plugin's command; one with a shell and no module would be 64
        # (test_common: test_exit_codes).
        skills = os.path.join(PLUGINS, DNS, "skills")
        names = sorted(os.listdir(skills)) if os.path.isdir(skills) else []
        for name in names:
            self.assertIn(self.call("--has", name)[0], (0, 64), name)
        for name in ("no-such-skill", "cloudflare_no-such-skill"):
            self.assertEqual(self.call("--has", name)[0], 2)
            self.assertEqual(self.call(name)[0], 2)

    def test_the_plugin_and_its_marketplace_entry(self):
        with open(os.path.join(PLUGINS, DNS, ".claude-plugin", "plugin.json")) as f:
            plugin = json.load(f)
        self.assertEqual(plugin["name"], DNS)
        self.assertRegex(plugin["version"], r"^[0-9]+\.[0-9]+\.[0-9]+$")
        with open(os.path.join(PLUGINS, "..", "marketplace.json")) as f:
            market = json.load(f)
        entries = dict((e["name"], e) for e in market["plugins"])
        self.assertEqual(sorted(entries), plugin_commands())
        entry = entries[DNS]
        self.assertEqual((entry["source"], entry["category"], entry["displayName"]),
                         ("./.claude-plugin/plugins/" + DNS, "dns", "Cloudflare (DNS)"))
        self.assertEqual(entry["description"], plugin["description"])
        self.assertFalse(os.path.exists(os.path.join(PLUGINS, DNS, ".mcp.json")))

    def test_the_scenario_runner_knows_every_plugin(self):
        with open(os.path.join(HERE, "..", "run.sh")) as f:
            text = f.read()
        for name in plugin_commands():
            self.assertIn('--plugin-dir "$plugins/%s"' % name, text)
        # The direct mode puts every plugin's bin/ on PATH.
        self.assertIn('for b in "$plugins"/*/bin; do bins="$bins:$b"; done', text)


class TestFakeCurl(unittest.TestCase):
    """tests/bin/curl, the fake of the scenarios."""

    def setUp(self):
        self.dir = tempfile.mkdtemp(prefix="aleogr-fake-")
        self.log = os.path.join(self.dir, "calls.log")
        self.responses = os.path.join(self.dir, "responses")
        os.mkdir(self.responses)

    def tearDown(self):
        shutil.rmtree(self.dir, ignore_errors=True)

    def respond(self, name, text):
        with open(os.path.join(self.responses, name), "w") as f:
            f.write(text)

    def call(self, argv, stdin=None):
        env = dict(os.environ, FAKE_LOG=self.log, FAKE_RESPONSES=self.responses)
        env.pop("FAKE_STDIN", None)
        p = subprocess.run([os.path.join(TESTS_BIN, argv[0])] + argv[1:],
                           input=stdin, stdin=subprocess.DEVNULL if stdin is None else None,
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env, timeout=30)
        return p.returncode, p.stdout.decode()

    def logged(self):
        with open(self.log) as f:
            return f.read().splitlines()

    def test_the_log_line_and_the_response_file(self):
        self.respond("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_GET_"
                     "https:__api.cloudflare.com_client_v4_zones?name=example.dev.txt",
                     '{"success": true}\n')
        self.respond("curl.txt", "any other call\n")
        self.assertEqual(self.call(CURL, STDIN.encode()), (0, '{"success": true}\n'))
        self.assertEqual(self.call(CURL), (0, '{"success": true}\n'))
        self.assertEqual(self.call(["curl", "--version"]), (0, "any other call\n"))
        self.assertEqual(self.call(["curl", "x"], b"one\ntwo\n\n"), (0, "any other call\n"))
        self.assertEqual(self.logged(), [
            " ".join(CURL) + ' <<< header = "Authorization: Bearer %s"' % KEY,
            " ".join(CURL),
            "curl --version",
            "curl x <<< one\\ntwo",
        ])

    def test_a_failing_and_a_numbered_response(self):
        self.respond("curl_--disable_--silent.1.txt", "first\n")
        self.respond("curl_--disable_--silent.2.txt.exit1", "second\n")
        self.assertEqual(self.call(CURL, STDIN.encode()), (0, "first\n"))
        self.assertEqual(self.call(CURL, STDIN.encode()), (1, "second\n"))

    def test_the_other_fakes_never_read_their_standard_input(self):
        self.respond("projects_list.txt", "[]\n")
        self.assertEqual(self.call(["gcloud", "projects", "list"], b"given\n"), (0, "[]\n"))
        self.assertEqual(self.call(["gh", "api", "user"], b"given\n")[0], 0)
        self.assertEqual(self.call(["git", "status"], b"given\n")[0], 0)
        self.assertEqual(self.call(["go", "version"], b"given\n")[0], 0)
        self.assertEqual(self.logged(), ["projects list", "gh api user", "git status",
                                         "go version"])

    def test_the_runner_and_the_fake_together(self):
        self.respond("secrets_versions_access_latest_--secret=cloudflare-dns.txt", KEY + "\n")
        self.respond("curl.txt", '{"success": true}\n')
        old = dict(os.environ)
        os.environ.update(PATH=TESTS_BIN + os.pathsep + old["PATH"], FAKE_LOG=self.log,
                          FAKE_RESPONSES=self.responses)
        try:
            err = io.StringIO()
            _, value = common.run_read_secret(SECRET, stream=err, plugin=DNS)
            done = common.run_read(CURL, stream=err, plugin=DNS, bearer=value)
        finally:
            os.environ.clear()
            os.environ.update(old)
        self.assertEqual(done, (0, '{"success": true}\n', ""))
        self.assertNotIn(KEY, err.getvalue())
        self.assertEqual(self.logged(), [" ".join(SECRET[1:]), " ".join(CURL) + " <<< " + STDIN[:-1]])


if __name__ == "__main__":
    unittest.main()


class TestHiddenIsNeverSerialised(unittest.TestCase):
    """The final review of stage 5a-1 (finding 5): a Hidden cannot be pickled, and a
    refusal keeps the command as it is shown, never its arguments."""

    def test_no_pickle_of_any_protocol(self):
        for protocol in range(pickle.HIGHEST_PROTOCOL + 1):
            with self.subTest(protocol=protocol):
                with self.assertRaises(TypeError) as e:
                    pickle.dumps(key(), protocol)
                self.assertNotIn(KEY, texts(e.exception))
        for holder in ([key()], {"k": key()}, (key(),), common.Completed(0, key(), "")):
            with self.subTest(holder=type(holder).__name__):
                with self.assertRaises(TypeError):
                    pickle.dumps(holder)

    def test_the_methods_that_serialise_raise(self):
        k = key()
        for call in (k.__reduce__, lambda: k.__reduce_ex__(2), lambda: k.__reduce_ex__(4),
                     k.__getstate__):
            with self.assertRaises(TypeError) as e:
                call()
            self.assertNotIn(KEY, texts(e.exception))
        import copyreg
        with self.assertRaises(TypeError):
            copyreg.__reduce_ex__(k, 2)

    def test_a_copy_is_still_hidden(self):
        for made in (copy.copy(key()), copy.deepcopy(key()), copy.deepcopy([key()])[0]):
            self.assertIsInstance(made, common.Hidden)
            self.assertEqual((made.value, made.shown), (KEY, "<key>"))
            self.assertNotIn(KEY, texts(made))

    def test_json_still_refuses_it(self):
        with self.assertRaises(TypeError) as e:
            json.dumps({"key": key()})
        self.assertNotIn(KEY, texts(e.exception))

    def test_a_refusal_keeps_the_shown_command_only(self):
        argv = CURL[:-1] + [key(), URL]
        for e in (common.ReadRefused(argv, "why"), common.WriteRefused(
                common.show_command(argv), "why")):
            with self.subTest(e=type(e).__name__):
                self.assertFalse(hasattr(e, "argv"))
                held = [v for v in list(vars(e).values()) + list(e.args)]
                for v in held:
                    self.assertIsInstance(v, str)
                self.assertNotIn(KEY, texts(e) + repr(vars(e)))
                self.assertIn("<key>", str(e))
                # It can be serialised, and the value is in no form of it.
                self.assertNotIn(KEY.encode(), pickle.dumps(e))
        self.assertEqual(common.ReadRefused(argv, "why").shown, common.show_command(argv))

    def test_the_runners_raise_it_without_the_arguments(self):
        with StandIns() as s:
            for call in (lambda: common.run(CURL[:-1] + [key(), URL], stream=io.StringIO(),
                                            bearer=common.Hidden("short", "<key>")),
                         lambda: common.run_read(CURL + [key()], stream=io.StringIO(),
                                                 plugin=DNS, bearer=key()),
                         lambda: common.run_read_secret(SECRET + [key()],
                                                        stream=io.StringIO(), plugin=DNS)):
                with self.assertRaises(common.ReadRefused) as e:
                    call()
                self.assertFalse(hasattr(e.exception, "argv"))
                self.assertNotIn(KEY.encode(), pickle.dumps(e.exception))
                self.assertNotIn(KEY, texts(e.exception))
            self.assertEqual(s.ran(), [])


ENV_STAND_IN = """#!/bin/sh
cat > /dev/null
env
"""


class TestCurlEnvironment(unittest.TestCase):
    """Finding 6: the call that carries the key runs without the variables that change
    what curl trusts or writes; the proxy variables stay."""

    REMOVED = ("SSLKEYLOGFILE", "CURL_HOME", "CURL_CA_BUNDLE", "SSL_CERT_FILE",
               "SSL_CERT_DIR")
    KEPT = ("HTTPS_PROXY", "https_proxy", "ALL_PROXY", "NO_PROXY", "HOME")

    def test_the_list(self):
        self.assertEqual(common.CURL_ENV_REMOVED, self.REMOVED)

    def test_the_child_does_not_see_them(self):
        with StandIns() as s:
            with open(os.path.join(s.dir, "curl"), "w") as f:
                f.write(ENV_STAND_IN)
            for name in self.REMOVED + self.KEPT:
                os.environ[name] = "/set/for/%s" % name
            os.environ["ssl_cert_file"] = "/set/in/lower/case"
            before = dict(os.environ)
            for call in (lambda: common.run(CURL, stream=io.StringIO(), bearer=key()),
                         lambda: common.run_read(CURL, stream=io.StringIO(), plugin=DNS,
                                                 bearer=key()),
                         lambda: common.run(CURL, stream=io.StringIO(), bearer=key(),
                                            env=dict(os.environ, EXTRA="1"))):
                seen = dict(l.split("=", 1) for l in call().out.splitlines() if "=" in l)
                for name in self.REMOVED + ("ssl_cert_file",):
                    self.assertNotIn(name, seen)
                for name in self.KEPT:
                    self.assertEqual(seen.get(name), "/set/for/%s" % name)
                self.assertEqual(seen.get("PATH"), os.environ["PATH"])
            self.assertEqual(dict(os.environ), before, "this process keeps its own")

    def test_any_other_command_keeps_its_environment(self):
        with StandIns() as s:
            with open(os.path.join(s.dir, "gcloud"), "w") as f:
                f.write(ENV_STAND_IN)
            for name in self.REMOVED:
                os.environ[name] = "/set/for/%s" % name
            out = common.run(["gcloud", "--version"], stream=io.StringIO()).out
            seen = dict(l.split("=", 1) for l in out.splitlines() if "=" in l)
            for name in self.REMOVED:
                self.assertEqual(seen.get(name), "/set/for/%s" % name)

    def test_the_helper_copies(self):
        given = {"SSLKEYLOGFILE": "x", "Curl_Home": "y", "HTTPS_PROXY": "p", "A": "b"}
        self.assertEqual(common.curl_environment(given), {"HTTPS_PROXY": "p", "A": "b"})
        self.assertEqual(len(given), 4)


class TestSecretAccessEveryWord(unittest.TestCase):
    """Finding 7: the second guard looks at every word that is not a flag, however many
    words come before `access`."""

    REVIEW = ["gcloud", "secrets", "--project", "a", "--format", "b", "--filter", "c",
              "versions", "access", "latest", "--secret=cloudflare-dns"]

    def test_the_example_of_the_review(self):
        self.assertTrue(common._secret_access(self.REVIEW))
        self.assertTrue(common._secret_access(
            ["gcloud", "--project", "a", "--format", "b", "--filter", "c", "--account", "d",
             "--verbosity", "e", "--configuration", "f", "beta", "secrets", "versions",
             "access", "latest"]))

    def test_it_is_refused_as_a_plain_read_everywhere(self):
        for plugin in [None] + plugin_commands():
            with self.subTest(plugin=plugin):
                self.assertIsNotNone(common.read_use_refusal(self.REVIEW, plugin))
                self.assertEqual(common._input_refusal(self.REVIEW),
                                 "a secret's value read as plain text")
                with self.assertRaises(common.ReadRefused):
                    common.run_read(self.REVIEW, stream=io.StringIO(), plugin=plugin)
        # Hidden output alone does not make it a read: it is on no allowlist.
        with self.assertRaises(common.ReadRefused):
            common.run_read_secret(self.REVIEW, stream=io.StringIO(), plugin=DNS)

    def test_the_reads_of_secrets_that_print_no_value_are_not_taken_for_it(self):
        for argv in (["gcloud", "secrets", "describe", "cloudflare-dns",
                      "--project=demo-shared-1", "--format=json"],
                     ["gcloud", "secrets", "versions", "list", "cloudflare-dns",
                      "--project=demo-shared-1", "--filter=state:ENABLED", "--limit=1",
                      "--format=json"],
                     ["gcloud", "services", "list", "--enabled"],
                     ["gh", "secrets", "access"]):
            self.assertFalse(common._secret_access(argv), argv)
        self.assertTrue(common._secret_access(SECRET))

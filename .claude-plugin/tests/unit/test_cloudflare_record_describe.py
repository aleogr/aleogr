"""Unit tests of cloudflare_record-describe: its rules, and that the key and the zone's id
are in no output.

Two kinds of test, as test_cloudflare_zone_describe.py:

- the rules, with a Context whose two places a command runs (execute, execute_secret) are
  replaced, so no provider command runs while ctx.read and ctx.read_secret still check
  every command against the allowlist of this plugin's command;
- the command itself (bin/aleogr-dns-cloudflare, a process), with the fake curl of
  tests/bin and a stand-in gcloud that prints its error text on its standard error.

The scenarios record-describe-* cover the rest, in the direct mode. The helpers of this
file (RecordContext, CommandCase, the fixtures) are also those of
test_cloudflare_record_add.py.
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
SKILL = "cloudflare_record-describe"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)
zone_skill = load_skill(PLUGIN, "cloudflare_zone-describe")
TESTS_BIN = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..",
                                          "bin"))

KEY = "fixture-key-000000000000000000000000"
ZONE_ID = "0123456789abcdef0123456789abcdef"
RECORD_ID = "aaaabbbbccccddddeeeeffff00001111"
PID = "demo-shared-1"
H, H2, H3 = "demo-dev.example.dev", "demo-api-dev.example.dev", "demo-web-dev.example.dev"
ARGS = {"projectId": PID, "secret": "cloudflare-dns", "domain": "example.dev",
        "project": "demo", "hosts": H}
API = "https://api.cloudflare.com/client/v4"
GET = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30", "--config", "-",
       "--request", "GET"]
SECRET_READ = ["gcloud", "secrets", "versions", "access", "latest",
               "--secret=cloudflare-dns", "--project=demo-shared-1"]
ZONE_READ = GET + [API + "/zones?name=example.dev"]
ZONE_SHOWN = "+ " + " ".join(GET) + " '" + API + "/zones?name=example.dev'"
SECRET_LINE = "secrets versions access latest --secret=cloudflare-dns --project=demo-shared-1"
STDIN = ' <<< header = "Authorization: Bearer %s"' % KEY
NOT_FOUND = ("ERROR: (gcloud.secrets.versions.access) NOT_FOUND: Secret "
             "[projects/111111111111/secrets/cloudflare-dns] not found or has no versions.")
SECRET_WORDS = ("Secret message", "9109", "192.0.2.1", "other.example.net", "aleogr:other",
                RECORD_ID, "html", "curl: (", "Authentication error")


def records_read(host):
    return GET + ["%s/zones/%s/dns_records?name=%s" % (API, ZONE_ID, host)]


def records_shown(host):
    return "+ %s %s/zones/<zone>/dns_records?name=%s" % (" ".join(GET), API, host)


def zones(*names, **more):
    data = {"success": True, "errors": [], "messages": [],
            "result": [{"id": ZONE_ID, "name": n, "status": "active"} for n in names]}
    data.update(more)
    return json.dumps(data)


def record(host=H, project="demo", **more):
    r = {"id": RECORD_ID, "zone_id": ZONE_ID, "name": host, "type": "CNAME",
         "content": "ghs.googlehosted.com", "proxied": False, "ttl": 1,
         "comment": "aleogr:" + project}
    r.update(more)
    return r


def records(*items, **more):
    data = {"success": True, "errors": [], "messages": [], "result": list(items)}
    data.update(more)
    return json.dumps(data)


REFUSED = json.dumps({"success": False, "result": None,
                      "errors": [{"code": 10000, "message": "Authentication error"}]})
# Shapes of a record that is not the tooling's, with the words that say so.
OTHERS = (
    ([record(type="A", content="192.0.2.1")], ["type", "content"]),
    ([record(type="AAAA", content="2001:db8::1")], ["type", "content"]),
    ([record(type="TXT")], ["type"]),
    ([record(type="cname")], ["type"]),
    ([record(content="other.example.net")], ["content"]),
    ([record(content="ghs.googlehosted.com..")], ["content"]),
    ([record(content="GHS.googlehosted.com")], ["content"]),
    ([record(content=None)], ["content"]),
    ([record(proxied=True)], ["proxied"]),
    ([record(proxied=None)], ["proxied"]),
    ([record(proxied=0)], ["proxied"]),
    ([record(proxied="false")], ["proxied"]),
    ([dict((k, v) for k, v in record().items() if k != "proxied")], ["proxied"]),
    ([record(comment="aleogr:demo ")], ["comment"]),
    ([record(comment="aleogr:Other")], ["comment"]),
    ([record(comment="aleogr:")], ["comment"]),
    ([record(comment="aleogr:other-")], ["comment"]),
    ([record(comment="aleogr:" + "o" * 15)], ["comment"]),
    ([record(comment="aleogr:other\n")], ["comment"]),
    ([record(comment="other")], ["comment"]),
    ([record(comment=["aleogr:other"])], ["comment"]),
    ([record(comment="")], ["comment"]),
    ([record(comment=None)], ["comment"]),
    ([dict((k, v) for k, v in record().items() if k != "comment")], ["comment"]),
    ([record(name="other-dev.example.dev")], ["name"]),
    ([record(name=H.upper())], ["name"]),
    ([record(name=H + ".")], ["name"]),
    ([{}], ["name", "type", "content", "proxied", "comment"]),
    ([record(type="A", content="192.0.2.1", proxied=True, comment="mine")],
     ["type", "content", "proxied", "comment"]),
    ([record(), record()], ["several"]),
    ([record(), record(type="TXT", content="v=x")], ["several"]),
    ([record(type="A", content="192.0.2.1"), record(type="A", content="192.0.2.2")],
     ["several"]),
)
# Answers of the records' read that are not what Cloudflare gives.
NOT_ANSWERS = ("", "   ", "not json", "<html>502</html>", "null", "[]", "true", "1", "{}",
               '{"success": true}', '{"result": []}', '{"success": "true", "result": []}',
               '{"success": 1, "result": []}', '{"success": null, "result": []}',
               '{"success": true, "result": null}', '{"success": true, "result": {}}',
               '{"success": true, "result": ["x"]}', '{"success": true, "result": [null]}',
               '{"success": true, "result": [[]]}',
               json.dumps({"success": True, "result": [record(), "x"]}),
               records(record())[:-1], records() + records())


def ok(text):
    return common.Completed(0, text, "")


class RecordContext(common.Context):
    """A Context that runs nothing: the secret's read answers `secret`; a `curl` answers
    by its method and URL from `answers` ({"GET <url>" or "POST <url>": a Completed, a
    text, or a list of them, one per call, the last one repeated}). Every call is kept
    as (kind, the plain arguments, the bearer, the command as shown)."""

    def __init__(self, module, skill_name, args, secret, answers, mode="plan",
                 read_only=False):
        common.Context.__init__(self, PLUGIN, ROOT, skill_name, module, mode, dict(args),
                                read_only=read_only)
        self.secret, self.answers = secret, dict(answers)
        self.calls = []

    def execute_secret(self, argv, timeout=None):
        self.calls.append(("secret", list(argv), None, common.show_command(argv)))
        return self.secret

    def execute(self, argv, timeout=None, bearer=None):
        plain = common._plain(argv)
        method = plain[plain.index("--request") + 1]
        if method == "GET":
            assert common.read_use_refusal(plain, PLUGIN, bearer) is None, plain
        self.calls.append((method, plain, bearer, common.show_command(argv)))
        answer = self.answers["%s %s" % (method, plain[-1])]
        if isinstance(answer, list):
            answer = answer.pop(0) if len(answer) > 1 else answer[0]
        return ok(answer) if isinstance(answer, str) else answer

    def methods(self):
        return [c[0] for c in self.calls]


def stored(value=KEY):
    return common.Completed(0, "", ""), common.Hidden(value, common.KEY_SHOWN)


def unread(text, code=1):
    return common.Completed(code, "", text), None


def answers_of(per_host, zone=None):
    a = {"GET " + ZONE_READ[-1]: zones("example.dev") if zone is None else zone}
    for host, answer in per_host.items():
        a["GET " + records_read(host)[-1]] = answer
    return a


def run_skill(per_host, args=ARGS, secret=None, zone=None):
    ctx = RecordContext(skill, SKILL, args, secret or stored(), answers_of(per_host, zone))
    return skill.run(dict(args), ctx), ctx


def shown(result):
    return common.render_answer(result) + "\n" + json.dumps(result.block)


def hosts_of(result):
    return [(h["host"], h["record"]) for h in result.block["outputs"]["hosts"]]


class TestArguments(unittest.TestCase):
    def check_refused(self, args, sentence):
        r, ctx = run_skill({H: records(record())}, args)
        self.assertEqual((r.status, ctx.calls, r.block["outputs"]),
                         ("failed", [], {"key": None, "hosts": []}))
        self.assertIn(sentence, r.lines[0])
        self.assertEqual(len(r.lines), 1)

    def test_each_argument_is_required(self):
        for name in ("projectId", "secret", "domain", "project", "hosts"):
            with self.subTest(missing=name):
                args = dict(ARGS)
                del args[name]
                self.check_refused(args, "%s is missing." % name)
                self.check_refused(dict(ARGS, **{name: ""}), "%s is missing." % name)

    def test_the_arguments_of_the_zone_s_read_follow_its_rules(self):
        self.check_refused(dict(ARGS, projectId="Bad"), "projectId is not valid")
        self.check_refused(dict(ARGS, secret="a b"), "secret is not valid")
        self.check_refused(dict(ARGS, domain="Example.dev"), "domain is not valid")
        self.check_refused(dict(ARGS, domain="example.dev\n"), "domain is not valid")

    def test_invalid_project(self):
        for bad in ("Demo", "1demo", "demo-", "-demo", "de_mo", "demo demo", "d" * 15,
                    "demo\n", "demo/x", "demo.dev"):
            with self.subTest(project=bad):
                self.check_refused(dict(ARGS, project=bad), "project is not valid")

    def test_invalid_hosts(self):
        for bad, sentence in (
                ("Demo-dev.example.dev", "name in lower case"),
                ("demo-dev.example.dev.", "name in lower case"),
                ("demo-dev.example.dev\n", "name in lower case"),
                ("demo-dev.example.dev ", "name in lower case"),
                (" demo-dev.example.dev", "name in lower case"),
                ("demo-dev.example.dev,", "name in lower case"),
                (",demo-dev.example.dev", "name in lower case"),
                ("demo-dev.example.dev,,demo-api-dev.example.dev", "name in lower case"),
                ("demo-dev.example.dev, demo-api-dev.example.dev", "name in lower case"),
                ("demo-dev.example.dev;demo-api-dev.example.dev", "name in lower case"),
                ("demo_dev.example.dev", "name in lower case"),
                ("demo-.example.dev", "name in lower case"),
                ("*.example.dev", "name in lower case"),
                ("demo-dev.example.dev&name=x", "name in lower case"),
                ("demo-dev.example.dev?x=1", "name in lower case"),
                ("demo-dev.example.dev/x", "name in lower case"),
                ("demo-dev.example.dev#x", "name in lower case"),
                ("demo-%s.example.dev" % ("a" * 60), "name in lower case"),
                ("example.dev", "name in lower case"),
                ("demo-dev.example.net", "one label under example.dev"),
                ("demo-dev.notexample.dev", "one label under example.dev"),
                ("demo-dev.api.example.dev", "one label under example.dev"),
                ("demo-dev.example.dev.example.dev", "one label under example.dev"),
                ("demo-dev.example.dev,demo-dev.example.net", "one label under example.dev"),
                ("other-dev.example.dev", "begin with demo-"),
                ("demodev.example.dev", "begin with demo-"),
                ("demo.example.dev", "begin with demo-"),
                ("www.example.dev", "begin with demo-"),
                ("demo-dev.example.dev,other-dev.example.dev", "begin with demo-"),
                ("demo-dev.example.dev,demo-dev.example.dev", "given twice"),
                (",".join((H, H2, H)), "given twice")):
            with self.subTest(hosts=bad):
                self.check_refused(dict(ARGS, hosts=bad), "hosts is not valid")
                self.check_refused(dict(ARGS, hosts=bad), sentence)

    def test_every_valid_host_passes_the_allowlists(self):
        """What validate accepts, the read's shape and the body's guard accept."""
        key = common.Hidden(KEY, common.KEY_SHOWN)
        for project, host, domain in (("demo", H, "example.dev"), ("demo", H2, "example.dev"),
                                      ("d", "d-x.example.dev", "example.dev"),
                                      ("demo", "demo-dev.a.example.co.uk", "a.example.co.uk"),
                                      ("demo", "demo-" + "a" * 58 + ".example.dev",
                                       "example.dev"),
                                      ("a-b", "a-b-dev.1example.dev", "1example.dev")):
            with self.subTest(host=host):
                args = dict(ARGS, project=project, hosts=host, domain=domain)
                self.assertIsNone(skill.validate(args))
                self.assertIsNone(common.read_use_refusal(records_read(host), PLUGIN, key))
                self.assertIsNone(common.record_body_refusal(common.record_body(host, project)))


class TestCommands(unittest.TestCase):
    def test_the_reads_argument_for_argument(self):
        r, ctx = run_skill({H2: records(record(H2)), H: records(), H3: records(record(H3))},
                           dict(ARGS, hosts=",".join((H2, H, H3))))
        self.assertEqual([c[:2] for c in ctx.calls],
                         [("secret", SECRET_READ), ("GET", ZONE_READ),
                          ("GET", records_read(H2)), ("GET", records_read(H)),
                          ("GET", records_read(H3))])
        self.assertEqual(GET[1:], list(common.CURL_GET))
        self.assertEqual(hosts_of(r), [(H2, "ready"), (H, "missing"), (H3, "ready")])

    def test_the_key_and_the_zone_s_id_are_in_no_command_shown(self):
        secret = stored()
        _, ctx = run_skill({H: records(record())}, secret=secret)
        self.assertEqual([c[3] for c in ctx.calls],
                         ["gcloud " + SECRET_LINE, ZONE_SHOWN[2:], records_shown(H)[2:]])
        for kind, argv, bearer, line in ctx.calls:
            self.assertNotIn(KEY, " ".join(argv))
            self.assertNotIn(KEY, line)
            self.assertNotIn(ZONE_ID, line)
            if kind != "secret":
                self.assertIs(bearer, secret[1])

    def test_the_records_read_is_of_this_command_only(self):
        key = common.Hidden(KEY, common.KEY_SHOWN)
        self.assertIsNone(common.read_use_refusal(records_read(H), PLUGIN, key))
        self.assertIsNotNone(common.read_use_refusal(records_read(H), PLUGIN, None))
        for other in ("aleogr", "aleogr-cloud-gcp", None):
            self.assertIsNotNone(common.read_use_refusal(records_read(H), other, key))

    def test_the_module_never_reads_the_key_and_writes_nothing(self):
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        for word in (".value", "ctx.write", "ctx.run(", "print(", "open(", "subprocess",
                     "os.environ", "c.err", "c.text", "POST", "PUT", "PATCH", "DELETE",
                     "CURL_POST", "record_body"):
            self.assertNotIn(word, code, word)
        self.assertFalse(getattr(skill, "WRITES", False))
        self.assertNotIn(SKILL, common.WRITE_SHAPES)

    def test_mode_apply_writes_nothing(self):
        args = dict(ARGS, mode="apply")
        ctx = RecordContext(skill, SKILL, args, stored(), answers_of({H: records()}),
                            mode="apply")
        r = skill.run(dict(args), ctx)
        self.assertFalse(ctx.writable)
        self.assertEqual((ctx.methods(), hosts_of(r)), (["secret", "GET", "GET"],
                                                        [(H, "missing")]))


class TestTheKeyAndTheZone(unittest.TestCase):
    """The states and the sentences of cloudflare_zone-describe, with no host read."""

    def check(self, r, ctx, status, key, line, calls):
        self.assertEqual((r.status, r.block["outputs"], r.lines, ctx.methods()),
                         (status, {"key": key, "hosts": []}, [line], calls))

    def test_not_stored(self):
        r, ctx = run_skill({H: records(record())}, secret=unread(NOT_FOUND))
        self.check(r, ctx, "unchanged", "not stored",
                   zone_skill.NOT_STORED % ("cloudflare-dns", PID), ["secret"])
        self.assertNotIn("NOT_FOUND", shown(r))

    def test_the_secret_s_read_failed(self):
        r, ctx = run_skill({H: records(record())}, secret=unread("ERROR: PERMISSION_DENIED"))
        self.check(r, ctx, "failed", None,
                   zone_skill.SECRET_FAILED % ("cloudflare-dns", PID), ["secret"])

    def test_not_a_token(self):
        r, ctx = run_skill({H: records(record())}, secret=stored("my token " + KEY))
        self.check(r, ctx, "unchanged", "refused", zone_skill.NOT_A_TOKEN % "cloudflare-dns",
                   ["secret"])
        self.assertNotIn(KEY, shown(r))

    def test_refused_by_cloudflare(self):
        r, ctx = run_skill({H: records(record())}, zone=REFUSED)
        self.check(r, ctx, "unchanged", "refused",
                   zone_skill.KEY_REFUSED % ("example.dev", "cloudflare-dns"),
                   ["secret", "GET"])

    def test_no_zone(self):
        r, ctx = run_skill({H: records(record())}, zone=zones())
        self.check(r, ctx, "unchanged", "refused",
                   zone_skill.NO_ZONE % ("cloudflare-dns", "example.dev"), ["secret", "GET"])

    def test_the_zone_not_reached(self):
        for zone, line in ((common.Completed(6, "", "curl: (6)"), zone_skill.CURL_FAILED),
                           ("<html>", zone_skill.ANSWER_FAILED),
                           (zones("example.dev", "example.dev"), zone_skill.ANSWER_FAILED),
                           (zones("other.example"), zone_skill.ANSWER_FAILED)):
            with self.subTest(zone=zone):
                r, ctx = run_skill({H: records(record())}, zone=zone)
                self.check(r, ctx, "failed", None, line % "example.dev", ["secret", "GET"])

    def test_a_zone_whose_id_is_not_an_id_is_failed(self):
        """The id goes into a URL: anything but 32 hexadecimal digits is not used."""
        for bad in (None, "", 7, "abc", ZONE_ID.upper(), ZONE_ID + "0", ZONE_ID[:-1],
                    ZONE_ID[:-1] + "g", ZONE_ID + "/dns_records?name=x", "../" + ZONE_ID[3:],
                    [ZONE_ID], KEY):
            with self.subTest(id=bad):
                zone = json.dumps({"success": True,
                                   "result": [{"id": bad, "name": "example.dev"}]})
                r, ctx = run_skill({H: records(record())}, zone=zone)
                self.check(r, ctx, "failed", None, skill.ZONE_ID_FAILED % "example.dev",
                           ["secret", "GET"])
        zone = json.dumps({"success": True, "result": [{"name": "example.dev"}]})
        r, ctx = run_skill({H: records(record())}, zone=zone)
        self.assertEqual((r.status, ctx.methods()), ("failed", ["secret", "GET"]))


class TestTheRecord(unittest.TestCase):
    def test_missing(self):
        r, _ = run_skill({H: records()})
        self.assertEqual((r.status, r.block["outputs"], r.lines),
                         ("unchanged", {"key": "ready", "hosts": [{"host": H, "record": "missing"}]},
                          [skill.MISSING_LINE % H]))

    def test_ready_only_for_exactly_the_one_record(self):
        for item in (record(), record(content="ghs.googlehosted.com."), record(ttl=300),
                     record(tags=["x"], proxiable=True, created_on="2026-01-01T00:00:00Z")):
            with self.subTest(item=item):
                r, _ = run_skill({H: records(item)})
                self.assertEqual((r.status, r.block["outputs"]),
                                 ("unchanged", {"key": "ready",
                                                "hosts": [{"host": H, "record": "ready"}]}))
                self.assertEqual(r.lines, [skill.READY_LINE % (H, "aleogr:demo")])

    def test_the_comment_is_this_project_s(self):
        r, _ = run_skill({"other-dev.example.dev": records(record("other-dev.example.dev"))},
                         dict(ARGS, project="other", hosts="other-dev.example.dev"))
        self.assertEqual(r.block["outputs"]["hosts"][0],
                         {"host": "other-dev.example.dev", "record": "other",
                          "differs": ["owner"]})

    def test_the_record_of_another_project_is_owner_and_is_never_to_be_removed(self):
        # Finding 3: the comment `aleogr:<another project's name>`.
        for comment in ("aleogr:other", "aleogr:demo-x", "aleogr:d", "aleogr:" + "o" * 14):
            with self.subTest(comment=comment):
                r, _ = run_skill({H: records(record(comment=comment))})
                self.assertEqual((r.status, r.block["outputs"]["hosts"]),
                                 ("unchanged", [{"host": H, "record": "other",
                                                 "differs": ["owner"]}]))
                self.assertEqual(r.lines, [
                    "demo-dev.example.dev has the DNS record of another project: the comment "
                    "of the record names the project it belongs to, and the name is that "
                    "project's. It is left as it is and must not be removed: change the "
                    "declaration of demo so that it no longer asks for this name."])
                # The other project's name is never printed, and nothing advises removal.
                self.assertNotIn(comment, shown(r))
                self.assertNotIn("remove or change it by hand", shown(r))
        r, _ = run_skill({H: records(record(type="A", content="192.0.2.1",
                                            comment="aleogr:other"))})
        self.assertEqual(r.block["outputs"]["hosts"][0]["differs"],
                         ["type", "content", "owner"])
        item = skill.other_item(H, "example.dev", "demo", ["owner"])
        self.assertEqual(item["how"], skill.HOW_OWNER % (H, "example.dev", "demo"))
        self.assertIn("Do not remove or change that record", item["how"])
        self.assertIn("change the declaration of demo", item["how"])
        self.assertEqual(skill.other_item(H, "example.dev", "demo", ["comment"]),
                         skill.other_item(H, "example.dev", "demo"))

    def test_anything_else_is_other_in_fixed_words(self):
        for items, differs in OTHERS:
            with self.subTest(items=items):
                r, _ = run_skill({H: records(*items)})
                self.assertEqual((r.status, r.block["outputs"]),
                                 ("unchanged", {"key": "ready", "hosts": [
                                     {"host": H, "record": "other", "differs": differs}]}))
                self.assertEqual(r.lines, [skill.OTHER_LINE % (
                    H, skill.difference_words(differs), "example.dev")])
                self.assertTrue(set(differs) <= set(skill.DIFFERENCES))
                self.assertEqual(r.block["pending"], [])
                for word in SECRET_WORDS + ("2001:db8", "v=x", "mine"):
                    self.assertNotIn(word, shown(r))

    def test_a_failed_read_fails_the_run_and_reads_no_other_host(self):
        args = dict(ARGS, hosts=",".join((H2, H, H3)))
        for answer, line in (
                [(REFUSED, skill.RECORDS_REFUSED % (H, "cloudflare-dns", "example.dev")),
                 (json.dumps({"success": False}),
                  skill.RECORDS_REFUSED % (H, "cloudflare-dns", "example.dev")),
                 (common.Completed(6, "", "curl: (6) Could not resolve host"),
                  skill.RECORDS_CURL_FAILED % H),
                 (common.Completed(1, records(record()), ""), skill.RECORDS_CURL_FAILED % H),
                 (common.Completed(124, "", ""), skill.RECORDS_CURL_FAILED % H)]
                + [(text, skill.RECORDS_ANSWER_FAILED % H) for text in NOT_ANSWERS]):
            with self.subTest(answer=answer):
                r, ctx = run_skill({H2: records(record(H2)), H: answer, H3: records()}, args)
                self.assertEqual((r.status, r.block["outputs"], r.lines),
                                 ("failed", {"key": "ready", "hosts": []}, [line]))
                self.assertEqual([c[1][-1] for c in ctx.calls[2:]],
                                 [records_read(H2)[-1], records_read(H)[-1]])

    def test_nothing_of_the_answer_is_shown(self):
        extra = {"errors": [{"code": 9109, "message": "Secret message of Cloudflare"}],
                 "messages": ["Secret message"]}
        for answer in (records(record(), **extra), records(**extra),
                       records(record(type="A", content="192.0.2.1"), **extra),
                       json.dumps(dict(extra, success=False)),
                       "<html>Secret message %s</html>" % ZONE_ID,
                       common.Completed(6, "", "curl: (6) Secret message")):
            with self.subTest(answer=answer):
                r, _ = run_skill({H: answer})
                for word in SECRET_WORDS + (ZONE_ID,):
                    self.assertNotIn(word, shown(r))

    def test_the_key_echoed_by_an_answer_is_never_shown(self):
        """The real ctx.read writes the key `<key>` in what curl printed, on either
        stream, with any exit; neither is in the answer."""
        for text in (records(record(), messages=[KEY]), records(messages=[KEY]),
                     records(record(comment=KEY)), records(record(name=KEY)),
                     json.dumps({"success": False, "errors": [{"message": "Bearer " + KEY}]}),
                     "Authorization: Bearer " + KEY, KEY):
            for done in (common.Completed(0, text, ""), common.Completed(0, text, KEY),
                         common.Completed(1, text, text),
                         common.Completed(1, "", 'header = "Authorization: Bearer %s"' % KEY)):
                with self.subTest(text=text, code=done.code):
                    r, _ = run_skill({H: done},
                                     zone=zones("example.dev", messages=[KEY]))
                    for word in (KEY, "fixture-key", common.KEY_SHOWN, "Bearer", ZONE_ID):
                        self.assertNotIn(word, shown(r))

    def test_the_result_block(self):
        for r in (run_skill({H: records(record())})[0], run_skill({H: records()})[0],
                  run_skill({H: REFUSED})[0], run_skill({H: ""}, zone=REFUSED)[0],
                  run_skill({}, secret=unread(NOT_FOUND))[0],
                  run_skill({}, dict(ARGS, hosts="x"))[0]):
            b = r.block
            self.assertEqual((b["family"], b["provider"], b["action"], b["mode"]),
                             ("dns", "cloudflare", "record-describe", "plan"))
            self.assertEqual((list(b["outputs"]), b["resources"], b["pending"], b["cost"]),
                             (["key", "hosts"], [], [], {"fixed": False, "notes": "read-only"}))
            self.assertIn(b["outputs"]["key"], ("ready", "not stored", "refused", None))
            if b["outputs"]["key"] != "ready":
                self.assertEqual(b["outputs"]["hosts"], [])
            if b["outputs"]["key"] is None:
                self.assertEqual(b["status"], "failed")


STAND_IN_GCLOUD = """#!/bin/sh
# A gcloud that answers as the real one does: a value on its standard output, an error
# on its standard error.
echo "$*" >> "$FAKE_LOG"
[ -f "$STAND_IN/gcloud.out" ] && cat "$STAND_IN/gcloud.out"
[ -f "$STAND_IN/gcloud.err" ] && cat "$STAND_IN/gcloud.err" >&2
exit "$(cat "$STAND_IN/gcloud.code")"
"""
CURL_FILE = "curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_"
ZONE_FILE = CURL_FILE + "GET_https:__api.cloudflare.com_client_v4_zones?name=example.dev"
POST_FILE = CURL_FILE + "POST"
ECHO = 'curl: (26) header = "Authorization: Bearer %s"\n' % KEY


def records_file(host):
    return CURL_FILE + ("GET_https:__api.cloudflare.com_client_v4_zones_%s_dns_records?name=%s"
                        % (ZONE_ID, host))


def post_file(host):
    return POST_FILE + ('_--header_Content-Type:_application_json_--data_{"type":"CNAME",'
                        '"name":"%s"' % host)


def log_line(argv):
    """The fake curl's log line of a command given the key."""
    return " ".join(argv) + STDIN


class CommandCase(unittest.TestCase):
    """bin/aleogr-dns-cloudflare as a process: the real runners, the fake curl of
    tests/bin, a stand-in gcloud."""

    SKILL = SKILL

    def setUp(self):
        self.folder = tempfile.mkdtemp(prefix="aleogr-record-")
        self.addCleanup(shutil.rmtree, self.folder, ignore_errors=True)
        self.bins = os.path.join(self.folder, "bin")
        self.responses = os.path.join(self.folder, "responses")
        self.cwd = os.path.join(self.folder, "cwd")
        for d in (self.bins, self.responses, self.cwd):
            os.makedirs(d)
        self.log = os.path.join(self.folder, "log")
        for name, text in (("gcloud", STAND_IN_GCLOUD),
                           ("curl", '#!/bin/sh\nexec "%s/curl" "$@"\n' % TESTS_BIN)):
            path = os.path.join(self.bins, name)
            with open(path, "w") as f:
                f.write(text)
            os.chmod(path, 0o755)

    def put(self, name, text):
        with open(os.path.join(self.folder, name), "w") as f:
            f.write(text)

    def run_command(self, responses, gcloud=(0, KEY + "\n", ""), args=ARGS, options=()):
        """(exit code, stdout, stderr, call log) of one run. `responses` are the fake
        curl's files ({name without .txt: text}; a name ending in `!` is a failing
        curl, a text of None no file); the zone's read answers the zone unless a file of
        it is given."""
        if os.path.exists(self.log):
            os.remove(self.log)
        shutil.rmtree(self.responses)
        os.makedirs(self.responses)
        for name in os.listdir(self.folder):
            if name.startswith(".count_"):  # the fake's counters of numbered responses
                os.remove(os.path.join(self.folder, name))
        self.put("gcloud.code", "%d\n" % gcloud[0])
        self.put("gcloud.out", gcloud[1])
        self.put("gcloud.err", gcloud[2])
        files = {ZONE_FILE: zones("example.dev")}
        files.update(responses)
        for name, text in files.items():
            if text is None:
                continue
            name = name[:-1] + ".txt.exit1" if name.endswith("!") else name + ".txt"
            with open(os.path.join(self.responses, name), "w") as f:
                f.write(text)
        env = dict(os.environ, PATH=self.bins + os.pathsep + os.environ["PATH"],
                   FAKE_LOG=self.log, FAKE_RESPONSES=self.responses, STAND_IN=self.folder,
                   PYTHONDONTWRITEBYTECODE="1")
        for name in ("FAKE_STDIN", "FAKE_AFTER", "FAKE_FOLDER"):
            env.pop(name, None)
        argv = ([os.path.join(ROOT, "bin", PLUGIN)] + list(options) + [self.SKILL]
                + ["%s=%s" % kv for kv in args.items()])
        p = subprocess.run(argv, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                           stderr=subprocess.PIPE, cwd=self.cwd, env=env, timeout=120)
        calls = []
        if os.path.exists(self.log):
            with open(self.log) as f:
                calls = f.read().splitlines()
        return p.returncode, p.stdout.decode("utf-8"), p.stderr.decode("utf-8"), calls

    def check_nothing_secret(self, out, err):
        """The key and the zone's id: nowhere, in any form the fixtures hold."""
        for text in (out, err):
            for word in (KEY, "fixture-key", "Bearer", "key>", ZONE_ID, ZONE_ID[:16],
                         RECORD_ID, "Authentication error", "curl: ("):
                self.assertNotIn(word, text)

    def check_commands(self, err, calls, want):
        """The `+ ` lines are exactly the commands run, and the call log is `want`
        (a list of (the line shown, the log line))."""
        plus = [line for line in err.splitlines() if line.startswith("+ ")]
        self.assertEqual(plus, [w[0] for w in want])
        self.assertEqual(calls, [w[1] for w in want])
        self.assertEqual([line for line in err.splitlines() if not line.startswith("+ ")], [])


SECRET_CALL = ("+ gcloud " + SECRET_LINE, SECRET_LINE)
ZONE_CALL = (ZONE_SHOWN, log_line(ZONE_READ))


def get_call(host):
    return (records_shown(host), log_line(records_read(host)))


class TestTheCommand(CommandCase):
    BOTH = ",".join((H, H2))
    CASES = (
        # name, hosts, the fake's files, gcloud, key, status, the hosts' states, the reads
        ("ready", H, {records_file(H): records(record())}, None, "ready", "unchanged",
         [(H, "ready")], [H]),
        ("missing", H, {records_file(H): records()}, None, "ready", "unchanged",
         [(H, "missing")], [H]),
        ("other", H, {records_file(H): records(record(type="A", content="192.0.2.1"))}, None,
         "ready", "unchanged", [(H, "other")], [H]),
        ("two hosts", BOTH, {records_file(H): records(),
                             records_file(H2): records(record(H2), record(H2))}, None,
         "ready", "unchanged", [(H, "missing"), (H2, "other")], [H, H2]),
        ("every answer echoes the key", BOTH,
         {ZONE_FILE: zones("example.dev", messages=[KEY]),
          records_file(H): records(record(note=KEY), messages=["Bearer " + KEY]),
          records_file(H2): records(messages=[KEY])}, None, "ready", "unchanged",
         [(H, "ready"), (H2, "missing")], [H, H2]),
        ("a record whose comment is the key", H, {records_file(H): records(record(comment=KEY))},
         None, "ready", "unchanged", [(H, "other")], [H]),
        ("the records' read refused, the key echoed", BOTH,
         {records_file(H): json.dumps({"success": False,
                                       "errors": [{"message": "Bearer " + KEY}]})}, None,
         "ready", "failed", [], [H]),
        ("not json, the key echoed", H,
         {records_file(H): "<html>Authorization: Bearer %s</html>" % KEY}, None, "ready",
         "failed", [], [H]),
        ("curl fails on a host, the key echoed", BOTH,
         {records_file(H): records(), records_file(H2) + "!": ECHO}, None, "ready", "failed",
         [], [H, H2]),
        ("curl fails on the zone, the key echoed", H,
         {ZONE_FILE: None, ZONE_FILE + "!": ECHO, records_file(H): records()}, None, None,
         "failed", [], []),
        ("the key refused, echoed", H,
         {ZONE_FILE: json.dumps({"success": False, "errors": [{"message": KEY}]}),
          records_file(H): records()}, None, "refused", "unchanged", [], []),
        ("no zone", H, {ZONE_FILE: zones(), records_file(H): records()}, None, "refused",
         "unchanged", [], []),
        ("not a token", H, {records_file(H): records()}, (0, "my token is %s\n" % KEY, ""),
         "refused", "unchanged", [], None),
        ("not stored", H, {records_file(H): records()}, (1, "", NOT_FOUND + "\n"),
         "not stored", "unchanged", [], None),
        ("a failed read of the secret that printed the key", H, {records_file(H): records()},
         (1, KEY + "\n", "ERROR: UNAVAILABLE %s\n" % KEY), None, "failed", [], None),
    )

    def test_every_state_and_the_key_in_no_output(self):
        for name, hosts, files, gcloud, key, status, states, reads in self.CASES:
            for options in ((), ("--json",), ("--read-only",), ("--read-only", "--json")):
                with self.subTest(case=name, options=options):
                    code, out, err, calls = self.run_command(
                        files, gcloud or (0, KEY + "\n", ""), dict(ARGS, hosts=hosts), options)
                    self.assertEqual(code, 0, err)
                    self.check_nothing_secret(out, err)
                    want = [SECRET_CALL]
                    if reads is not None:
                        want += [ZONE_CALL] + [get_call(h) for h in reads]
                    self.check_commands(err, calls, want)
                    for line in calls:
                        self.assertNotRegex(line, "POST|PUT|PATCH|DELETE")
                    if "--json" in options:
                        doc = json.loads(out)
                        self.assertEqual((doc["status"], doc["outputs"]["key"],
                                          [(h["host"], h["record"])
                                           for h in doc["outputs"]["hosts"]]),
                                         (status, key, states))
                        self.assertEqual(doc["pending"], [])
                    else:
                        self.assertIn('"status": "%s"' % status, out)
                        self.assertIn('"key": %s' % json.dumps(key), out)
                        self.assertIn("```aleogr-result", out)

    def test_invalid_arguments_run_nothing(self):
        for args in (dict(ARGS, hosts="demo-dev.example.net"), dict(ARGS, project="Demo"),
                     dict(ARGS, hosts="other-dev.example.dev"), dict(ARGS, domain="x"),
                     {"projectId": PID, "domain": "example.dev", "hosts": H}):
            with self.subTest(args=args):
                code, out, err, calls = self.run_command({records_file(H): records()},
                                                         args=args, options=("--json",))
                doc = json.loads(out)
                self.assertEqual((code, calls, doc["status"], doc["outputs"]),
                                 (0, [], "failed", {"key": None, "hosts": []}))
                self.assertNotIn("+ ", err)

    def test_mode_apply_writes_nothing(self):
        """The skill has no mode: `mode=apply` changes nothing of what runs."""
        code, out, err, calls = self.run_command({records_file(H): records(),
                                                  POST_FILE: records()},
                                                 args=dict(ARGS, mode="apply"))
        self.check_nothing_secret(out, err)
        self.assertEqual(calls, [SECRET_LINE, ZONE_CALL[1], get_call(H)[1]])


if __name__ == "__main__":
    unittest.main()

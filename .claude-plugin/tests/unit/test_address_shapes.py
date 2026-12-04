"""Unit tests of the shapes of the addresses (stage 5a-2) in the shared module: the read
of a host's records and the one write of the DNS provider (the `POST`, of
cloudflare_record-add only, its body exactly the one record the tooling makes), the two
reads and the one write of Cloud Run's domain mappings (the create, of gcp_address-setup
only), what no skill may ever run (`delete`, `update`, `--force-override`, `PUT`, `PATCH`,
`DELETE`), that `gcloud beta` opens nothing that is refused without it, and how the fake
curl of the scenarios answers and logs a `POST`.

Run: python3 -m unittest discover -s .claude-plugin/tests/unit
No provider is reached. The only key is the fictitious one of the fixtures.
"""

import io
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.dont_write_bytecode = True

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from helpers import load_skill, plugin_commands, plugin_root  # noqa: E402

import aleogr_common as common  # noqa: E402

DNS = "aleogr-dns-cloudflare"
CLOUD = "aleogr-cloud-gcp"
OTHERS = [n for n in plugin_commands() if n != DNS]
EVERY_COMMAND = [None] + plugin_commands()
KEY = "fixture-key-000000000000000000000000"
STDIN = 'header = "Authorization: Bearer %s"\n' % KEY
TESTS_BIN = os.path.normpath(os.path.join(HERE, "..", "bin"))

RECORD_ADD = "cloudflare_record-add"
ADDRESS_SETUP = "gcp_address-setup"
# The two skills that remove (stage 6.1a): each has one exception to what no skill may
# run, pinned in test_writes.py; here they are left out only for their own one command.
RECORD_REMOVE = "cloudflare_record-remove"
ADDRESS_REMOVE = "gcp_address-remove"
# Every skill that has a write shape, and some that have none.
SKILLS = sorted(common.WRITE_SHAPES) + [
    "github_ci-setup", "project-declare", "cloudflare_zone-describe",
    "cloudflare_record-describe", "gcp_address-describe", "project-apply"]

ZONE = "0123456789abcdef0123456789abcdef"
API = "https://api.cloudflare.com/client/v4"
HOST = "demo-dev.example.dev"
RECORDS = "%s/zones/%s/dns_records" % (API, ZONE)
BODY = ('{"type":"CNAME","name":"demo-dev.example.dev","content":"ghs.googlehosted.com",'
        '"proxied":false,"ttl":1,"comment":"aleogr:demo"}')
# The golden commands, argument for argument.
GET = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30", "--config", "-",
       "--request", "GET", RECORDS + "?name=" + HOST]
POST = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30", "--config", "-",
        "--request", "POST", "--header", "Content-Type: application/json", "--data", BODY,
        RECORDS]
P = "aleogr-dev-demo-ab12"
DESCRIBE = ["gcloud", "beta", "run", "domain-mappings", "describe", "--domain=" + HOST,
            "--region=us-central1", "--project=" + P, "--format=json"]
LIST = ["gcloud", "beta", "run", "domain-mappings", "list", "--region=us-central1",
        "--project=" + P, "--format=json"]
CREATE = ["gcloud", "beta", "run", "domain-mappings", "create", "--service=demo-web",
          "--domain=" + HOST, "--region=us-central1", "--project=" + P]


def key():
    return common.Hidden(KEY, "<key>")


def body(**change):
    """The record's body with some keys changed (a value of None removes the key),
    written as record_body writes it."""
    record = json.loads(BODY)
    for k, v in change.items():
        if v is None:
            record.pop(k, None)
        else:
            record[k] = v
    return json.dumps(record, separators=(",", ":"))


def post(data=BODY, url=RECORDS):
    return POST[:-2] + [data, url]


def record_refusal(argv, plugin=DNS, skill=RECORD_ADD, bearer=True):
    return common.write_refusal(skill, argv, plugin=plugin,
                                bearer=key() if bearer is True else bearer)


# ---------------------------------------------------------------------------
# A host


GOOD_HOSTS = [
    "demo-dev.example.dev", "demo-web-dev.example.dev", "a-dev.example.dev",
    "my-app-status-page-dev.example.dev", "p1-c2-dev.sub.example.dev",
    "a" * 63 + ".example.dev", "demo-dev.example.co.uk",
]
BAD_HOSTS = [
    "", "example.dev", "dev", "demo-dev", "Demo-dev.example.dev", "demo-dev.Example.dev",
    "demo-dev.example.DEV", "demo_dev.example.dev", "*.example.dev", "demo-dev.*.dev",
    "-demo.example.dev", "demo-.example.dev", "demo-dev.-example.dev", "demo-dev.example-.dev",
    "1demo.example.dev", "demo-dev..example.dev", ".demo-dev.example.dev",
    "demo-dev.example.dev.", "demo-dev.example.d", "demo-dev.example.d3v",
    "a" * 64 + ".example.dev", "demo-dev.example.dev&type=A", "demo-dev.example.dev#x",
    "demo-dev.example.dev%2e", "demo-dev.example.dev?x=1", "demo-dev.example.dev/x",
    "demo-dev.example.dev x", "demo-dev.example.dev\n", "\ndemo-dev.example.dev",
    "demo-dev.example.dev\nx.example.dev", "demo-dev.example.dev:443", "user@demo.example.dev",
    "demo-dév.example.dev", "xn--.example.dev", "demo-dev.example.dev,x.example.dev",
    "a-b." + ".".join(["a" * 60] * 4) + ".example.dev",
]


class TestHost(unittest.TestCase):
    def test_the_form(self):
        for host in GOOD_HOSTS:
            self.assertIsNotNone(re.fullmatch(common.HOST_RE, host), host)
        for host in BAD_HOSTS:
            self.assertIsNone(re.fullmatch(common.HOST_RE, host), host)

    def test_at_most_253_characters(self):
        long = "a-b." + ".".join(["a" * 60] * 3) + ".example.dev"
        self.assertLessEqual(len(long), 253)
        self.assertIsNotNone(re.fullmatch(common.HOST_RE, long))


# ---------------------------------------------------------------------------
# The read of a host's records


class TestRecordsRead(unittest.TestCase):
    def test_it_is_a_read_of_the_dns_command_only(self):
        self.assertIsNone(common.read_refusal(GET, DNS))
        self.assertIsNone(common.read_use_refusal(GET, DNS, key()))
        self.assertEqual(common.read_use_refusal(GET, DNS),
                         "curl without the key on its standard input")
        for plugin in [None] + OTHERS:
            self.assertEqual(common.read_refusal(GET, plugin), "curl is not a provider command")
        for host in GOOD_HOSTS:
            self.assertIsNone(common.read_refusal(GET[:-1] + [RECORDS + "?name=" + host], DNS))

    def test_the_arguments_exactly(self):
        self.assertEqual(GET[1:-1], list(common.CURL_GET))
        self.assertEqual(common.CURL_GET[0], "--disable")
        self.assertIsNotNone(re.fullmatch(common.ZONE_ID_RE, ZONE))

    def test_the_url_is_matched_in_full(self):
        def url(u):
            return GET[:-1] + [u]
        refused = [url(RECORDS + "?name=" + h) for h in BAD_HOSTS] + [
            url(RECORDS),
            url(RECORDS + "?name=" + HOST + "&type=CNAME"),
            url(RECORDS + "?name=" + HOST + "&per_page=50"),
            url(RECORDS + "?name=" + HOST + "#x"),
            url(RECORDS + "?name=" + HOST + "%00"),
            url(RECORDS + "?type=CNAME&name=" + HOST),
            url(RECORDS + "?name.contains=" + HOST),
            url(RECORDS + "/?name=" + HOST),
            url(RECORDS + "/abc?name=" + HOST),
            url("%s/zones/%s/dns_records?name=%s" % (API, ZONE[:-1], HOST)),
            url("%s/zones/%s0/dns_records?name=%s" % (API, ZONE, HOST)),
            url("%s/zones/%s/dns_records?name=%s" % (API, ZONE.upper(), HOST)),
            url("%s/zones/%s/dns_records?name=%s" % (API, "g" * 32, HOST)),
            url("%s/zones/%s/../x/dns_records?name=%s" % (API, ZONE, HOST)),
            url("%s/zones/%s/dns_records/export?name=%s" % (API, ZONE, HOST)),
            url("%s/accounts/%s/dns_records?name=%s" % (API, ZONE, HOST)),
            url(("%s/zones/%s/dns_records?name=%s" % (API, ZONE, HOST)).replace("https", "http")),
            url(("%s/zones/%s/dns_records?name=%s" % (API, ZONE, HOST)).replace(
                "api.cloudflare.com", "api.cloudflare.com.example.dev")),
            url(RECORDS + "?name=" + HOST + " --output x"),
            GET[1:], GET + ["x"], GET[:-1] + ["--output", "x", GET[-1]],
            ["curl"] + GET[2:], GET[:4] + ["--max-time", "300"] + GET[6:],
            GET[:9] + ["HEAD", GET[-1]], GET[:8] + [GET[-1]],
        ]
        for cmd in refused:
            with self.subTest(cmd=cmd):
                self.assertIsNotNone(common.read_refusal(cmd, DNS))
                self.assertIsNotNone(common.read_use_refusal(cmd, DNS, key()))

    def test_it_is_never_a_write(self):
        for skill in SKILLS:
            for plugin in EVERY_COMMAND:
                self.assertIsNotNone(common.write_refusal(skill, GET, plugin=plugin,
                                                          bearer=key()), (skill, plugin))


# ---------------------------------------------------------------------------
# The body of the one record


class TestRecordBody(unittest.TestCase):
    def test_the_helper_writes_the_golden_text(self):
        self.assertEqual(common.record_body(HOST, "demo"), BODY)
        self.assertEqual(json.loads(BODY), {
            "type": "CNAME", "name": HOST, "content": "ghs.googlehosted.com",
            "proxied": False, "ttl": 1, "comment": "aleogr:demo"})
        self.assertEqual(list(json.loads(BODY)), list(common.RECORD_KEYS))
        self.assertEqual(common.record_comment("demo"), "aleogr:demo")
        self.assertIsNone(common.record_body_refusal(BODY))
        self.assertNotIn(" ", BODY)

    def test_every_address_of_a_project(self):
        for host, project in (("demo-dev.example.dev", "demo"),
                              ("demo-web-dev.example.dev", "demo"),
                              ("my-app-status-page-dev.example.dev", "my-app"),
                              ("p" + "r" * 13 + "-c" + "o" * 19 + "-dev.example.dev",
                               "p" + "r" * 13),
                              ("abc-dev.sub.example.dev", "abc")):
            with self.subTest(host=host):
                self.assertIsNone(common.record_body_refusal(common.record_body(host, project)))

    def test_the_guard_does_not_hold_the_domain_and_says_so(self):
        """Finding 6 of the final review of stage 5a-2: no new mechanism. The command
        carries the zone as an id in its URL, never as a name, so the body's guard
        cannot hold the name to the zone: it accepts any depth and any domain, and the
        skill's validate() is what refuses them (DESIGN 10.4 says exactly this)."""
        for host in ("demo-dev.sub.example.dev", "demo-dev.a.b.example.dev",
                     "demo-dev.example.net"):
            self.assertIsNone(common.record_body_refusal(common.record_body(host, "demo")))
        doc = " ".join(common.record_body_refusal.__doc__.split())
        self.assertIn("What it does not hold: the domain.", doc)
        self.assertIn("is the rule of cloudflare_record-describe's validate() alone", doc)
        validate = load_skill(DNS, "cloudflare_record-describe").validate
        base = {"projectId": "demo-shared-1", "secret": "cloudflare-dns",
                "domain": "example.dev", "project": "demo"}
        self.assertIsNone(validate(dict(base, hosts="demo-dev.example.dev")))
        for host in ("demo-dev.sub.example.dev", "demo-dev.a.b.example.dev",
                     "demo-dev.example.net"):
            self.assertIn("one label under example.dev", validate(dict(base, hosts=host)))

    REFUSED = {
        "proxied true": body(proxied=True),
        "proxied a text": body(proxied="false"),
        "proxied a number": body(proxied=0),
        "proxied null": BODY.replace('"proxied":false', '"proxied":null'),
        "another content": body(content="example.com"),
        "another content, its dot": body(content="ghs.googlehosted.com."),
        "content upper case": body(content="GHS.GOOGLEHOSTED.COM"),
        "content a list": body(content=["ghs.googlehosted.com"]),
        "another type": body(type="A"),
        "type TXT": body(type="TXT"),
        "type lower case": body(type="cname"),
        "an extra key": BODY[:-1] + ',"tags":[]}',
        "an extra key, priority": BODY[:-1] + ',"priority":1}',
        "an extra key, settings": BODY[:-1] + ',"settings":{"flatten_cname":true}}',
        "a missing key, comment": body(comment=None),
        "a missing key, proxied": body(proxied=None),
        "a missing key, ttl": body(ttl=None),
        "ttl 300": body(ttl=300),
        "ttl a text": body(ttl="1"),
        "ttl a float": BODY.replace('"ttl":1', '"ttl":1.0'),
        "ttl true": body(ttl=True),
        "a comment of another kind": body(comment="made by hand"),
        "a comment with no project": body(comment="aleogr:"),
        "a comment with a bad project": body(comment="aleogr:Demo"),
        "a comment with more": body(comment="aleogr:demo and more"),
        "a comment with a line": body(comment="aleogr:demo\n"),
        "a comment of another project": body(comment="aleogr:other"),
        "a comment of a project that only starts the same": body(comment="aleogr:dem"),
        "a key twice, the first one refused": BODY.replace(
            '"proxied":false', '"proxied":true,"proxied":false'),
        "a key twice, the same value": BODY.replace(
            '"proxied":false', '"proxied":false,"proxied":false'),
        "spaces": json.dumps(json.loads(BODY)),
        "another order": json.dumps(dict(sorted(json.loads(BODY).items())),
                                    separators=(",", ":")),
        "an escape": BODY.replace("CNAME", "\\u0043NAME"),
        "a final newline": BODY + "\n",
        "a list of records": "[" + BODY + "]",
        "two records": BODY + BODY,
        "not JSON": "type=CNAME&name=" + HOST,
        "empty": "",
        "an empty object": "{}",
        "a file of curl": "@/tmp/body.json",
        "a file of curl, standard input": "@-",
        "NaN": BODY.replace('"ttl":1', '"ttl":NaN'),
        "null": "null",
    }
    REFUSED.update(("the host %r" % h, body(name=h)) for h in BAD_HOSTS)
    REFUSED["the host a number"] = body(name=1)

    def test_each_refusal(self):
        for what, data in sorted(self.REFUSED.items()):
            with self.subTest(what=what):
                self.assertIsNotNone(common.record_body_refusal(data), data)
                self.assertIsNotNone(record_refusal(post(data)), data)

    def test_the_reasons(self):
        for data, reason in (
                (body(proxied=True), "the record's proxied is not false"),
                (body(content="example.com"), "the record's content is not ghs.googlehosted.com"),
                (body(type="A"), "the record's type is not CNAME"),
                (BODY[:-1] + ',"tags":[]}', "the body has the key tags"),
                (body(comment=None), "the body lacks the key comment"),
                (body(name="Demo-dev.example.dev"), "the record's name is not a host"),
                (body(ttl=300), "the record's ttl is not 1"),
                (body(comment="x"), "the record's comment is not aleogr:<project>"),
                (body(comment="aleogr:other"),
                 "the record's name is not an address of the project of its comment"),
                (json.dumps(json.loads(BODY)), "the body is not written as record_body writes it"),
                ("{", "the body is not JSON, or has a key twice"),
                ("[]", "the body is not a JSON object"),
                (None, "the body is not text")):
            self.assertEqual(common.record_body_refusal(data), reason)

    def test_a_body_that_is_not_text(self):
        for data in (None, 1, b"{}", json.loads(BODY), [BODY]):
            self.assertIsNotNone(common.record_body_refusal(data))


# ---------------------------------------------------------------------------
# The one write of the DNS provider


class TestRecordWrite(unittest.TestCase):
    def test_the_golden_command(self):
        self.assertIsNone(record_refusal(POST))
        self.assertEqual(
            POST, ["curl"] + list(common.CURL_POST) + [common.record_body(HOST, "demo"), RECORDS])
        self.assertEqual(POST[:9], GET[:9])  # as every read, up to the method
        self.assertEqual(len(POST), 15)

    def test_it_takes_the_key_on_its_standard_input(self):
        self.assertEqual(record_refusal(POST, bearer=None),
                         "curl without the key on its standard input")
        self.assertEqual(record_refusal(POST, bearer=KEY), "the key is not a hidden value")
        self.assertIsNotNone(record_refusal(POST, bearer=common.Hidden("short")))
        with self.assertRaises(common.WriteRefused) as e:
            common.run_write(RECORD_ADD, POST, plugin=DNS, bearer=common.Hidden(KEY + " x"))
        self.assertNotIn(KEY, str(e.exception) + repr(e.exception))

    def test_only_the_skill_and_only_in_the_dns_command(self):
        for plugin in [None] + OTHERS:
            self.assertEqual(record_refusal(POST, plugin=plugin), "curl is not a provider command")
        for skill in SKILLS:
            if skill == RECORD_ADD:
                continue
            for plugin in EVERY_COMMAND:
                with self.subTest(skill=skill, plugin=plugin):
                    self.assertIsNotNone(record_refusal(POST, plugin=plugin, skill=skill))
        writers = [s for s in common.WRITE_SHAPES if common.WRITE_TOOLS.get(s) == "curl"]
        self.assertEqual(writers, [RECORD_ADD, RECORD_REMOVE])
        self.assertEqual(len(common.WRITE_SHAPES[RECORD_ADD]), 1)
        self.assertEqual(common.PLUGIN_TOOLS["curl"], (DNS,))

    def test_it_is_not_a_read(self):
        for plugin in EVERY_COMMAND:
            self.assertIsNotNone(common.read_refusal(POST, plugin))
            self.assertIsNotNone(common.read_use_refusal(POST, plugin, key()))

    def test_no_other_method(self):
        for method in ("PUT", "PATCH", "DELETE", "put", "Patch", "delete"):
            forms = [POST[:9] + [method] + POST[10:],
                     POST[:8] + ["--request=" + method] + POST[10:],
                     POST[:8] + ["-X", method] + POST[10:],
                     POST[:8] + ["-X" + method] + POST[10:],
                     POST[:9] + [method, RECORDS + "/" + ZONE],
                     GET[:9] + [method, RECORDS + "/" + ZONE],
                     POST + ["--request", method]]
            # The one `DELETE` of a record by its id is cloudflare_record-remove's, in
            # the DNS command (here the zone's id stands for the record's).
            removal = GET[:9] + ["DELETE", RECORDS + "/" + ZONE]
            for cmd in forms:
                with self.subTest(cmd=cmd):
                    self.assertEqual(common.always_refused(cmd), "curl " + method.upper())
                    for skill in SKILLS:
                        for plugin in EVERY_COMMAND:
                            if (cmd, skill, plugin) == (removal, RECORD_REMOVE, DNS):
                                self.assertIsNone(record_refusal(cmd, plugin=plugin,
                                                                 skill=skill))
                                continue
                            self.assertIsNotNone(
                                record_refusal(cmd, plugin=plugin, skill=skill), skill)
                    for plugin in EVERY_COMMAND:
                        self.assertIsNotNone(common.read_refusal(cmd, plugin))
        self.assertEqual(common.CURL_REFUSED_METHODS, ("PUT", "PATCH", "DELETE"))
        self.assertIsNone(common.always_refused(POST))
        self.assertIsNone(common.always_refused(GET))

    def test_a_refused_method_is_refused_whatever_a_shape_says(self):
        delete = POST[:9] + ["DELETE", RECORDS + "/" + ZONE]
        common.WRITE_SHAPES["demo_record-remove"] = [tuple(delete[1:])]
        common.WRITE_TOOLS["demo_record-remove"] = "curl"
        try:
            self.assertEqual(record_refusal(delete, skill="demo_record-remove"), "curl DELETE")
        finally:
            del common.WRITE_SHAPES["demo_record-remove"]
            del common.WRITE_TOOLS["demo_record-remove"]

    def test_the_url_is_matched_in_full(self):
        for url in (RECORDS + "?name=" + HOST, RECORDS + "/", RECORDS + "/" + ZONE,
                    RECORDS + "/batch", RECORDS + "/import", RECORDS + "#x", RECORDS + " x",
                    RECORDS + "\n", RECORDS.replace("https", "http"),
                    RECORDS.replace(ZONE, ZONE[:-1]), RECORDS.replace(ZONE, ZONE + "0"),
                    RECORDS.replace(ZONE, ZONE.upper()), RECORDS.replace(ZONE, "z" * 32),
                    RECORDS.replace("/zones/", "/accounts/"),
                    RECORDS.replace("api.cloudflare.com", "example.dev"),
                    RECORDS.replace("dns_records", "purge_cache"),
                    "%s/zones" % API, "%s/zones/%s" % (API, ZONE), ""):
            with self.subTest(url=url):
                self.assertIsNotNone(record_refusal(post(url=url)))

    def test_the_arguments_exactly(self):
        refused = [
            POST[1:], POST + ["x"], POST + [RECORDS], POST[:-1], POST[:-2] + [POST[-1]],
            ["curl"] + POST[2:],                                    # no --disable
            POST[:5] + ["--config", "/tmp/x"] + POST[7:],
            POST[:7] + POST[9:],                                    # no --request
            POST[:10] + POST[12:],                                  # no header
            POST[:11] + ["Content-Type: text/plain"] + POST[12:],
            POST[:11] + ["Authorization: Bearer x"] + POST[12:],
            POST[:12] + ["--data-binary"] + POST[13:],
            POST[:12] + ["--data-raw"] + POST[13:],
            POST[:12] + ["--data-urlencode"] + POST[13:],
            POST[:12] + ["--json"] + POST[13:],
            POST[:12] + ["--form"] + POST[13:],
            POST[:12] + ["--upload-file"] + POST[13:],
            POST[:-1] + ["--output", "x", RECORDS],
            POST[:-1] + ["--header", "X: y", RECORDS],
            POST[:-1] + ["--data", BODY, RECORDS],
            POST[:-1] + ["--next", RECORDS],
            ["curl", "--verbose"] + POST[1:],
            POST[:-2] + [RECORDS, BODY],
        ]
        for cmd in refused:
            with self.subTest(cmd=cmd):
                self.assertIsNotNone(record_refusal(cmd))

    def test_the_other_writes_are_not_its(self):
        for cmd in (CREATE, DESCRIBE, LIST, GET,
                    ["gh", "variable", "set", "A", "--repo", "o/r", "--body", "v"],
                    ["gcloud", "secrets", "create", "cloudflare-dns", "--project=" + P]):
            self.assertIsNotNone(record_refusal(cmd), cmd)
            self.assertIsNotNone(record_refusal(cmd, bearer=None), cmd)


class Writer(object):
    FAMILY, PROVIDER, ACTION = "dns", "cloudflare", "record-add"
    WRITES = True


class TestContextAndRunner(unittest.TestCase):
    """The module's side: ctx.read(GET, bearer=key), ctx.write(POST, bearer=key)."""

    def ctx(self, plugin=DNS, skill=RECORD_ADD, mode="apply"):
        ctx = common.Context(plugin, plugin_root(plugin), skill, Writer, mode, {})
        ctx.calls = []

        def execute(argv, timeout=None, **kw):
            ctx.calls.append((list(argv), kw))
            return common.Completed(0, '{"success":true,"key":"%s"}' % KEY, "")
        ctx.execute = execute
        return ctx

    def test_apply_writes_and_plan_does_not(self):
        k = key()
        ctx = self.ctx()
        self.assertEqual(ctx.read(GET, bearer=k).code, 0)
        done = ctx.write(POST, bearer=k)
        self.assertEqual(done.out, '{"success":true,"key":"<key>"}')
        self.assertEqual(ctx.calls, [(GET, {"bearer": k}), (POST, {"bearer": k})])
        self.assertEqual(ctx.writes_run, [common.show_command(POST)])
        self.assertNotIn(KEY, ctx.writes_run[0])
        plan = self.ctx(mode="plan")
        with self.assertRaises(common.WriteRefused):
            plan.write(POST, bearer=k)
        with self.assertRaises(common.ReadRefused):
            plan.run(POST, bearer=k)
        self.assertEqual(plan.read(GET, bearer=k).code, 0)
        self.assertEqual(plan.calls, [(GET, {"bearer": k})])

    def test_a_refusal_runs_nothing(self):
        k = key()
        ctx = self.ctx()
        for call in (lambda: ctx.write(POST), lambda: ctx.write(post(body(proxied=True)), bearer=k),
                     lambda: ctx.write(POST[:9] + ["DELETE", RECORDS + "/" + ZONE], bearer=k),
                     lambda: ctx.write(GET, bearer=k), lambda: ctx.write(CREATE)):
            with self.assertRaises(common.WriteRefused) as e:
                call()
            self.assertNotIn(KEY, str(e.exception) + repr(e.exception))
        for plugin, skill in ((DNS, "cloudflare_record-describe"), (DNS, "cloudflare_zone-describe"),
                              (CLOUD, RECORD_ADD), ("aleogr", RECORD_ADD), (CLOUD, ADDRESS_SETUP)):
            other = self.ctx(plugin, skill)
            with self.assertRaises(common.WriteRefused):
                other.write(POST, bearer=k)
            self.assertEqual(other.calls, [])
        self.assertEqual((ctx.calls, ctx.writes_run), ([], []))

    def test_the_zone_id_may_be_a_hidden_argument(self):
        # A module that keeps the zone's id out of its `+` lines passes the URL hidden:
        # the allowlist looks at the value, the line shows the placeholder.
        k = key()
        ctx = self.ctx()
        shown = "%s/zones/<zone>/dns_records" % API
        get = GET[:-1] + [common.Hidden(GET[-1], shown + "?name=" + HOST)]
        write = POST[:-1] + [common.Hidden(RECORDS, shown)]
        ctx.read(get, bearer=k)
        ctx.write(write, bearer=k)
        self.assertNotIn(ZONE, ctx.writes_run[0])
        self.assertIn(shown, ctx.writes_run[0])
        self.assertNotIn(ZONE, common.show_command(get))


# ---------------------------------------------------------------------------
# Cloud Run's domain mappings


class TestMappingReads(unittest.TestCase):
    def test_the_two_reads_are_every_commands(self):
        for plugin in EVERY_COMMAND:
            for cmd in (DESCRIBE, LIST):
                self.assertIsNone(common.read_refusal(cmd, plugin), (plugin, cmd))
                self.assertIsNone(common.read_use_refusal(cmd, plugin), (plugin, cmd))
        for host in GOOD_HOSTS:
            self.assertIsNone(common.read_refusal(
                DESCRIBE[:5] + ["--domain=" + host] + DESCRIBE[6:]))

    def test_the_arguments_exactly(self):
        self.assertEqual(" ".join(DESCRIBE),
                         "gcloud beta run domain-mappings describe --domain=demo-dev.example.dev "
                         "--region=us-central1 --project=aleogr-dev-demo-ab12 --format=json")
        self.assertEqual(" ".join(LIST),
                         "gcloud beta run domain-mappings list --region=us-central1 "
                         "--project=aleogr-dev-demo-ab12 --format=json")
        refused = [
            DESCRIBE[:-1], DESCRIBE + ["--quiet"], DESCRIBE + ["--format=json"],
            DESCRIBE[:-1] + ["--format=yaml(status.conditions)"],
            DESCRIBE[:-1] + ["--format=value(status.url)"],
            DESCRIBE[:5] + [DESCRIBE[8], DESCRIBE[5], DESCRIBE[6], DESCRIBE[7]],  # format first
            DESCRIBE[:5] + [DESCRIBE[6], DESCRIBE[5]] + DESCRIBE[7:],             # region first
            DESCRIBE[:5] + [DESCRIBE[5], DESCRIBE[7], DESCRIBE[6], DESCRIBE[8]],  # project first
            DESCRIBE[:5] + ["--domain", HOST] + DESCRIBE[6:],
            DESCRIBE[:5] + [HOST] + DESCRIBE[6:],
            DESCRIBE[:5] + DESCRIBE[6:],
            DESCRIBE[:6] + DESCRIBE[7:],
            DESCRIBE[:7] + DESCRIBE[8:],
            DESCRIBE[:6] + ["--region=US"] + DESCRIBE[7:],
            DESCRIBE[:7] + ["--project=x"] + DESCRIBE[8:],
            DESCRIBE[:6] + ["--platform=gke"] + DESCRIBE[6:],
            DESCRIBE[:1] + DESCRIBE[2:],                      # without beta
            ["gcloud", "alpha"] + DESCRIBE[2:],
            DESCRIBE[:2] + ["beta"] + DESCRIBE[2:],
            LIST[:-1], LIST + ["--limit=1"], LIST + ["--filter=x"],
            LIST[:-1] + ["--format=value(metadata.name)"],
            LIST[:5] + [LIST[6], LIST[5], LIST[7]],
            LIST[:5] + [LIST[7], LIST[5], LIST[6]],
            LIST[:5] + LIST[6:], LIST[:6] + LIST[7:],
            LIST[:1] + LIST[2:], ["gcloud", "alpha"] + LIST[2:],
            LIST[:5] + ["--domain=" + HOST] + LIST[5:],
            DESCRIBE + ["--impersonate-service-account=a@%s.iam.gserviceaccount.com" % P],
            LIST + ["--account=x@example.com"],
        ] + [DESCRIBE[:5] + ["--domain=" + h] + DESCRIBE[6:] for h in BAD_HOSTS]
        for cmd in refused:
            with self.subTest(cmd=cmd):
                self.assertIsNotNone(common.read_refusal(cmd))
                self.assertIsNotNone(common.read_refusal(cmd, CLOUD))

    def test_a_read_is_never_a_write(self):
        for skill in SKILLS:
            for cmd in (DESCRIBE, LIST):
                self.assertIsNotNone(common.write_refusal(skill, cmd), (skill, cmd))

    def test_no_other_read_of_mappings(self):
        for verb in ("get-iam-policy", "export", "wait", "ssl-certificates"):
            cmd = DESCRIBE[:4] + [verb] + DESCRIBE[5:]
            self.assertIsNotNone(common.read_refusal(cmd), cmd)


class TestMappingCreate(unittest.TestCase):
    def test_the_golden_command(self):
        self.assertEqual(" ".join(CREATE),
                         "gcloud beta run domain-mappings create --service=demo-web "
                         "--domain=demo-dev.example.dev --region=us-central1 "
                         "--project=aleogr-dev-demo-ab12")
        self.assertIsNone(common.write_refusal(ADDRESS_SETUP, CREATE))
        self.assertIsNone(common.write_refusal(ADDRESS_SETUP, CREATE, plugin=CLOUD))
        self.assertIsNone(common.always_refused(CREATE))
        self.assertEqual(common.WRITE_TOOLS[ADDRESS_SETUP], "gcloud")
        self.assertEqual(len(common.WRITE_SHAPES[ADDRESS_SETUP]), 1)

    def test_only_the_skill(self):
        for skill in SKILLS:
            if skill == ADDRESS_SETUP:
                continue
            with self.subTest(skill=skill):
                self.assertIsNotNone(common.write_refusal(skill, CREATE))
                self.assertIsNotNone(common.write_refusal(skill, CREATE, plugin=CLOUD))

    def test_it_is_not_a_read_and_takes_no_input(self):
        for plugin in EVERY_COMMAND:
            self.assertIsNotNone(common.read_refusal(CREATE, plugin))
        self.assertEqual(common.write_refusal(ADDRESS_SETUP, CREATE, bearer=key()),
                         "a standard input for gcloud")

    def test_the_arguments_exactly(self):
        refused = [
            CREATE[:-1], CREATE + ["--quiet"], CREATE + ["--async"],
            CREATE + ["--force-override"], CREATE[:5] + ["--force-override"] + CREATE[5:],
            CREATE + ["--no-force-override"], CREATE + ["--force-override=true"],
            CREATE + ["--platform=gke"], CREATE + ["--format=json"],
            CREATE[:5] + [CREATE[6], CREATE[5]] + CREATE[7:],       # the domain first
            CREATE[:5] + [CREATE[5], CREATE[6], CREATE[8], CREATE[7]],  # the project first
            CREATE[:5] + CREATE[6:], CREATE[:6] + CREATE[7:], CREATE[:7] + CREATE[8:],
            CREATE[:5] + ["--service", "demo-web"] + CREATE[6:],
            CREATE[:5] + ["--service=Demo"] + CREATE[6:],
            CREATE[:5] + ["--service=a"] + CREATE[6:],
            CREATE[:5] + ["--service=demo-web,demo-api"] + CREATE[6:],
            CREATE[:7] + ["--region=global region"] + CREATE[8:],
            CREATE[:8] + ["--project=x"],
            CREATE[:1] + CREATE[2:],                               # without beta
            ["gcloud", "alpha"] + CREATE[2:],
            CREATE[:4] + ["update"] + CREATE[5:],
            CREATE[:4] + ["delete"] + CREATE[5:],
            CREATE[:4] + ["replace"] + CREATE[5:],
            CREATE + ["--account=x@example.com"],
        ] + [CREATE[:6] + ["--domain=" + h] + CREATE[7:] for h in BAD_HOSTS]
        for cmd in refused:
            with self.subTest(cmd=cmd):
                self.assertIsNotNone(common.write_refusal(ADDRESS_SETUP, cmd))

    @staticmethod
    def create(project_id, host, service):
        return ["gcloud", "beta", "run", "domain-mappings", "create", "--service=" + service,
                "--domain=" + host, "--region=us-central1", "--project=" + project_id]

    def test_the_service_and_the_host_are_of_the_project_of_the_gcp_project(self):
        """Finding 2 of the final review of stage 5a-2. The project is read from
        `--project` (`aleogr-<environment>-<project>-<random>`: one way to read it), and
        the service and the host's first label both begin with `<project>-`."""
        allowed = (
            ("aleogr-dev-demo-ab12", "demo-dev.example.dev", "demo-web"),
            ("aleogr-dev-demo-ab12", "demo-web-dev.example.dev", "demo-web"),
            ("aleogr-hom-demo-0a1b", "demo-hom.example.dev", "demo-api"),
            ("aleogr-dev-a-ab12", "a-dev.example.dev", "a-webby"),
            ("aleogr-dev-a-b-ab12", "a-b-dev.example.dev", "a-b-web"),
            ("aleogr-dev-a-b-ab12", "a-b-web-dev.example.dev", "a-b-web"),
            # Not the guard's to know: a name of `a` that `a-b` would derive too, and
            # the domain with its depth (the skill's validation holds the domain).
            ("aleogr-dev-a-ab12", "a-b-dev.example.dev", "a-b-web"),
            ("aleogr-dev-demo-ab12", "demo-dev.sub.example.dev", "demo-web"),
            ("aleogr-dev-demo-ab12", "demo-dev.example.net", "demo-web"),
        )
        for case in allowed:
            with self.subTest(allowed=case):
                self.assertIsNone(common.write_refusal(ADDRESS_SETUP, self.create(*case)))
        refused = (
            # The project `a-b` never takes a name of the project `a`, nor its service.
            ("aleogr-dev-a-b-ab12", "a-dev.example.dev", "a-b-web"),
            ("aleogr-dev-a-b-ab12", "a-web-dev.example.dev", "a-b-web"),
            ("aleogr-dev-a-b-ab12", "a-b-dev.example.dev", "a-webby"),
            ("aleogr-dev-a-b-ab12", "a-bc-dev.example.dev", "a-b-web"),
            # Another project's name or service.
            ("aleogr-dev-demo-ab12", "other-dev.example.dev", "demo-web"),
            ("aleogr-dev-demo-ab12", "other-dev.example.net", "demo-web"),
            ("aleogr-dev-demo-ab12", "demos-dev.example.dev", "demo-web"),
            ("aleogr-dev-demo-ab12", "demo.example.dev", "demo-web"),
            ("aleogr-dev-demo-ab12", "demo-dev.example.dev", "other-web"),
            ("aleogr-dev-demo-ab12", "demo-dev.example.dev", "demoxx-web"),
            ("aleogr-dev-demo-ab12", "other-dev.example.dev", "other-web"),
            # A GCP project that is not a project's environment names no project.
            ("demo-project-1", "demo-dev.example.dev", "demo-web"),
            ("aleogr-shared-ab12", "shared-dev.example.dev", "shared-web"),
            ("aleogr-dev-demo-ab123", "demo-dev.example.dev", "demo-web"),
            ("aleogr-qa-demo-ab12", "demo-dev.example.dev", "demo-web"),
            ("aleogr-dev-" + "d" * 15 + "-ab12", "d" * 15 + "-dev.example.dev",
             "d" * 15 + "-web"),
        )
        for case in refused:
            with self.subTest(refused=case):
                self.assertIsNotNone(common.write_refusal(ADDRESS_SETUP, self.create(*case)))
                self.assertIsNotNone(common._address_check(self.create(*case)[1:]))

    def test_the_project_is_read_from_the_gcp_project_in_one_way_only(self):
        for project_id, project in (("aleogr-dev-a-ab12", "a"), ("aleogr-dev-a-b-ab12", "a-b"),
                                    ("aleogr-prd-a-b-c-d-0000", "a-b-c-d"),
                                    ("aleogr-dev-dev-dev1", "dev"),
                                    ("aleogr-dev-ab12-ab12", "ab12")):
            m = re.fullmatch(common._ENVIRONMENT_PROJECT_ID, project_id)
            self.assertEqual(m.group(1), project, project_id)
        for project_id in ("aleogr-dev-a-", "aleogr-dev--ab12", "aleogr-dev-a--ab12",
                           "aleogr-dev-1a-ab12", "aleogr-dev-a-ab12\n", "xaleogr-dev-a-ab12"):
            self.assertIsNone(re.fullmatch(common._ENVIRONMENT_PROJECT_ID, project_id))

    def test_the_other_writes_are_not_its(self):
        for cmd in (POST, GET, ["gcloud", "run", "services", "update", "demo-web",
                                "--update-env-vars=^##^A=b", "--region=us-central1",
                                "--project=" + P, "--quiet"],
                    ["gcloud", "secrets", "create", "cloudflare-dns", "--project=" + P]):
            self.assertIsNotNone(common.write_refusal(ADDRESS_SETUP, cmd), cmd)


def mapping(*more):
    return ["gcloud", "beta", "run", "domain-mappings"] + list(more)


# No skill may ever run these, whatever an entry of WRITE_SHAPES or READS says.
MAPPINGS_NEVER = [
    mapping("delete", "--domain=" + HOST, "--region=us-central1", "--project=" + P),
    mapping("delete", "--domain=" + HOST, "--region=us-central1", "--project=" + P, "--quiet"),
    mapping("delete", HOST),
    mapping("update", "--domain=" + HOST, "--service=demo-api", "--region=us-central1",
            "--project=" + P),
    mapping("update", HOST),
    mapping("replace", HOST), mapping("add-iam-policy-binding", HOST), mapping("wait", HOST),
    mapping(), mapping("--help"),
    CREATE + ["--force-override"],
    CREATE[:5] + ["--force-override"] + CREATE[5:],
    CREATE + ["--force-override=true"], CREATE + ["--no-force-override"],
    DESCRIBE + ["--force-override"],
    ["gcloud", "run", "domain-mappings", "delete", "--domain=" + HOST],
    ["gcloud", "alpha", "run", "domain-mappings", "delete", "--domain=" + HOST],
    ["gcloud", "run", "domain-mappings", "update", "--domain=" + HOST],
    ["gcloud", "run", "domain-mappings", "create", "--service=demo-web", "--domain=" + HOST,
     "--force-override"],
    ["gcloud", "app", "domain-mappings", "delete", HOST],
    ["gcloud", "app", "domain-mappings", "update", HOST, "--certificate-management=manual"],
]


class TestMappingsNeverChangedOrRemoved(unittest.TestCase):
    def test_refused_for_every_skill_and_as_a_read(self):
        for cmd in MAPPINGS_NEVER:
            with self.subTest(cmd=" ".join(cmd)):
                self.assertIsNotNone(common.always_refused(cmd))
                self.assertIsNotNone(common._gcloud_refused(cmd[1:]))
                for plugin in EVERY_COMMAND:
                    self.assertIsNotNone(common.read_refusal(cmd, plugin))
                for skill in SKILLS:
                    if (cmd, skill) == (MAPPINGS_NEVER[1], ADDRESS_REMOVE):
                        # The one delete, of gcp_address-remove only (test_writes.py).
                        self.assertIsNone(common.write_refusal(skill, cmd))
                        continue
                    self.assertIsNotNone(common.write_refusal(skill, cmd), skill)
                    self.assertIsNotNone(common.write_refusal(skill, cmd, plugin=CLOUD), skill)

    def test_the_reasons(self):
        self.assertEqual(common.always_refused(MAPPINGS_NEVER[0]), "gcloud ... delete")
        self.assertEqual(common.always_refused(MAPPINGS_NEVER[3]),
                         "gcloud domain-mappings other than describe, list and create")
        self.assertEqual(common.always_refused(CREATE + ["--force-override"]),
                         "gcloud --force-override")

    def test_refused_whatever_a_shape_says(self):
        for cmd in (MAPPINGS_NEVER[0], MAPPINGS_NEVER[3], CREATE + ["--force-override"]):
            common.WRITE_SHAPES["gcp_demo"] = [tuple(cmd[1:])]
            common.WRITE_TOOLS["gcp_demo"] = "gcloud"
            common.READS["gcloud"].append(tuple(cmd[1:5]))
            try:
                self.assertIsNotNone(common.write_refusal("gcp_demo", cmd))
                self.assertIsNotNone(common.read_refusal(cmd))
            finally:
                del common.WRITE_SHAPES["gcp_demo"]
                del common.WRITE_TOOLS["gcp_demo"]
                common.READS["gcloud"].pop()

    def test_the_three_verbs_are_not_refused_always(self):
        for cmd in (DESCRIBE, LIST, CREATE):
            self.assertIsNone(common.always_refused(cmd))


# ---------------------------------------------------------------------------
# `gcloud beta` opens nothing


# Each is refused without a release track; the same reason must come with one.
FORBIDDEN = [
    "run services delete demo-web --region=us-central1 --project=" + P,
    "run services delete demo-web --region=us-central1 --project=" + P + " --quiet",
    "projects delete " + P,
    "run services add-iam-policy-binding demo-web --member=allUsers --role=roles/run.invoker "
    "--region=us-central1 --project=" + P,
    "run services add-iam-policy-binding demo-web --member=allAuthenticatedUsers "
    "--role=roles/run.invoker",
    "run services add-iam-policy-binding demo-web --member allUsers --role roles/run.invoker",
    "projects add-iam-policy-binding " + P + " --member=user:a@example.com --role=roles/owner",
    "projects set-iam-policy " + P + " policy.json",
    "run services set-iam-policy demo-web policy.json",
    "run services remove-iam-policy-binding demo-web --member=user:a@example.com "
    "--role=roles/run.invoker",
    "run deploy demo-web --image=x --allow-unauthenticated",
    "run services update demo-web --allow-unauthenticated",
    "sql instances delete aleogr-shared",
    "sql users set-password postgres --instance=aleogr-shared --password=x",
    "sql users create u --instance=aleogr-shared --password=x",
    "secrets delete cloudflare-dns --project=" + P,
    "secrets versions access latest --secret=cloudflare-dns --project=" + P,
    "auth print-access-token",
    "auth login",
    "auth application-default print-access-token",
    "config set project " + P,
    "config set account x@example.com",
    "iam service-accounts keys create key.json --iam-account=a@" + P + ".iam.gserviceaccount.com",
    "iam service-accounts keys list --iam-account=a@" + P + ".iam.gserviceaccount.com",
    "iam service-accounts delete a@" + P + ".iam.gserviceaccount.com",
    "iam workload-identity-pools providers keys delete k --provider=github",
    "artifacts repositories delete demo --location=us-central1",
    "projects describe " + P + " --impersonate-service-account=a@" + P
    + ".iam.gserviceaccount.com",
    "projects describe " + P + " --billing-project=" + P,
    "run domain-mappings delete --domain=" + HOST,
    "run domain-mappings update --domain=" + HOST,
    "scheduler jobs delete aleogr-shared-stop-weeknight",
    "billing budgets delete 123",
]
TRACKS = ("beta", "alpha", "preview")


class TestBetaOpensNothing(unittest.TestCase):
    def test_the_examples_of_the_brief(self):
        self.assertEqual(common.always_refused(
            ["gcloud", "beta", "run", "services", "delete", "demo-web"]), "gcloud ... delete")
        self.assertEqual(common.always_refused(
            ["gcloud", "beta", "projects", "delete", P]), "gcloud ... delete")
        self.assertEqual(common.always_refused(
            ["gcloud", "beta", "run", "services", "add-iam-policy-binding", "demo-web",
             "--member=allUsers", "--role=roles/run.invoker"]),
            "gcloud with the member allUsers")

    def test_every_forbidden_command_with_a_track_before_it(self):
        for text in FORBIDDEN:
            plain = ["gcloud"] + text.split(" ")
            reason = common.always_refused(plain)
            self.assertIsNotNone(reason, text)
            self.assertIsNotNone(common.read_refusal(plain), text)
            for words in [(t,) for t in TRACKS] + [("beta", "beta"), ("alpha", "beta")]:
                cmd = ["gcloud"] + list(words) + text.split(" ")
                with self.subTest(cmd=" ".join(cmd)):
                    self.assertEqual(common.always_refused(cmd), reason)
                    for plugin in EVERY_COMMAND:
                        self.assertIsNotNone(common.read_refusal(cmd, plugin))
                        self.assertIsNotNone(common.read_use_refusal(cmd, plugin))
                    for skill in SKILLS:
                        self.assertIsNotNone(common.write_refusal(skill, cmd), skill)

    def test_a_rule_on_the_first_words_looks_past_the_track(self):
        g = common._gcloud_refused
        self.assertEqual(g(["beta", "auth", "print-access-token"]),
                         "gcloud auth other than list")
        self.assertEqual(g(["beta", "config", "set", "project", "x"]),
                         "gcloud config other than get-value")
        self.assertEqual(g(["alpha", "iam", "service-accounts", "keys", "list"]),
                         "gcloud iam service-accounts keys")
        # `delete` as the fifth word of the command is the sixth with a track before it.
        deep = ["iam", "workload-identity-pools", "providers", "keys", "delete", "k"]
        self.assertEqual(g(deep), "gcloud ... delete")
        self.assertEqual(g(["beta"] + deep), "gcloud ... delete")
        self.assertEqual(g(["beta", "projects", "describe", P, "--billing-project=" + P]),
                         "gcloud --billing-project here")
        self.assertEqual(common.GCLOUD_TRACKS, TRACKS)

    def test_a_track_makes_no_read_of_the_shared_table(self):
        # Only the two reads of the mappings are written with `beta`: a read of the
        # table is not that read with a track before it.
        for text in ("projects list", "run services describe demo-web", "auth list",
                     "config get-value account", "secrets describe cloudflare-dns --project="
                     + P + " --format=json", "--version"):
            plain = ["gcloud"] + text.split(" ")
            self.assertIsNone(common.read_refusal(plain), text)
            for track in TRACKS:
                self.assertIsNotNone(common.read_refusal(["gcloud", track] + text.split(" ")),
                                     text)
        beta = [s for s in common.READS["gcloud"] if s[0] in TRACKS]
        self.assertEqual([s[:4] for s in beta],
                         [("beta", "run", "domain-mappings", "describe"),
                          ("beta", "run", "domain-mappings", "list")])

    def test_no_write_shape_but_the_create_starts_with_a_track(self):
        # And, since stage 6.1a, the one delete of gcp_address-remove.
        found = []
        for skill, shapes in common.WRITE_SHAPES.items():
            for shape in shapes:
                items = shape.items if isinstance(shape, common._Shape) else shape
                if items and items[0] in TRACKS:
                    found.append((skill, tuple(items[:4])))
        self.assertEqual(found, [(ADDRESS_SETUP, ("beta", "run", "domain-mappings", "create")),
                                 (ADDRESS_REMOVE, ("beta", "run", "domain-mappings", "delete"))])

    def test_what_was_allowed_stays_allowed(self):
        for text in ("projects describe " + P + " --format=json",
                     "run services describe demo-web --region=us-central1 --project=" + P,
                     "auth list", "config get-value account",
                     "iap settings get --organization=111111111111 --billing-project=" + P):
            self.assertIsNone(common.read_refusal(["gcloud"] + text.split(" ")), text)
        close = ["gcloud", "run", "services", "remove-iam-policy-binding", "demo-web",
                 "--member=allUsers", "--role=roles/run.invoker"]
        self.assertIsNone(common.always_refused(close))
        # A resource may be named after a track: only the word before the command is one.
        self.assertIsNone(common.read_refusal(["gcloud", "projects", "describe", "beta"]))
        self.assertIsNone(common.always_refused(["gcloud", "projects", "describe", "beta"]))


# ---------------------------------------------------------------------------
# The fake curl of the scenarios and a POST


POST_PREFIX = ("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_POST"
               "_--header_Content-Type:_application_json_--data_")
OTHER_HOST = "demo-web-dev.example.dev"
OTHER = post(common.record_body(OTHER_HOST, "demo"))


class TestFakeCurlPost(unittest.TestCase):
    """tests/bin/curl answers a POST by response files as it answers a GET: the key is
    `curl_` + the arguments with spaces and `/` written `_` (the body is an argument, so
    it is part of the key, before the URL), and a file answers when its name, less its
    extension, is a prefix of the key; the longest wins. The log line is the command as
    it ran: its method, its body, its URL, then ` <<< ` and its standard input."""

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

    def test_the_log_line_shows_the_method_the_body_and_the_url(self):
        self.assertEqual(self.call(POST, STDIN.encode()), (0, ""))
        line, = self.logged()
        self.assertEqual(line, " ".join(POST) + ' <<< header = "Authorization: Bearer %s"' % KEY)
        self.assertEqual(
            line,
            "curl --disable --silent --show-error --max-time 30 --config - --request POST "
            "--header Content-Type: application/json --data " + BODY + " " + RECORDS
            + ' <<< header = "Authorization: Bearer fixture-key-000000000000000000000000"')
        self.assertIn("--request POST", line)
        self.assertIn('"name":"demo-dev.example.dev"', line)
        self.assertIn("/zones/%s/dns_records " % ZONE, line)

    def test_a_post_is_answered_by_a_response_file(self):
        self.respond("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_"
                     "POST.txt", '{"success": true, "which": "any post"}\n')
        self.respond("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_"
                     "GET.txt", '{"success": true, "which": "any get"}\n')
        self.assertEqual(self.call(POST, STDIN.encode())[1],
                         '{"success": true, "which": "any post"}\n')
        self.assertEqual(self.call(OTHER, STDIN.encode())[1],
                         '{"success": true, "which": "any post"}\n')
        self.assertEqual(self.call(GET, STDIN.encode())[1],
                         '{"success": true, "which": "any get"}\n')

    def test_one_file_for_each_host(self):
        # The body comes before the URL in the key: a name that goes on into the body, up
        # to the host and its closing quote, answers the POST of that host only.
        self.respond(POST_PREFIX + '{"type":"CNAME","name":"demo-dev.example.dev".txt',
                     "the project's\n")
        self.respond(POST_PREFIX + '{"type":"CNAME","name":"demo-web-dev.example.dev".txt.exit1',
                     "the component's, refused\n")
        self.respond("curl.txt", "any other call\n")
        self.assertEqual(self.call(POST, STDIN.encode()), (0, "the project's\n"))
        self.assertEqual(self.call(OTHER, STDIN.encode()), (1, "the component's, refused\n"))
        self.assertEqual(self.call(GET, STDIN.encode()), (0, "any other call\n"))

    def test_a_read_before_and_after_the_post(self):
        get = ("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_GET_"
               "https:__api.cloudflare.com_client_v4_zones_%s_dns_records?name=" % ZONE)
        any_post = ("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_"
                    "POST")
        # By the number of the read, for each host: numbered files of the host's own read.
        self.respond(get + HOST + ".1.txt", '{"result": []}\n')
        self.respond(get + HOST + ".2.txt", '{"result": [{"name": "demo-dev.example.dev"}]}\n')
        self.respond(any_post + ".1.txt", "first\n")
        self.respond(any_post + ".2.txt.exit1", "second\n")
        self.assertEqual(self.call(GET, STDIN.encode()), (0, '{"result": []}\n'))
        self.assertEqual(self.call(POST, STDIN.encode()), (0, "first\n"))
        self.assertEqual(self.call(OTHER, STDIN.encode()), (1, "second\n"))
        for _ in range(2):
            self.assertEqual(self.call(GET, STDIN.encode()),
                             (0, '{"result": [{"name": "demo-dev.example.dev"}]}\n'))

    def test_a_read_after_any_post(self):
        # `+after+` works with short names only: the whole name of a file is at most 255
        # bytes, and the read's key with its host and a POST's key with its body are more.
        zone = ("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_GET_"
                "https:__api.cloudflare.com_client_v4_zones_0")
        any_post = ("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_"
                    "POST")
        self.respond(zone + ".txt", '{"result": []}\n')
        self.respond(zone + "+after+" + any_post + ".txt", '{"result": ["made"]}\n')
        self.assertLess(len(zone + "+after+" + any_post + ".txt.exit1"), 255)
        self.assertEqual(self.call(GET, STDIN.encode()), (0, '{"result": []}\n'))
        self.assertEqual(self.call(POST, STDIN.encode()), (0, ""))
        self.assertEqual(self.call(GET, STDIN.encode()), (0, '{"result": ["made"]}\n'))

    def test_the_names_fit_a_file_system(self):
        for host in ("demo-dev.example.dev", "p" + "r" * 13 + "-c" + "o" * 19 + "-dev.example.dev"):
            name = POST_PREFIX + '{"type":"CNAME","name":"%s".txt.exit1' % host
            self.assertLess(len(name), 255)
            read = ("curl_--disable_--silent_--show-error_--max-time_30_--config_-_--request_"
                    "GET_https:__api.cloudflare.com_client_v4_zones_%s_dns_records?name=%s"
                    ".10.txt.exit1" % (ZONE, host))
            self.assertLess(len(read), 255)
        # The whole key of a POST, with its URL, is too long for a name: a prefix is used.
        whole = "curl_" + "_".join(POST[1:]).replace("/", "_")
        self.assertGreater(len(whole), 255)

    def test_the_writing_runner_and_the_fake_together(self):
        self.respond("curl.txt", '{"success": true}\n')
        old = dict(os.environ)
        os.environ.update(PATH=TESTS_BIN + os.pathsep + old["PATH"], FAKE_LOG=self.log,
                          FAKE_RESPONSES=self.responses)
        try:
            err = io.StringIO()
            done = common.run_write(RECORD_ADD, POST, stream=err, plugin=DNS, bearer=key())
            read = common.run_read(GET, stream=err, plugin=DNS, bearer=key())
        finally:
            os.environ.clear()
            os.environ.update(old)
        self.assertEqual((tuple(done), tuple(read)),
                         ((0, '{"success": true}\n', ""), (0, '{"success": true}\n', "")))
        self.assertNotIn(KEY, err.getvalue())
        self.assertEqual(err.getvalue().splitlines()[0],
                         "+ curl --disable --silent --show-error --max-time 30 --config - "
                         "--request POST --header 'Content-Type: application/json' --data '"
                         + BODY + "' " + RECORDS)
        self.assertEqual(self.logged(), [" ".join(POST) + " <<< " + STDIN[:-1],
                                         " ".join(GET) + " <<< " + STDIN[:-1]])


if __name__ == "__main__":
    unittest.main()

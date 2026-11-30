"""Unit tests of cloudflare_record-list: its one read of the records, argument for
argument, the list it gives (the records whose comment is exactly the project's, with
their name and type, sorted), the filter that is never trusted, the pages it refuses to
guess, and that the key and the zone's id are in no output.

Two kinds of test, with the helpers of test_cloudflare_record_describe.py:

- the rules, with a Context whose two places a command runs are replaced, so no provider
  command runs while ctx.read and ctx.read_secret still check every command against the
  allowlist of this plugin's command;
- the command itself (bin/aleogr-dns-cloudflare, a process), with the fake curl of
  tests/bin and a stand-in gcloud.

The scenarios record-list-* cover the rest, in the direct mode.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill  # noqa: E402
import test_cloudflare_record_describe as base  # noqa: E402

PLUGIN = base.PLUGIN
SKILL = "cloudflare_record-list"
skill = load_skill(PLUGIN, SKILL)
zone_skill = base.zone_skill

KEY, ZONE_ID, PID, RECORD_ID = base.KEY, base.ZONE_ID, base.PID, base.RECORD_ID
H, H2, H3 = base.H, base.H2, base.H3
HT = "acme.demo-dev.example.dev"
ARGS = {"projectId": PID, "secret": "cloudflare-dns", "domain": "example.dev",
        "project": "demo"}
record, zones, REFUSED = base.record, base.zones, base.REFUSED
stored, unread, shown = base.stored, base.unread, base.shown
GET, API = base.GET, base.API

LIST_URL = ("https://api.cloudflare.com/client/v4/zones/0123456789abcdef0123456789abcdef/"
            "dns_records?comment.exact=aleogr:demo&per_page=100")
# The one read of the records, argument for argument: eleven arguments.
GOLDEN_READ = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30",
               "--config", "-", "--request", "GET", LIST_URL]
LIST_SHOWN = ("+ curl --disable --silent --show-error --max-time 30 --config - --request "
              "GET https://api.cloudflare.com/client/v4/zones/<zone>/dns_records"
              "?comment.exact=aleogr:demo&per_page=100")
LIST_FILE = (base.CURL_FILE + "GET_https:__api.cloudflare.com_client_v4_zones_%s_dns_records"
             "?comment.exact=aleogr:demo&per_page=100" % ZONE_ID)
SECRET_WORDS = base.SECRET_WORDS + ("192.0.2", "ghs.googlehosted", "mine", "www.")


def info(total=None, per_page=100, pages=1, **more):
    d = {"page": 1}
    for key, value in (("per_page", per_page), ("total_count", total),
                       ("total_pages", pages)):
        if value is not None:
            d[key] = value
    d.update(more)
    return d


def records(*items, **more):
    """Cloudflare's answer with `items`, and the `result_info` of one page that holds
    them all unless `result_info` is given (None: no such key)."""
    data = {"success": True, "errors": [], "messages": [], "result": list(items),
            "result_info": info(len(items), count=len(items))}
    data.update(more)
    if data["result_info"] is None:
        del data["result_info"]
    return json.dumps(data)


def other(n, **more):
    """A record of the zone that is not the project's."""
    return record("n%d.example.dev" % n, type="A", content="192.0.2.1", comment="mine",
                  **more)


def run_skill(answer, args=ARGS, secret=None, zone=None, mode="plan", read_only=False):
    domain = args.get("domain") or "example.dev"
    a = {"GET %s/zones?name=%s" % (API, domain): zones(domain) if zone is None else zone,
         "GET " + common.records_of_url(ZONE_ID, args.get("project") or "demo"): answer}
    ctx = base.RecordContext(skill, SKILL, args, secret or stored(), a, mode=mode,
                             read_only=read_only)
    return skill.run(dict(args), ctx), ctx


def listed(result):
    got = result.block["outputs"]["records"]
    return None if got is None else [(r["name"], r["type"]) for r in got]


# (the records of an answer, what is listed)
LISTS = (
    ([], []),
    ([record()], [(H, "CNAME")]),
    # Sorted by name, then by type; the answer's order does not matter.
    ([record(H3), record(H, type="TXT"), record(H2), record(H), record(H, type="A"),
      record(HT)],
     [(HT, "CNAME"), (H2, "CNAME"), (H, "A"), (H, "CNAME"), (H, "TXT"), (H3, "CNAME")]),
    # Any type, any content, proxied or not: only the comment decides.
    ([record(type="A", content="192.0.2.1", proxied=True), record(H2, type="AAAA"),
      record(H3, type="HTTPS"), record(HT, type="NS")],
     [(HT, "NS"), (H2, "AAAA"), (H, "A"), (H3, "HTTPS")]),
    # Two records of one name and type are two records.
    ([record(type="A", content="192.0.2.1"), record(type="A", content="192.0.2.2")],
     [(H, "A"), (H, "A")]),
    # A name of the domain that is not this project's by its form is still listed: the
    # comment says whose it is, and the caller compares with the declared hosts.
    ([record("other-dev.example.dev"), record("a.b.c.example.dev")],
     [("a.b.c.example.dev", "CNAME"), ("other-dev.example.dev", "CNAME")]),
)
# Comments that are not exactly `aleogr:demo`: such a record is never listed, whatever
# its name (even one that is no host name at all).
OTHER_COMMENTS = ("aleogr:other", "aleogr:demo2", "aleogr:demo-x", "aleogr:dem", "aleogr:",
                  "aleogr:demo ", " aleogr:demo", "aleogr:demo\n", "Aleogr:demo",
                  "aleogr:Demo", "ALEOGR:DEMO", "aleogr:demo,aleogr:other", "x aleogr:demo",
                  "aleogr: demo", "mine", "", None, ["aleogr:demo"], {"aleogr": "demo"},
                  True, 1, KEY)
# Names that are not a host name under example.dev.
BAD_NAMES = ("demo-dev.example.net", "example.dev", "demo-dev.example.dev.",
             "Demo-dev.example.dev", "*.example.dev", "*.demo-dev.example.dev",
             "_acme-challenge.demo-dev.example.dev", "demo_dev.example.dev",
             "demo-dev.notexample.dev", "demo-dev.example.dev.example.net", "demo-dev",
             "example.dev.demo-dev.example.net", "demo-dev.example.dev\n",
             " demo-dev.example.dev", "", None, 1, ["demo-dev.example.dev"],
             "x" * 64 + ".example.dev", "1demo.example.dev", "xn--dmo.sub.EXAMPLE.dev")
BAD_TYPES = ("cname", "", None, 5, "C NAME", "CNAME ", "CNAME\n", "A,B", "X" * 17, ["A"],
             "<b>")
# Answers that say, or may hide, that there are more records than the page holds.
MORE = (
    ("total_count over per_page", [record()], info(101)),
    ("total_count over the 100 asked for", [record()], info(150, per_page=500)),
    ("total_count over a smaller page", [record()], info(21, per_page=20)),
    ("total_pages over one", [record()], info(None, pages=2)),
    ("total_pages over one, a small count", [record()], info(1, pages=2)),
    ("total_count over the records given", [record()], info(2)),
    ("total_count over an empty page", [], info(1)),
    ("a count that is a text", [record()], info("1")),
    ("a count that is a boolean", [record()], info(True)),
    ("a negative count", [record()], info(-1)),
    ("a count that is a fraction", [record()], info(1.5)),
    ("pages that are a text", [record()], info(1, pages="1")),
    ("a per_page that is a text", [record()], info(1, per_page="100")),
    ("result_info that is a list", [record()], [1]),
    ("result_info that is a text", [record()], "x"),
    ("no result_info and a full page", [record()] + [other(n) for n in range(99)], None),
    ("no result_info and more than a page", [record()] + [other(n) for n in range(150)],
     None),
    ("an empty result_info and a full page", [other(n) for n in range(100)], {}),
    ("no counts and a full page", [other(n) for n in range(100)],
     {"page": 1, "per_page": 100, "count": 100}),
)
# Answers whose page holds every record.
WHOLE = (
    ("the counts of one page", [record()], info(1)),
    ("a full page of exactly 100, counted", [record()] + [other(n) for n in range(99)],
     info(100)),
    ("no result_info, under a page", [record()] + [other(n) for n in range(98)], None),
    ("result_info null, under a page", [record()], "null"),
    ("an empty result_info, under a page", [record()], {}),
    ("no total_pages", [record()], info(1, pages=None)),
    ("no total_count, one page", [record()], info(None, pages=1)),
    ("no page, zero pages", [], info(0, pages=0)),
    ("a smaller page that holds all", [record()], info(1, per_page=20)),
)
NOT_ANSWERS = ("", "   ", "not json", "<html>502</html>", "null", "[]", "true", "1", "{}",
               '{"success": true}', '{"result": []}', '{"success": "true", "result": []}',
               '{"success": 1, "result": []}', '{"success": null, "result": []}',
               '{"success": true, "result": null}', '{"success": true, "result": {}}',
               '{"success": true, "result": ["x"]}', '{"success": true, "result": [null]}',
               '{"success": true, "result": [[]]}',
               json.dumps({"success": True, "result": [record(), "x"]}),
               records(record())[:-1], records() + records())
MARK = "aleogr:demo"


class TestArguments(unittest.TestCase):
    def check_refused(self, args, sentence):
        r, ctx = run_skill(records(record()), args)
        self.assertEqual((r.status, ctx.calls, r.block["outputs"]),
                         ("failed", [], {"key": None, "records": None}))
        self.assertIn(sentence, r.lines[0])
        self.assertEqual(len(r.lines), 1)

    def test_each_argument_is_required(self):
        for name in ("projectId", "secret", "domain", "project"):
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
        for value in ("Demo", "demo-", "-demo", "1demo", "d" * 15, "demo\n", "de mo",
                      "demo&per_page=5", "demo,other", "*", "demo%2A", "aleogr:demo"):
            with self.subTest(project=value):
                self.check_refused(dict(ARGS, project=value), "project is not valid")

    def test_every_valid_project_passes_the_allowlist(self):
        key = common.Hidden(KEY, common.KEY_SHOWN)
        for project in ("d", "demo", "a-b", "a1", "d" * 14, "a" + "-b" * 6 + "c"):
            self.assertIsNone(skill.validate(dict(ARGS, project=project)))
            self.assertIsNone(common.read_use_refusal(
                common._plain(skill.records_read(ZONE_ID, project)), PLUGIN, key), project)


class TestCommands(unittest.TestCase):
    def test_the_reads_argument_for_argument(self):
        r, ctx = run_skill(records(record()))
        self.assertEqual([c[:2] for c in ctx.calls],
                         [("secret", base.SECRET_READ), ("GET", base.ZONE_READ),
                          ("GET", GOLDEN_READ)])
        self.assertEqual(len(GOLDEN_READ), 11)
        self.assertEqual(GOLDEN_READ[1:10], list(common.CURL_GET))
        self.assertEqual(common._plain(skill.records_read(ZONE_ID, "demo")), GOLDEN_READ)
        self.assertEqual(LIST_URL, common.records_of_url(ZONE_ID, "demo"))
        self.assertEqual(listed(r), [(H, "CNAME")])

    def test_one_read_of_the_records_whatever_they_are(self):
        for answer in (records(), records(*[record(h) for h in (H, H2, H3, HT)]),
                       records(*[other(n) for n in range(60)])):
            _, ctx = run_skill(answer)
            self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])

    def test_the_key_and_the_zone_s_id_are_in_no_command_shown(self):
        secret = stored()
        _, ctx = run_skill(records(record()), secret=secret)
        self.assertEqual([c[3] for c in ctx.calls],
                         ["gcloud " + base.SECRET_LINE, base.ZONE_SHOWN[2:], LIST_SHOWN[2:]])
        for kind, argv, bearer, line in ctx.calls:
            self.assertNotIn(KEY, " ".join(argv))
            self.assertNotIn(KEY, line)
            self.assertNotIn(ZONE_ID, line)
            if kind != "secret":
                self.assertIs(bearer, secret[1])

    def test_the_records_read_is_of_this_command_only(self):
        key = common.Hidden(KEY, common.KEY_SHOWN)
        self.assertIsNone(common.read_use_refusal(GOLDEN_READ, PLUGIN, key))
        self.assertIsNotNone(common.read_use_refusal(GOLDEN_READ, PLUGIN, None))
        for plugin in ("aleogr", "aleogr-cloud-gcp", None):
            self.assertIsNotNone(common.read_use_refusal(GOLDEN_READ, plugin, key))
        for name in common.WRITE_SHAPES:
            self.assertIsNotNone(common.write_refusal(name, GOLDEN_READ, root=base.ROOT,
                                                      plugin=PLUGIN, bearer=key), name)

    def test_the_module_never_reads_the_key_and_writes_nothing(self):
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        for word in (".value", "ctx.write", "ctx.run(", "print(", "open(", "subprocess",
                     "os.environ", "c.err", "c.text", "POST", "PUT", "PATCH", "DELETE",
                     "CURL_POST", "record_body", "?name="):
            self.assertNotIn(word, code, word)
        self.assertFalse(getattr(skill, "WRITES", False))
        self.assertNotIn(SKILL, common.WRITE_SHAPES)

    def test_mode_apply_and_read_only_change_nothing(self):
        for mode, read_only in (("apply", False), ("plan", True), ("apply", True)):
            r, ctx = run_skill(records(record()), dict(ARGS, mode=mode), mode=mode,
                               read_only=read_only)
            self.assertFalse(ctx.writable)
            self.assertEqual((ctx.methods(), listed(r), r.block["mode"]),
                             (["secret", "GET", "GET"], [(H, "CNAME")], "plan"))


class TestTheKeyAndTheZone(unittest.TestCase):
    """As the sibling skills: the states and sentences of cloudflare_zone-describe, and
    no read of the records."""

    def check(self, r, ctx, status, key, line, calls):
        want = None if status == "failed" else []
        self.assertEqual((r.status, r.block["outputs"], r.lines, ctx.methods()),
                         (status, {"key": key, "records": want}, [line], calls))

    def test_not_stored(self):
        r, ctx = run_skill(records(record()), secret=unread(base.NOT_FOUND))
        self.check(r, ctx, "unchanged", "not stored",
                   zone_skill.NOT_STORED % ("cloudflare-dns", PID), ["secret"])

    def test_the_secret_s_read_failed(self):
        r, ctx = run_skill(records(record()), secret=unread("ERROR: UNAVAILABLE"))
        self.check(r, ctx, "failed", None,
                   zone_skill.SECRET_FAILED % ("cloudflare-dns", PID), ["secret"])

    def test_not_a_token(self):
        r, ctx = run_skill(records(record()), secret=stored("not a token"))
        self.check(r, ctx, "unchanged", "refused",
                   zone_skill.NOT_A_TOKEN % "cloudflare-dns", ["secret"])

    def test_refused_by_cloudflare(self):
        r, ctx = run_skill(records(record()), zone=REFUSED)
        self.check(r, ctx, "unchanged", "refused",
                   zone_skill.KEY_REFUSED % ("example.dev", "cloudflare-dns"),
                   ["secret", "GET"])

    def test_no_zone(self):
        r, ctx = run_skill(records(record()), zone=zones())
        self.check(r, ctx, "unchanged", "refused",
                   zone_skill.NO_ZONE % ("cloudflare-dns", "example.dev"), ["secret", "GET"])

    def test_the_zone_not_reached(self):
        for zone, line in ((common.Completed(6, "", "curl: (6) x"),
                            zone_skill.CURL_FAILED % "example.dev"),
                           ("<html>", zone_skill.ANSWER_FAILED % "example.dev"),
                           (zones("example.dev", "example.dev"),
                            zone_skill.ANSWER_FAILED % "example.dev")):
            r, ctx = run_skill(records(record()), zone=zone)
            self.check(r, ctx, "failed", None, line, ["secret", "GET"])

    def test_a_zone_whose_id_is_not_an_id_is_failed(self):
        for zone_id in ("", "abc", ZONE_ID.upper(), ZONE_ID + "0", ZONE_ID + "/x", None, 5,
                        "../" + ZONE_ID):
            with self.subTest(zone_id=zone_id):
                zone = json.dumps({"success": True, "result": [
                    {"id": zone_id, "name": "example.dev"}]})
                r, ctx = run_skill(records(record()), zone=zone)
                self.check(r, ctx, "failed", None, skill.ZONE_ID_FAILED % "example.dev",
                           ["secret", "GET"])


class TestTheList(unittest.TestCase):
    def test_the_records_with_the_comment_sorted_by_name_then_type(self):
        for items, want in LISTS:
            for order in (items, items[::-1]):
                with self.subTest(want=want):
                    r, _ = run_skill(records(*order))
                    self.assertEqual((r.status, r.block["outputs"]), ("unchanged", {
                        "key": "ready",
                        "records": [{"name": n, "type": t} for n, t in want]}))
                    self.assertEqual(r.lines, [skill.RECORD_LINE % (n, t, MARK)
                                               for n, t in want]
                                     or [skill.NONE_LINE % ("example.dev", MARK)])
                    self.assertEqual((r.block["resources"], r.block["pending"]), ([], []))

    def test_the_sentences(self):
        self.assertEqual(skill.RECORD_LINE % (H, "CNAME", MARK),
                         "demo-dev.example.dev has a DNS record of type CNAME marked "
                         "aleogr:demo.")
        self.assertEqual(skill.NONE_LINE % ("example.dev", MARK),
                         "No DNS record of the zone example.dev is marked aleogr:demo.")

    def test_a_filter_that_cloudflare_ignores(self):
        """The answer holds every record of the zone: only the exact comment is kept."""
        items = ([record(HT), other(1), record("www.example.dev", comment=None),
                  record("example.dev", type="MX", comment="mail"),
                  record("*.example.dev", type="A", comment="aleogr:other"),
                  record("_dmarc.example.dev", type="TXT", comment=""),
                  record(H, type="TXT", content="v=x"), record(H)]
                 + [record("o%d-dev.example.dev" % n, project="other") for n in range(20)])
        r, _ = run_skill(records(*items))
        self.assertEqual((r.status, listed(r)),
                         ("unchanged", [(HT, "CNAME"), (H, "CNAME"), (H, "TXT")]))
        for word in ("www", "o1-dev", "n1.", "_dmarc", "MX", "*", "aleogr:other", "mail"):
            self.assertNotIn(word, shown(r))

    def test_only_the_exact_comment_is_kept(self):
        for comment in OTHER_COMMENTS:
            # A name that is no host name: it must not even be looked at.
            for name in (H2, "*.example.dev", None):
                with self.subTest(comment=comment, name=name):
                    r, _ = run_skill(records(record(H), record(name, comment=comment)))
                    self.assertEqual((r.status, listed(r)), ("unchanged", [(H, "CNAME")]))
        missing = dict((k, v) for k, v in record(H2).items() if k != "comment")
        r, _ = run_skill(records(record(H), missing))
        self.assertEqual(listed(r), [(H, "CNAME")])

    def test_the_comment_is_this_project_s(self):
        items = [record(H), record("other-dev.example.dev", project="other"),
                 record("a-b-dev.example.dev", project="a-b"),
                 record("a-dev.example.dev", project="a")]
        for project, want in (("demo", H), ("other", "other-dev.example.dev"),
                              ("a", "a-dev.example.dev"), ("a-b", "a-b-dev.example.dev")):
            r, ctx = run_skill(records(*items), dict(ARGS, project=project))
            self.assertEqual(listed(r), [(want, "CNAME")])
            self.assertTrue(ctx.calls[-1][1][-1].endswith(
                "?comment.exact=aleogr:%s&per_page=100" % project))

    def test_a_name_that_is_not_a_host_under_the_domain_fails_the_read(self):
        line = skill.RECORDS_NAME % (MARK, "example.dev", "example.dev")
        for name in BAD_NAMES:
            with self.subTest(name=name):
                r, _ = run_skill(records(record(H), record(name), record(H2)))
                self.assertEqual((r.status, r.block["outputs"], r.lines),
                                 ("failed", {"key": "ready", "records": None}, [line]))
                self.assertNotIn(H2, shown(r))
                if isinstance(name, str) and ("net" in name or "*" in name or "_" in name
                                              or "Demo" in name or "xxx" in name):
                    self.assertNotIn(name.strip(), shown(r))

    def test_under_the_domain_is_a_whole_label_boundary(self):
        r, _ = run_skill(records(record("demo-dev.sub.example.dev")),
                         dict(ARGS, domain="sub.example.dev"))
        self.assertEqual(listed(r), [("demo-dev.sub.example.dev", "CNAME")])
        for name in ("demo-dev.example.dev", "demo-dev.xsub.example.dev"):
            r, _ = run_skill(records(record(name)), dict(ARGS, domain="sub.example.dev"))
            self.assertEqual((r.status, listed(r)), ("failed", None))

    def test_a_type_that_is_no_type_s_word_fails_the_read(self):
        line = skill.RECORDS_NAME % (MARK, "example.dev", "example.dev")
        for kind in BAD_TYPES:
            with self.subTest(type=kind):
                r, _ = run_skill(records(record(H2), record(type=kind)))
                self.assertEqual((r.status, listed(r), r.lines), ("failed", None, [line]))
        missing = dict((k, v) for k, v in record().items() if k != "type")
        self.assertEqual(run_skill(records(missing))[0].status, "failed")


class TestThePages(unittest.TestCase):
    def answer(self, items, result_info):
        if result_info == "null":
            return records(*items)[:-1].rsplit(', "result_info"', 1)[0] + \
                ', "result_info": null}'
        return records(*items, result_info=result_info)

    def test_more_records_than_the_page_holds_is_failed(self):
        line = skill.RECORDS_MORE % ("example.dev", 100, MARK)
        self.assertEqual(line, "The zone example.dev has, or may have, more DNS records "
                               "than one read of 100 shows: the records marked aleogr:demo "
                               "cannot all be seen, so none is listed.")
        for name, items, result_info in MORE:
            with self.subTest(case=name):
                r, _ = run_skill(self.answer(items, result_info))
                self.assertEqual((r.status, r.block["outputs"], r.lines),
                                 ("failed", {"key": "ready", "records": None}, [line]))

    def test_a_page_that_holds_every_record_is_listed(self):
        for name, items, result_info in WHOLE:
            with self.subTest(case=name):
                r, _ = run_skill(self.answer(items, result_info))
                want = [(H, "CNAME")] if items else []
                self.assertEqual((r.status, listed(r)), ("unchanged", want))

    def test_the_page_is_judged_before_any_record(self):
        """More records than the page holds: failed as that, even when a record on the
        page has a bad name, and never a shorter list."""
        r, _ = run_skill(records(record("*.example.dev"), result_info=info(300)))
        self.assertEqual(r.lines, [skill.RECORDS_MORE % ("example.dev", 100, MARK)])

    def test_the_page_asked_for_is_the_shared_module_s(self):
        self.assertEqual(common.RECORDS_PER_PAGE, 100)
        self.assertIn("&per_page=100", LIST_URL)


class TestFailedReads(unittest.TestCase):
    def test_a_failed_read_fails_the_run(self):
        for answer, line in (
                [(REFUSED, skill.RECORDS_REFUSED % (MARK, "cloudflare-dns", "example.dev")),
                 (json.dumps({"success": False}),
                  skill.RECORDS_REFUSED % (MARK, "cloudflare-dns", "example.dev")),
                 (json.dumps({"success": False, "result": [record()]}),
                  skill.RECORDS_REFUSED % (MARK, "cloudflare-dns", "example.dev")),
                 (common.Completed(6, "", "curl: (6) Could not resolve host"),
                  skill.RECORDS_CURL_FAILED % MARK),
                 (common.Completed(1, records(record()), ""),
                  skill.RECORDS_CURL_FAILED % MARK),
                 (common.Completed(124, "", ""), skill.RECORDS_CURL_FAILED % MARK)]
                + [(text, skill.RECORDS_ANSWER_FAILED % MARK) for text in NOT_ANSWERS]):
            with self.subTest(answer=answer):
                r, ctx = run_skill(answer)
                self.assertEqual((r.status, r.block["outputs"], r.lines),
                                 ("failed", {"key": "ready", "records": None}, [line]))
                self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])

    def test_the_sentences(self):
        self.assertEqual(skill.RECORDS_REFUSED % (MARK, "cloudflare-dns", "example.dev"),
                         "Cloudflare refused the read of the DNS records marked aleogr:demo "
                         "with the key stored in the secret cloudflare-dns: the token may "
                         "not read the DNS records of the zone example.dev.")
        self.assertEqual(skill.RECORDS_CURL_FAILED % MARK,
                         "Cloudflare could not be reached: the read of the DNS records "
                         "marked aleogr:demo failed before an answer came. Nothing of the "
                         "key was shown.")
        self.assertEqual(skill.RECORDS_ANSWER_FAILED % MARK,
                         "Cloudflare's answer about the DNS records marked aleogr:demo "
                         "could not be understood. Nothing of it is shown.")

    def test_nothing_of_the_answer_is_shown(self):
        extra = {"errors": [{"code": 9109, "message": "Secret message of Cloudflare"}],
                 "messages": ["Secret message"]}
        for answer in (records(record(), other(1), **extra), records(**extra),
                       records(record(type="A", content="192.0.2.1"), **extra),
                       records(record("www.example.net"), **extra),
                       records(record(), result_info=info(9109), **extra),
                       json.dumps(dict(extra, success=False)),
                       "<html>Secret message %s</html>" % ZONE_ID,
                       common.Completed(6, "", "curl: (6) Secret message")):
            with self.subTest(answer=answer):
                r, _ = run_skill(answer)
                for word in SECRET_WORDS + (ZONE_ID,):
                    self.assertNotIn(word, shown(r))

    def test_the_key_echoed_by_an_answer_is_never_shown(self):
        """The real ctx.read writes the key `<key>` in what curl printed, on either
        stream, with any exit; neither is in the answer."""
        for text in (records(record(), messages=[KEY]), records(messages=[KEY]),
                     records(record(), record(H2, comment=KEY)),
                     records(record(), record(KEY)), records(record(type=KEY)),
                     records(record(), record(KEY, comment=KEY)),
                     json.dumps({"success": False, "errors": [{"message": "Bearer " + KEY}]}),
                     "Authorization: Bearer " + KEY, KEY):
            for done in (common.Completed(0, text, ""), common.Completed(0, text, KEY),
                         common.Completed(1, text, text),
                         common.Completed(1, "", 'header = "Authorization: Bearer %s"' % KEY)):
                with self.subTest(text=text, code=done.code):
                    r, _ = run_skill(done, zone=zones("example.dev", messages=[KEY]))
                    for word in (KEY, "fixture-key", common.KEY_SHOWN, "Bearer", ZONE_ID):
                        self.assertNotIn(word, shown(r))

    def test_the_result_block(self):
        for r in (run_skill(records(record()))[0], run_skill(records())[0],
                  run_skill(REFUSED)[0], run_skill("", zone=REFUSED)[0],
                  run_skill("", secret=unread(base.NOT_FOUND))[0],
                  run_skill("", dict(ARGS, project="X"))[0]):
            b = r.block
            self.assertEqual((b["family"], b["provider"], b["action"], b["mode"]),
                             ("dns", "cloudflare", "record-list", "plan"))
            self.assertEqual((list(b["outputs"]), b["resources"], b["pending"], b["cost"]),
                             (["key", "records"], [], [],
                              {"fixed": False, "notes": "read-only"}))
            key, got = b["outputs"]["key"], b["outputs"]["records"]
            self.assertIn(key, ("ready", "not stored", "refused", None))
            # A list of records only when the run did not fail; null whenever it did.
            self.assertEqual(got is None, b["status"] == "failed")
            if key in ("not stored", "refused"):
                self.assertEqual((b["status"], got), ("unchanged", []))
            if key is None:
                self.assertEqual(b["status"], "failed")


SECRET_CALL = base.SECRET_CALL
ZONE_CALL = base.ZONE_CALL
LIST_CALL = (LIST_SHOWN, base.log_line(GOLDEN_READ))
ECHO = base.ECHO


class TestTheCommand(base.CommandCase):
    """bin/aleogr-dns-cloudflare as a process: the key in no stdout, stderr or --json,
    when curl echoes its input and when it fails."""

    SKILL = SKILL
    CASES = (
        # name, the fake's files, gcloud, key, status, the records listed, the curl reads
        ("listed", {LIST_FILE: records(record(H2), record())}, None, "ready", "unchanged",
         [(H2, "CNAME"), (H, "CNAME")], 2),
        ("none", {LIST_FILE: records()}, None, "ready", "unchanged", [], 2),
        ("the filter ignored, another type kept",
         {LIST_FILE: records(other(1), record(type="TXT", content="v=x"), record(),
                             record(H2, project="other"))}, None, "ready", "unchanged",
         [(H, "CNAME"), (H, "TXT")], 2),
        ("every answer echoes the key",
         {base.ZONE_FILE: zones("example.dev", messages=[KEY]),
          LIST_FILE: records(record(note=KEY), messages=["Bearer " + KEY])}, None, "ready",
         "unchanged", [(H, "CNAME")], 2),
        ("a record whose comment is the key is left out",
         {LIST_FILE: records(record(), record(H2, comment=KEY))}, None, "ready",
         "unchanged", [(H, "CNAME")], 2),
        ("a record of the project whose name is the key",
         {LIST_FILE: records(record(), record(KEY))}, None, "ready", "failed", None, 2),
        ("a record of the project whose type is the key",
         {LIST_FILE: records(record(type=KEY))}, None, "ready", "failed", None, 2),
        ("the records' read refused, the key echoed",
         {LIST_FILE: json.dumps({"success": False,
                                 "errors": [{"message": "Bearer " + KEY}]})}, None, "ready",
         "failed", None, 2),
        ("not json, the key echoed",
         {LIST_FILE: "<html>Authorization: Bearer %s</html>" % KEY}, None, "ready",
         "failed", None, 2),
        ("more records than the page, the key echoed",
         {LIST_FILE: records(record(), result_info=info(500), messages=[KEY])}, None,
         "ready", "failed", None, 2),
        ("curl fails on the records, the key echoed", {LIST_FILE + "!": ECHO}, None,
         "ready", "failed", None, 2),
        ("curl fails on the zone, the key echoed",
         {base.ZONE_FILE: None, base.ZONE_FILE + "!": ECHO, LIST_FILE: records()}, None,
         None, "failed", None, 1),
        ("the key refused, echoed",
         {base.ZONE_FILE: json.dumps({"success": False, "errors": [{"message": KEY}]}),
          LIST_FILE: records(record())}, None, "refused", "unchanged", [], 1),
        ("no zone", {base.ZONE_FILE: zones(), LIST_FILE: records(record())}, None,
         "refused", "unchanged", [], 1),
        ("not a token", {LIST_FILE: records(record())}, (0, "my token is %s\n" % KEY, ""),
         "refused", "unchanged", [], 0),
        ("not stored", {LIST_FILE: records(record())}, (1, "", base.NOT_FOUND + "\n"),
         "not stored", "unchanged", [], 0),
        ("a failed read of the secret that printed the key", {LIST_FILE: records(record())},
         (1, KEY + "\n", "ERROR: UNAVAILABLE %s\n" % KEY), None, "failed", None, 0),
    )

    def test_every_state_and_the_key_in_no_output(self):
        for name, files, gcloud, key, status, want, reads in self.CASES:
            for options in ((), ("--json",), ("--read-only",), ("--read-only", "--json")):
                with self.subTest(case=name, options=options):
                    code, out, err, calls = self.run_command(
                        files, gcloud or (0, KEY + "\n", ""), ARGS, options)
                    self.assertEqual(code, 0, err)
                    self.check_nothing_secret(out, err)
                    self.check_commands(err, calls,
                                        [SECRET_CALL, ZONE_CALL, LIST_CALL][:1 + reads])
                    for line in calls:
                        self.assertNotRegex(line, r"POST|PUT|PATCH|DELETE|\?name=demo")
                    if "--json" in options:
                        doc = json.loads(out)
                        got = doc["outputs"]["records"]
                        self.assertEqual(
                            (doc["status"], doc["outputs"]["key"],
                             None if got is None else [(r["name"], r["type"]) for r in got]),
                            (status, key, want))
                        self.assertEqual(list(doc["outputs"]), ["key", "records"])
                        self.assertEqual((doc["pending"], doc["resources"]), ([], []))
                        self.assertEqual(len(doc["answer"]), max(1, len(want or ())))
                    else:
                        self.assertIn('"status": "%s"' % status, out)
                        self.assertIn('"key": %s' % json.dumps(key), out)
                        if want is None:
                            self.assertIn('"records": null', out)
                        self.assertIn("```aleogr-result", out)

    def test_the_log_line_of_the_read_is_the_golden_command_with_the_key_on_stdin(self):
        code, out, err, calls = self.run_command({LIST_FILE: records(record())})
        self.assertEqual(calls[-1], " ".join(GOLDEN_READ) + base.STDIN)
        self.assertEqual(err.splitlines()[-1], LIST_SHOWN)

    def test_invalid_arguments_run_nothing(self):
        for args in (dict(ARGS, project="Demo"), dict(ARGS, project="demo&per_page=5"),
                     dict(ARGS, domain="x"),
                     {"projectId": PID, "domain": "example.dev", "project": "demo"}):
            with self.subTest(args=args):
                code, out, err, calls = self.run_command({LIST_FILE: records()}, args=args,
                                                         options=("--json",))
                doc = json.loads(out)
                self.assertEqual((code, calls, doc["status"], doc["outputs"]),
                                 (0, [], "failed", {"key": None, "records": None}))
                self.assertNotIn("+ ", err)

    def test_mode_apply_writes_nothing(self):
        """The skill has no mode: `mode=apply` changes nothing of what runs."""
        code, out, err, calls = self.run_command({LIST_FILE: records(record()),
                                                  base.POST_FILE: records()},
                                                 args=dict(ARGS, mode="apply"))
        self.check_nothing_secret(out, err)
        self.assertEqual(calls, [base.SECRET_LINE, ZONE_CALL[1], LIST_CALL[1]])


if __name__ == "__main__":
    unittest.main()

"""Unit tests of cloudflare_record-add: its rules, the golden `POST`, that it is made only
in mode=apply for a name with no record, and that the key and the zone's id are in no
output.

Two kinds of test, with the helpers of test_cloudflare_record_describe.py: the rules with
a Context that runs nothing (ctx.read, ctx.read_secret and ctx.write still check every
command against the allowlists), and the command itself as a process with the fake curl.

The scenarios record-add-* cover the rest, in the direct mode.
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
SKILL = "cloudflare_record-add"
skill = load_skill(PLUGIN, SKILL)
describe = skill.D  # the module of cloudflare_record-describe, as this skill loads it
zone_skill = base.zone_skill

KEY, ZONE_ID, PID = base.KEY, base.ZONE_ID, base.PID
H, H2, H3 = base.H, base.H2, base.H3
ARGS = base.ARGS
records, record, zones, REFUSED = base.records, base.record, base.zones, base.REFUSED
records_read, stored, unread, shown = base.records_read, base.stored, base.unread, base.shown

RECORDS_URL = "https://api.cloudflare.com/client/v4/zones/%s/dns_records" % ZONE_ID
BODY = ('{"type":"CNAME","name":"demo-dev.example.dev","content":"ghs.googlehosted.com",'
        '"proxied":false,"ttl":1,"comment":"aleogr:demo"}')
# The one write, argument for argument: fifteen arguments.
GOLDEN_POST = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30",
               "--config", "-", "--request", "POST", "--header",
               "Content-Type: application/json", "--data", BODY, RECORDS_URL]
POST_SHOWN = ("+ curl --disable --silent --show-error --max-time 30 --config - --request "
              "POST --header 'Content-Type: application/json' --data '%s' "
              "https://api.cloudflare.com/client/v4/zones/<zone>/dns_records")
DONE = json.dumps({"success": True, "errors": [], "messages": [], "result": record()})
EXISTS = json.dumps({"success": False, "result": None, "errors": [
    {"code": 81053, "message": "An A, AAAA, or CNAME record with that host already exists."}]})
A_RECORD = record(type="A", content="192.0.2.1")


def post_of(host, project="demo"):
    return GOLDEN_POST[:13] + [common.record_body(host, project), RECORDS_URL]


def run_skill(per_host, mode="apply", args=ARGS, post=DONE, secret=None, zone=None,
              read_only=False):
    """(result, context). `per_host`: the answers of each host's reads, in order;
    `post`: the answer of every POST, or {host: answer}."""
    args = dict(args) if mode is None else dict(args, mode=mode)
    answers = base.answers_of(per_host, zone)
    answers["POST " + RECORDS_URL] = post
    ctx = base.RecordContext(skill, SKILL, args, secret or stored(), answers,
                             mode=mode or "plan", read_only=read_only)
    if isinstance(post, dict):
        by_host = dict(post)
        plain_execute = ctx.execute

        def execute(argv, timeout=None, bearer=None):
            plain = common._plain(argv)
            if "POST" in plain:
                ctx.answers["POST " + RECORDS_URL] = by_host[json.loads(plain[13])["name"]]
            return plain_execute(argv, timeout=timeout, bearer=bearer)

        ctx.execute = execute
    return skill.run(dict(args), ctx), ctx


def states(result):
    return [(h["host"], h["record"]) for h in result.block["outputs"]["hosts"]]


def posts(ctx):
    return [c[1] for c in ctx.calls if c[0] != "secret" and c[0] != "GET"]


class TestTheGoldenPost(unittest.TestCase):
    def test_the_one_write_argument_for_argument(self):
        r, ctx = run_skill({H: [records(), records(record())]})
        self.assertEqual(posts(ctx), [GOLDEN_POST])
        self.assertEqual(len(GOLDEN_POST), 15)
        self.assertEqual(GOLDEN_POST[1:13], list(common.CURL_POST))
        self.assertEqual(GOLDEN_POST[13], common.record_body(H, "demo"))
        self.assertEqual(json.loads(BODY), {
            "type": "CNAME", "name": H, "content": "ghs.googlehosted.com", "proxied": False,
            "ttl": 1, "comment": "aleogr:demo"})
        self.assertEqual(r.status, "created")

    def test_it_is_on_this_skill_s_allowlist_with_the_key_only(self):
        key = common.Hidden(KEY, common.KEY_SHOWN)
        self.assertIsNone(common.write_refusal(SKILL, GOLDEN_POST, plugin=PLUGIN, bearer=key))
        self.assertIsNotNone(common.write_refusal(SKILL, GOLDEN_POST, plugin=PLUGIN))
        self.assertIsNotNone(common.write_refusal(SKILL, GOLDEN_POST, plugin="aleogr",
                                                  bearer=key))
        self.assertIsNotNone(common.write_refusal("cloudflare_record-describe", GOLDEN_POST,
                                                  plugin=PLUGIN, bearer=key))
        self.assertIsNotNone(common.read_use_refusal(GOLDEN_POST, PLUGIN, key))

    def test_the_command_built_is_the_golden_one_with_its_url_hidden(self):
        argv = skill.create_command(ZONE_ID, H, "demo")
        self.assertEqual(common._plain(argv), GOLDEN_POST)
        self.assertEqual("+ " + common.show_command(argv), POST_SHOWN % BODY)
        self.assertNotIn(ZONE_ID, common.show_command(argv))

    def test_the_key_goes_to_every_curl_as_the_hidden_value_read(self):
        secret = stored()
        _, ctx = run_skill({H: [records(), records(record())]}, secret=secret)
        self.assertEqual(ctx.methods(), ["secret", "GET", "GET", "POST", "GET"])
        for kind, argv, bearer, line in ctx.calls:
            self.assertNotIn(KEY, " ".join(argv))
            self.assertNotIn(KEY, line)
            self.assertNotIn(ZONE_ID, line)
            if kind != "secret":
                self.assertIs(bearer, secret[1])
        self.assertEqual(ctx.writes_run, [(POST_SHOWN % BODY)[2:]])

    def test_each_host_s_post_carries_its_own_name_and_the_project_s_comment(self):
        args = dict(ARGS, project="a-b", hosts="a-b-dev.example.dev,a-b-web-dev.example.dev")
        r, ctx = run_skill({"a-b-dev.example.dev": [records(), records(record(
            "a-b-dev.example.dev", "a-b"))], "a-b-web-dev.example.dev": [records(), records(
                record("a-b-web-dev.example.dev", "a-b"))]}, args=args)
        self.assertEqual(posts(ctx), [post_of("a-b-dev.example.dev", "a-b"),
                                      post_of("a-b-web-dev.example.dev", "a-b")])
        self.assertEqual(r.block["outputs"]["created"],
                         ["a-b-dev.example.dev", "a-b-web-dev.example.dev"])

    def test_the_module_builds_no_other_method_and_never_reads_the_key(self):
        for module in (skill, describe, zone_skill):
            with open(module.__file__, encoding="utf-8") as f:
                code = f.read().split('"""', 2)[2]
            for word in ("PUT", "PATCH", "DELETE", "-X", "--request", ".value", "print(",
                         "open(", "subprocess", "os.environ", "c.err", "ctx.run("):
                self.assertNotIn(word, code, (module.__name__, word))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        self.assertEqual(code.count("ctx.write("), 1)
        self.assertEqual(code.count("CURL_POST"), 1)
        self.assertEqual(list(common.WRITE_SHAPES[SKILL][0][:12]), list(common.CURL_POST))
        self.assertEqual(len(common.WRITE_SHAPES[SKILL]), 1)

    def test_put_patch_and_delete_are_refused_for_this_skill(self):
        key = common.Hidden(KEY, common.KEY_SHOWN)
        for method in common.CURL_REFUSED_METHODS:
            for argv in (GOLDEN_POST[:9] + [method] + GOLDEN_POST[10:],
                         GOLDEN_POST[:9] + [method] + GOLDEN_POST[10:-1]
                         + [RECORDS_URL + "/" + base.RECORD_ID]):
                self.assertIsNotNone(common.write_refusal(SKILL, argv, plugin=PLUGIN,
                                                          bearer=key))


class TestWhenThePostIsMade(unittest.TestCase):
    """Never in mode=plan, never under --read-only, never for a host that is not
    missing; no other method, ever."""

    SHAPES = ([("missing", records())] + [("ready", records(record()))]
              + [("ready", records(record(content="ghs.googlehosted.com.")))]
              + [("other", records(*items)) for items, _ in base.OTHERS])

    def test_never_in_a_plan(self):
        for mode in ("plan", None):
            for state, answer in self.SHAPES:
                with self.subTest(mode=mode, answer=answer):
                    r, ctx = run_skill({H: answer}, mode=mode)
                    self.assertFalse(ctx.writable)
                    self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])
                    self.assertEqual(ctx.writes_run, [])
                    self.assertEqual(r.block["mode"], "plan")
                    self.assertEqual(states(r), [(H, "would-create" if state == "missing"
                                                  else state)])
                    self.assertEqual(r.status, "would-create" if state == "missing"
                                     else "unchanged")
                    self.assertEqual(r.block["outputs"]["created"], [])

    def test_never_under_read_only(self):
        """The dispatcher refuses `--read-only mode=apply` before the module runs (the
        process test below); a module run all the same cannot write."""
        r, ctx = run_skill({H: records()}, mode="plan", read_only=True)
        self.assertEqual((ctx.methods(), states(r)), (["secret", "GET", "GET"],
                                                      [(H, "would-create")]))
        args = dict(ARGS, mode="apply")
        ctx = base.RecordContext(skill, SKILL, args, stored(), base.answers_of(
            {H: records()}), mode="apply", read_only=True)
        self.assertFalse(ctx.writable)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(args), ctx)
        self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])

    def test_never_for_a_host_that_is_not_missing(self):
        for state, answer in self.SHAPES[1:]:
            with self.subTest(answer=answer):
                r, ctx = run_skill({H: answer})
                self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])
                self.assertEqual((states(r), r.status, r.block["mode"]),
                                 ([(H, state)], "unchanged", "apply"))
                self.assertEqual(r.lines[-1], skill.NOTHING_CHANGED)

    def test_only_the_missing_hosts_among_several(self):
        args = dict(ARGS, hosts=",".join((H2, H, H3)))
        r, ctx = run_skill({H2: records(record(H2)), H: [records(), records(record())],
                            H3: records(record(H3, proxied=True))}, args=args)
        self.assertEqual(posts(ctx), [GOLDEN_POST])
        self.assertEqual([c[1][-1] for c in ctx.calls[2:]],
                         [records_read(H2)[-1], records_read(H)[-1], records_read(H3)[-1],
                          RECORDS_URL, records_read(H)[-1]])
        self.assertEqual(states(r), [(H2, "ready"), (H, "created"), (H3, "other")])
        self.assertEqual((r.status, r.block["outputs"]["created"]), ("created", [H]))
        self.assertEqual(r.block["pending"], [describe.other_item(H3, "example.dev", "demo")])

    def test_no_run_ever_makes_another_method(self):
        seen = set()
        for mode in ("plan", "apply"):
            for _state, answer in self.SHAPES:
                for post in (DONE, EXISTS, REFUSED, "x", common.Completed(6, "", "")):
                    _, ctx = run_skill({H: answer}, mode=mode, post=post)
                    seen.update(ctx.methods())
        self.assertEqual(seen, {"secret", "GET", "POST"})

    def test_nothing_is_written_when_a_read_fails(self):
        args = dict(ARGS, hosts=",".join((H, H2)))
        for bad, line in ((REFUSED, describe.RECORDS_REFUSED % (H2, "cloudflare-dns",
                                                                "example.dev")),
                          ("<html>", describe.RECORDS_ANSWER_FAILED % H2),
                          (common.Completed(6, "", "curl: (6)"),
                           describe.RECORDS_CURL_FAILED % H2)):
            for mode in ("plan", "apply"):
                with self.subTest(bad=bad, mode=mode):
                    r, ctx = run_skill({H: records(), H2: bad}, mode=mode, args=args)
                    self.assertEqual(ctx.methods(), ["secret", "GET", "GET", "GET"])
                    self.assertEqual((r.status, r.block["outputs"], r.lines),
                                     ("failed", {"key": "ready", "hosts": [], "created": [], "posted": []},
                                      [line, skill.NOTHING_CHANGED]))

    def test_nothing_is_read_or_written_without_the_key_or_the_zone(self):
        for mode in ("plan", "apply"):
            for kw, status, key, line, calls in (
                    ({"secret": unread(base.NOT_FOUND)}, "unchanged", "not stored",
                     zone_skill.NOT_STORED % ("cloudflare-dns", PID), ["secret"]),
                    ({"secret": unread("ERROR: PERMISSION_DENIED")}, "failed", None,
                     zone_skill.SECRET_FAILED % ("cloudflare-dns", PID), ["secret"]),
                    ({"secret": stored("not a token")}, "unchanged", "refused",
                     zone_skill.NOT_A_TOKEN % "cloudflare-dns", ["secret"]),
                    ({"zone": REFUSED}, "unchanged", "refused",
                     zone_skill.KEY_REFUSED % ("example.dev", "cloudflare-dns"),
                     ["secret", "GET"]),
                    ({"zone": zones()}, "unchanged", "refused",
                     zone_skill.NO_ZONE % ("cloudflare-dns", "example.dev"),
                     ["secret", "GET"]),
                    ({"zone": "<html>"}, "failed", None,
                     zone_skill.ANSWER_FAILED % "example.dev", ["secret", "GET"]),
                    ({"zone": common.Completed(6, "", "")}, "failed", None,
                     zone_skill.CURL_FAILED % "example.dev", ["secret", "GET"]),
                    ({"zone": json.dumps({"success": True, "result": [
                        {"id": "abc", "name": "example.dev"}]})}, "failed", None,
                     describe.ZONE_ID_FAILED % "example.dev", ["secret", "GET"])):
                with self.subTest(mode=mode, kw=kw):
                    r, ctx = run_skill({H: records()}, mode=mode, **kw)
                    self.assertEqual((r.status, r.block["outputs"], r.lines, ctx.methods()),
                                     (status, {"key": key, "hosts": [], "created": [], "posted": []},
                                      [line], calls))
                    self.assertEqual((r.block["mode"], r.block["pending"]), (mode, []))


class TestArguments(unittest.TestCase):
    def test_invalid_arguments_run_nothing(self):
        for args, sentence in ((dict(ARGS, hosts="demo-dev.example.net"), "hosts is not valid"),
                               (dict(ARGS, hosts="other-dev.example.dev"), "begin with demo-"),
                               (dict(ARGS, hosts=H + "," + H), "given twice"),
                               (dict(ARGS, project="Demo"), "project is not valid"),
                               (dict(ARGS, domain="Example.dev"), "domain is not valid"),
                               (dict(ARGS, secret=""), "secret is missing."),
                               (dict(ARGS, mode="delete"), "mode must be plan or apply."),
                               (dict(ARGS, mode="apply\n"), "mode must be plan or apply."),
                               (dict(ARGS, mode="APPLY"), "mode must be plan or apply."),
                               (dict(ARGS, mode=""), "mode must be plan or apply.")):
            with self.subTest(args=args):
                ctx = base.RecordContext(skill, SKILL, args, stored(),
                                         base.answers_of({H: records()}), mode="apply")
                r = skill.run(dict(args), ctx)
                self.assertEqual((r.status, ctx.calls, r.block["outputs"]),
                                 ("failed", [], {"key": None, "hosts": [], "created": [], "posted": []}))
                self.assertIn(sentence, r.lines[0])
                self.assertEqual(len(r.lines), 1)

    def test_a_create_the_allowlist_would_refuse_ends_before_any_write(self):
        """validate lets nothing through that the body's guard refuses; were it to, the
        run would end before its first POST, in both modes."""
        old = describe.validate
        describe.validate = lambda args: None
        try:
            args = dict(ARGS, hosts=H + ",www.example.dev")
            for mode in ("plan", "apply"):
                r, ctx = run_skill({H: records(), "www.example.dev": records()}, mode=mode,
                                   args=args)
                self.assertEqual((r.status, r.lines, ctx.methods()),
                                 ("failed", [skill.UNUSABLE % "www.example.dev"],
                                  ["secret", "GET", "GET", "GET"]))
        finally:
            describe.validate = old


class TestTheApply(unittest.TestCase):
    def test_created_only_when_the_name_read_again_is_ready(self):
        r, ctx = run_skill({H: [records(), records(record())]})
        self.assertEqual((r.status, r.block["mode"], r.block["pending"]),
                         ("created", "apply", []))
        self.assertEqual(r.block["outputs"], {"key": "ready", "created": [H], "posted": [H],
                                              "hosts": [{"host": H, "record": "created"}]})
        self.assertEqual(r.lines, [skill.CREATED_LINE % (H, "aleogr:demo")])
        self.assertEqual(r.block["cost"], {"fixed": False, "notes": "a DNS record costs nothing"})

    def test_a_post_answered_success_false_is_judged_by_the_read(self):
        for post in (EXISTS, REFUSED, json.dumps({"success": False}), "", "<html>502</html>",
                     "null", '{"success": "true"}', '{"success": 1}'):
            with self.subTest(post=post, after="ready"):
                r, ctx = run_skill({H: [records(), records(record())]}, post=post)
                self.assertEqual(ctx.methods(), ["secret", "GET", "GET", "POST", "GET"])
                self.assertEqual((r.status, states(r), r.block["outputs"]["created"]),
                                 ("unchanged", [(H, "ready")], []))
                self.assertEqual(r.lines, [skill.APPEARED_LINE % H])
            with self.subTest(post=post, after="missing"):
                r, ctx = run_skill({H: [records(), records()]}, post=post)
                self.assertEqual((r.status, states(r), r.block["outputs"]["created"]),
                                 ("failed", [(H, "failed")], []))
                self.assertEqual(r.lines, [skill.CREATE_REFUSED % (H, "cloudflare-dns",
                                                                  "example.dev")])
            with self.subTest(post=post, after="other"):
                # Finding 5: the POST ran, so the run never ends `unchanged`.
                r, ctx = run_skill({H: [records(), records(A_RECORD)]}, post=post)
                self.assertEqual((r.status, r.block["outputs"]["hosts"]),
                                 ("failed", [{"host": H, "record": "failed",
                                              "differs": ["type", "content"]}]))
                self.assertEqual((r.block["outputs"]["posted"],
                                  r.block["outputs"]["created"]), ([H], []))
                self.assertEqual(r.lines, [skill.POSTED_OTHER_REFUSED % (
                    H, "another type, another target", H, "example.dev")])
                self.assertEqual(r.block["pending"],
                                 [describe.other_item(H, "example.dev", "demo")])
                self.assertEqual(len(posts(ctx)), 1)

    def test_a_post_answered_as_done_is_still_judged_by_the_read(self):
        r, _ = run_skill({H: [records(), records()]})
        self.assertEqual((r.status, states(r), r.lines),
                         ("failed", [(H, "failed")], [skill.CREATE_NOT_CONFIRMED % H]))
        # Finding 5 (the review's probe): an accepted POST read back `proxied: true`.
        r, ctx = run_skill({H: [records(), records(record(proxied=True))]})
        self.assertEqual((r.status, r.block["outputs"]["hosts"], r.block["outputs"]["created"]),
                         ("failed", [{"host": H, "record": "failed", "differs": ["proxied"]}],
                          []))
        self.assertEqual(r.block["outputs"]["posted"], [H], "named among the writes that ran")
        self.assertEqual(r.lines, [
            "A record was written for demo-dev.example.dev in this run: Cloudflare accepted "
            "the create, but the name is read back with a record that is not the one the "
            "tooling makes (proxied). Look at the records of the name demo-dev.example.dev "
            "in the DNS zone example.dev, in Cloudflare's dashboard; the tooling never "
            "changes or removes a record."])
        self.assertEqual(r.block["pending"], [describe.other_item(H, "example.dev", "demo")])
        self.assertEqual(len(posts(ctx)), 1)
        for bad in (REFUSED, "<html>", common.Completed(6, "", "curl: (6)")):
            with self.subTest(read_again=bad):
                r, ctx = run_skill({H: [records(), bad]})
                self.assertEqual((r.status, states(r), r.lines),
                                 ("failed", [(H, "failed")], [skill.CREATE_NOT_CONFIRMED % H]))
                self.assertEqual(ctx.methods(), ["secret", "GET", "GET", "POST", "GET"])

    def test_posted_names_every_host_whose_post_ran(self):
        args = dict(ARGS, hosts=",".join((H, H2, H3)))
        r, ctx = run_skill({H: records(record()), H2: [records(), records(record(H2))],
                            H3: [records(), records(record(H3, proxied=True))]}, args=args,
                           post={H2: DONE, H3: json.dumps({"success": True})})
        self.assertEqual(states(r), [(H, "ready"), (H2, "created"), (H3, "failed")])
        self.assertEqual((r.status, r.block["outputs"]["created"],
                          r.block["outputs"]["posted"]), ("failed", [H2], [H2, H3]))
        for mode, per_host in (("plan", {H: records()}), ("apply", {H: records(record())}),
                               ("apply", {H: records(A_RECORD)})):
            r, _ = run_skill(per_host, mode=mode)
            self.assertEqual(r.block["outputs"]["posted"], [], (mode, per_host))

    def test_a_failed_post_is_that_host_s_and_the_others_go_on(self):
        args = dict(ARGS, hosts=",".join((H, H2, H3)))
        for failed in (common.Completed(6, "", "curl: (6) Could not resolve host"),
                       common.Completed(28, "", ""), common.Completed(1, DONE, "")):
            with self.subTest(failed=failed):
                r, ctx = run_skill({H: records(), H2: [records(), records(record(H2))],
                                    H3: [records(), records(record(H3))]}, args=args,
                                   post={H: failed, H2: DONE, H3: EXISTS})
                self.assertEqual(posts(ctx), [post_of(H), post_of(H2), post_of(H3)])
                # The failed host is not read again; each of the others is, once.
                self.assertEqual([c[1][-1] for c in ctx.calls[5:]],
                                 [RECORDS_URL, RECORDS_URL, records_read(H2)[-1], RECORDS_URL,
                                  records_read(H3)[-1]])
                self.assertEqual(states(r), [(H, "failed"), (H2, "created"), (H3, "ready")])
                self.assertEqual((r.status, r.block["outputs"]["created"], r.block["pending"]),
                                 ("failed", [H2], []))
                self.assertEqual(r.lines, [skill.CREATE_CURL_FAILED % H,
                                           skill.CREATED_LINE % (H2, "aleogr:demo"),
                                           skill.APPEARED_LINE % H3])

    def test_the_overall_status(self):
        """failed when a host failed; else created when one was created; else
        would-create (a plan with a missing name); else unchanged."""
        both = dict(ARGS, hosts=",".join((H, H2)))
        for per_host, mode, post, status in (
                ({H: records(record()), H2: records(record(H2))}, "apply", DONE, "unchanged"),
                ({H: records(record()), H2: records(A_RECORD)}, "apply", DONE, "unchanged"),
                ({H: records(record()), H2: [records(), records(record(H2))]}, "apply", DONE,
                 "created"),
                ({H: records(A_RECORD), H2: [records(), records(record(H2))]}, "apply", DONE,
                 "created"),
                ({H: [records(), records(record())], H2: [records(), records()]}, "apply",
                 DONE, "failed"),
                ({H: records(record()), H2: records()}, "apply", REFUSED, "failed"),
                ({H: records(record()), H2: records()}, "plan", DONE, "would-create"),
                ({H: records(A_RECORD), H2: records()}, "plan", DONE, "would-create"),
                ({H: records(A_RECORD), H2: records(record(H2))}, "plan", DONE, "unchanged")):
            with self.subTest(per_host=per_host, mode=mode):
                r, _ = run_skill(per_host, mode=mode, args=both, post=post)
                self.assertEqual(r.status, status)

    def test_the_item_of_a_host_that_is_other(self):
        for mode in ("plan", "apply"):
            r, ctx = run_skill({H: records(A_RECORD)}, mode=mode)
            self.assertEqual(r.block["pending"], [{
                "item": "record: " + H, "reason": "manual",
                "how": "look at the record of the name demo-dev.example.dev in the DNS zone "
                       "example.dev, in Cloudflare's dashboard, and remove or change it by "
                       "hand: the tooling makes there a CNAME to ghs.googlehosted.com, not "
                       "proxied, with the comment aleogr:demo, and never changes a record it "
                       "finds"}])
            self.assertEqual(posts(ctx), [])
            self.assertNotIn("192.0.2.1", shown(r))

    def test_nothing_of_an_answer_and_no_key_is_shown(self):
        noise = {"errors": [{"code": 9109, "message": "Secret message %s" % KEY}],
                 "messages": [KEY]}
        for post in (json.dumps(dict(noise, success=True, result=record())),
                     json.dumps(dict(noise, success=False)), "<html>Secret message %s" % KEY,
                     common.Completed(26, KEY, 'header = "Authorization: Bearer %s"' % KEY)):
            for after in (records(record(), **noise), records(**noise),
                          records(record(comment=KEY), **noise),
                          common.Completed(6, KEY, "curl: (6) Secret message " + KEY)):
                with self.subTest(post=post, after=after):
                    r, _ = run_skill({H: [records(**noise), after]}, post=post,
                                     zone=zones("example.dev", **noise))
                    for word in (KEY, "fixture-key", common.KEY_SHOWN, "Bearer", ZONE_ID,
                                 "Secret message", "9109", "html", "curl: (",
                                 base.RECORD_ID):
                        self.assertNotIn(word, shown(r))

    def test_the_result_block(self):
        for r in (run_skill({H: [records(), records(record())]})[0],
                  run_skill({H: records()}, mode="plan")[0],
                  run_skill({H: records(A_RECORD)})[0], run_skill({H: REFUSED})[0],
                  run_skill({}, zone=REFUSED)[0], run_skill({}, args=dict(ARGS, hosts="x"))[0]):
            b = r.block
            self.assertEqual((b["family"], b["provider"], b["action"]),
                             ("dns", "cloudflare", "record-add"))
            self.assertEqual((list(b["outputs"]), b["resources"]),
                             (["key", "hosts", "created", "posted"], []))
            self.assertEqual(len(b["pending"]), len([h for h in b["outputs"]["hosts"]
                                                     if "differs" in h]))
            for h in b["outputs"]["hosts"]:
                self.assertIn(h["record"], ("ready", "would-create", "created", "other",
                                            "failed"))
                if h["record"] == "other":
                    self.assertIn("differs", h)
                elif "differs" in h:
                    # Only a host whose POST ran and whose name is not the tooling's.
                    self.assertEqual(h["record"], "failed")
                    self.assertIn(h["host"], b["outputs"]["posted"])


class TestTheCommand(base.CommandCase):
    """bin/aleogr-dns-cloudflare cloudflare_record-add as a process."""

    SKILL = SKILL
    BOTH = ",".join((H, H2))
    DONE2 = json.dumps({"success": True, "result": record(H2)})

    def post_call(self, host):
        return (POST_SHOWN % common.record_body(host, "demo"),
                " ".join(post_of(host)) + base.STDIN)

    CASES = (
        # name, hosts, mode, the fake's files, gcloud, key, status, states, the calls
        # after the key and the zone ("g host" a read, "p host" a POST; None: no curl)
        ("plan", H, "plan", {base.records_file(H): records(), base.POST_FILE: DONE}, None,
         "ready", "would-create", [(H, "would-create")], ["g " + H]),
        ("creates", H, "apply",
         {base.records_file(H) + ".1": records(), base.records_file(H) + ".2": records(record()),
          base.POST_FILE: DONE}, None, "ready", "created", [(H, "created")],
         ["g " + H, "p " + H, "g " + H]),
        ("creates, every answer echoes the key", H, "apply",
         {base.ZONE_FILE: zones("example.dev", messages=[KEY]),
          base.records_file(H) + ".1": records(messages=[KEY]),
          base.records_file(H) + ".2": records(record(note=KEY), messages=["Bearer " + KEY]),
          base.POST_FILE: json.dumps({"success": True, "result": record(),
                                      "messages": ["Authorization: Bearer " + KEY]})},
         None, "ready", "created", [(H, "created")], ["g " + H, "p " + H, "g " + H]),
        ("ready and other: nothing written", BOTH, "apply",
         {base.records_file(H): records(record()), base.records_file(H2): records(A_RECORD),
          base.POST_FILE: DONE}, None, "ready", "unchanged", [(H, "ready"), (H2, "other")],
         ["g " + H, "g " + H2]),
        ("already exists, the key echoed", H, "apply",
         {base.records_file(H) + ".1": records(), base.records_file(H) + ".2": records(record()),
          base.POST_FILE: json.dumps({"success": False, "errors": [{"message": KEY}]})}, None,
         "ready", "unchanged", [(H, "ready")], ["g " + H, "p " + H, "g " + H]),
        ("refused, the key echoed", H, "apply",
         {base.records_file(H): records(),
          base.POST_FILE: json.dumps({"success": False,
                                      "errors": [{"message": "Bearer " + KEY}]})}, None,
         "ready", "failed", [(H, "failed")], ["g " + H, "p " + H, "g " + H]),
        ("the POST's curl fails and echoes its input; the other host goes on", BOTH, "apply",
         {base.records_file(H): records(), base.records_file(H2) + ".1": records(),
          base.records_file(H2) + ".2": records(record(H2)),
          base.post_file(H) + "!": base.ECHO, base.post_file(H2): DONE2}, None, "ready",
         "failed", [(H, "failed"), (H2, "created")],
         ["g " + H, "g " + H2, "p " + H, "p " + H2, "g " + H2]),
        ("the read again fails and echoes its input", H, "apply",
         {base.records_file(H) + ".1": records(), base.records_file(H) + ".2!": base.ECHO,
          base.POST_FILE: DONE}, None, "ready", "failed", [(H, "failed")],
         ["g " + H, "p " + H, "g " + H]),
        ("a read fails before any write, the key echoed", BOTH, "apply",
         {base.records_file(H): records(), base.records_file(H2) + "!": base.ECHO,
          base.POST_FILE: DONE}, None, "ready", "failed", [], ["g " + H, "g " + H2]),
        ("the key refused, echoed", H, "apply",
         {base.ZONE_FILE: json.dumps({"success": False, "errors": [{"message": KEY}]}),
          base.records_file(H): records(), base.POST_FILE: DONE}, None, "refused", "unchanged",
         [], []),
        ("not stored", H, "apply", {base.records_file(H): records(), base.POST_FILE: DONE},
         (1, "", base.NOT_FOUND + "\n"), "not stored", "unchanged", [], None),
        ("not a token", H, "apply", {base.records_file(H): records(), base.POST_FILE: DONE},
         (0, "my token is %s\n" % KEY, ""), "refused", "unchanged", [], None),
    )

    def test_every_state_and_the_key_in_no_output(self):
        for name, hosts, mode, files, gcloud, key, status, want_states, steps in self.CASES:
            option_sets = [(), ("--json",)]
            if mode == "plan":
                option_sets += [("--read-only",), ("--read-only", "--json")]
            for options in option_sets:
                with self.subTest(case=name, options=options):
                    code, out, err, calls = self.run_command(
                        files, gcloud or (0, KEY + "\n", ""),
                        dict(ARGS, hosts=hosts, mode=mode), options)
                    self.assertEqual(code, 0, err)
                    self.check_nothing_secret(out, err)
                    want = [base.SECRET_CALL]
                    if steps is not None:
                        want.append(base.ZONE_CALL)
                        for step in steps:
                            kind, host = step.split(" ")
                            want.append(base.get_call(host) if kind == "g"
                                        else self.post_call(host))
                    self.check_commands(err, calls, want)
                    for line in calls:
                        self.assertNotRegex(line, "PUT|PATCH|DELETE")
                    if "--json" in options:
                        doc = json.loads(out)
                        self.assertEqual((doc["status"], doc["mode"], doc["outputs"]["key"],
                                          [(h["host"], h["record"])
                                           for h in doc["outputs"]["hosts"]]),
                                         (status, mode, key, want_states))
                        self.assertEqual(doc["outputs"]["created"],
                                         [h for h, s in want_states if s == "created"])
                    else:
                        self.assertIn('"status": "%s"' % status, out)
                        self.assertIn('"key": %s' % json.dumps(key), out)
                        self.assertIn("```aleogr-result", out)

    def test_read_only_with_apply_runs_nothing(self):
        for options in (("--read-only",), ("--read-only", "--json")):
            code, out, err, calls = self.run_command(
                {base.records_file(H): records(), base.POST_FILE: DONE},
                args=dict(ARGS, mode="apply"), options=options)
            self.assertEqual((code, calls, err), (0, [], ""))
            self.assertIn("mode=apply cannot run with --read-only: nothing was run.", out)
            self.assertIn('"status": "failed"', out)

    def test_a_plan_never_posts_whatever_the_fake_would_answer(self):
        for mode in ("plan", None):
            args = dict(ARGS, hosts=self.BOTH)
            if mode:
                args["mode"] = mode
            code, out, err, calls = self.run_command(
                {base.records_file(H): records(), base.records_file(H2): records(),
                 base.POST_FILE: DONE}, args=args, options=("--json",))
            doc = json.loads(out)
            self.assertEqual((doc["status"], doc["mode"]), ("would-create", "plan"))
            self.assertEqual(calls, [base.SECRET_LINE, base.ZONE_CALL[1],
                                     base.get_call(H)[1], base.get_call(H2)[1]])

    def test_invalid_arguments_run_nothing(self):
        for args in (dict(ARGS, hosts="demo-dev.example.net", mode="apply"),
                     dict(ARGS, hosts="www.example.dev", mode="apply"),
                     dict(ARGS, mode="delete")):
            with self.subTest(args=args):
                code, out, err, calls = self.run_command(
                    {base.records_file(H): records(), base.POST_FILE: DONE}, args=args,
                    options=("--json",))
                doc = json.loads(out)
                self.assertEqual((code, calls, doc["status"], doc["outputs"]),
                                 (0, [], "failed", {"key": None, "hosts": [], "created": [], "posted": []}))
                self.assertNotIn("+ ", err)

    def test_the_command_has_both_modes(self):
        import subprocess
        command = os.path.join(base.ROOT, "bin", PLUGIN)
        for extra in ([], ["plan"], ["apply"]):
            for name in (SKILL, "cloudflare_record-describe"):
                p = subprocess.run([command, "--has", name] + extra,
                                   stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                   stderr=subprocess.PIPE)
                self.assertEqual(p.returncode, 0)


if __name__ == "__main__":
    unittest.main()

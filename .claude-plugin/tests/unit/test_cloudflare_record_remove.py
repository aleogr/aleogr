"""Unit tests of cloudflare_record-remove: its rules, the golden `DELETE`, that it is made
only in mode=apply and only for a record that is exactly the tooling's for the project,
and that the key, the zone's id and the record's id are in no output.

The rules run with the Context of test_cloudflare_record_describe.py, which runs nothing
(ctx.read, ctx.read_secret and ctx.write still check every command against the
allowlists). The scenarios record-remove-* run the command itself, in the direct mode.
"""

import json
import os
import subprocess
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill  # noqa: E402
import test_cloudflare_record_describe as base  # noqa: E402

PLUGIN = base.PLUGIN
SKILL = "cloudflare_record-remove"
skill = load_skill(PLUGIN, SKILL)

KEY, ZONE_ID, RECORD_ID, PID = base.KEY, base.ZONE_ID, base.RECORD_ID, base.PID
H, H2, H3 = base.H, base.H2, base.H3
ARGS = base.ARGS
records, record, REFUSED = base.records, base.record, base.REFUSED
stored, unread, shown = base.stored, base.unread, base.shown

RECORD_URL = "https://api.cloudflare.com/client/v4/zones/%s/dns_records/%s" % (ZONE_ID,
                                                                              RECORD_ID)
# The one write, argument for argument: eleven arguments.
GOLDEN_DELETE = ["curl", "--disable", "--silent", "--show-error", "--max-time", "30",
                 "--config", "-", "--request", "DELETE", RECORD_URL]
DELETE_SHOWN = ("+ curl --disable --silent --show-error --max-time 30 --config - --request "
                "DELETE https://api.cloudflare.com/client/v4/zones/<zone>/dns_records/<record>")
# What Cloudflare answers a delete (PROVIDER-FACTS, 2026-12-04).
DONE = json.dumps({"result": {"id": RECORD_ID}, "success": True, "errors": [],
                   "messages": []})
NOT_DONE = json.dumps({"success": False, "result": None, "errors": [
    {"code": 10000, "message": "Authentication error"}]})
OTHER_ID = "11112222333344445555666677778888"


def url_of(record_id):
    return RECORD_URL[:-32] + record_id


def run_skill(per_host, mode="apply", args=ARGS, delete=DONE, secret=None, zone=None,
              read_only=False):
    """(result, context). `per_host`: the answers of each host's reads, in order;
    `delete`: the answer of a DELETE, or {record id: answer}."""
    args = dict(args) if mode is None else dict(args, mode=mode)
    answers = base.answers_of(per_host, zone)
    by_id = delete if isinstance(delete, dict) else {RECORD_ID: delete}
    for record_id, answer in by_id.items():
        answers["DELETE " + url_of(record_id)] = answer
    ctx = base.RecordContext(skill, SKILL, args, secret or stored(), answers,
                             mode=mode or "plan", read_only=read_only)
    return skill.run(dict(args), ctx), ctx


def states(result):
    return [(h["host"], h["record"]) for h in result.block["outputs"]["hosts"]]


def deletes(ctx):
    return [c[1] for c in ctx.calls if c[0] not in ("secret", "GET")]


class TestTheGoldenDelete(unittest.TestCase):
    def test_the_one_write_argument_for_argument(self):
        r, ctx = run_skill({H: [records(record()), records()]})
        self.assertEqual(deletes(ctx), [GOLDEN_DELETE])
        self.assertEqual(len(GOLDEN_DELETE), 11)
        self.assertEqual(GOLDEN_DELETE[1:10], list(common.CURL_DELETE))
        self.assertEqual(GOLDEN_DELETE[1:9], list(common.CURL_GET[:8]))
        self.assertEqual((r.status, states(r)), ("removed", [(H, "removed")]))

    def test_it_is_on_this_skill_s_allowlist_with_the_key_only(self):
        key = common.Hidden(KEY, common.KEY_SHOWN)
        self.assertIsNone(common.write_refusal(SKILL, GOLDEN_DELETE, plugin=PLUGIN,
                                               bearer=key))
        self.assertIsNotNone(common.write_refusal(SKILL, GOLDEN_DELETE, plugin=PLUGIN))
        self.assertIsNotNone(common.write_refusal(SKILL, GOLDEN_DELETE, plugin="aleogr",
                                                  bearer=key))
        for other in ("cloudflare_record-add", "cloudflare_record-describe",
                      "cloudflare_record-list", "cloudflare_zone-describe"):
            self.assertEqual(common.write_refusal(other, GOLDEN_DELETE, plugin=PLUGIN,
                                                  bearer=key), "curl DELETE")
        self.assertIsNotNone(common.read_use_refusal(GOLDEN_DELETE, PLUGIN, key))

    def test_the_command_built_is_the_golden_one_with_its_url_hidden(self):
        argv = skill.remove_command(ZONE_ID, RECORD_ID)
        self.assertEqual(common._plain(argv), GOLDEN_DELETE)
        self.assertEqual("+ " + common.show_command(argv), DELETE_SHOWN)
        self.assertNotIn(ZONE_ID, common.show_command(argv))
        self.assertNotIn(RECORD_ID, common.show_command(argv))

    def test_the_id_is_the_one_read_in_the_same_run(self):
        r, ctx = run_skill({H: [records(record(id=OTHER_ID)), records()]},
                           delete={OTHER_ID: DONE})
        self.assertEqual(deletes(ctx), [GOLDEN_DELETE[:-1] + [url_of(OTHER_ID)]])
        self.assertEqual(states(r), [(H, "removed")])

    def test_the_key_goes_to_every_curl_and_nothing_secret_is_shown(self):
        secret = stored()
        r, ctx = run_skill({H: [records(record()), records()]}, secret=secret)
        self.assertEqual(ctx.methods(), ["secret", "GET", "GET", "DELETE", "GET"])
        for kind, argv, bearer, line in ctx.calls:
            self.assertNotIn(KEY, " ".join(argv))
            for word in (KEY, ZONE_ID, RECORD_ID):
                self.assertNotIn(word, line)
            if kind != "secret":
                self.assertIs(bearer, secret[1])
        self.assertEqual(ctx.writes_run, [DELETE_SHOWN[2:]])
        for word in (KEY, ZONE_ID, RECORD_ID, "Bearer"):
            self.assertNotIn(word, shown(r))

    def test_the_module_builds_one_write_and_never_reads_the_key(self):
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        for word in ("PUT", "PATCH", "POST", "-X", "--request", ".value", "print(", "open(",
                     "subprocess", "os.environ", "c.err", "ctx.run("):
            self.assertNotIn(word, code, word)
        self.assertEqual(code.count("ctx.write("), 1)
        self.assertEqual(code.count("CURL_DELETE"), 1)
        self.assertEqual(len(common.WRITE_SHAPES[SKILL]), 1)


class TestTheStateOfAHost(unittest.TestCase):
    def test_absent_removable_and_blocked(self):
        self.assertEqual(skill.record_state(records(), H, "demo"), ("absent", [], None))
        self.assertEqual(skill.record_state(records(record()), H, "demo"),
                         ("removable", [], RECORD_ID))
        self.assertEqual(skill.record_state(
            records(record(content="ghs.googlehosted.com.")), H, "demo"),
            ("removable", [], RECORD_ID))
        for items, differs in base.OTHERS:
            with self.subTest(items=items):
                self.assertEqual(skill.record_state(records(*items), H, "demo"),
                                 ("blocked", differs, None))

    def test_another_project_s_record_is_blocked_as_owner(self):
        self.assertEqual(skill.record_state(records(record(comment="aleogr:other")), H, "demo"),
                         ("blocked", ["owner"], None))
        # The same record is removable only for the project its comment names.
        self.assertEqual(skill.record_state(records(record()), H, "demo-b")[0], "blocked")

    def test_a_record_with_another_ttl_is_blocked(self):
        for ttl in (300, 0, 2, "1", 1.5, None, True, [1]):
            with self.subTest(ttl=ttl):
                self.assertEqual(skill.record_state(records(record(ttl=ttl)), H, "demo"),
                                 ("blocked", ["ttl"], None))
        no_ttl = dict((k, v) for k, v in record().items() if k != "ttl")
        self.assertEqual(skill.record_state(records(no_ttl), H, "demo"),
                         ("blocked", ["ttl"], None))
        self.assertEqual(skill.difference_words(["ttl"]), "another TTL")

    def test_a_record_whose_id_is_not_one_is_not_an_answer(self):
        for bad in (None, "", 1, RECORD_ID[:-1], RECORD_ID + "0", RECORD_ID.upper(),
                    "z" * 32, RECORD_ID + "/x", "../" + RECORD_ID[3:], [RECORD_ID]):
            with self.subTest(id=bad):
                self.assertEqual(skill.record_state(records(record(id=bad)), H, "demo"),
                                 (None, "answer", None))
                r, ctx = run_skill({H: records(record(id=bad))})
                self.assertEqual((r.status, deletes(ctx)), ("failed", []))

    def test_what_is_not_an_answer(self):
        for text in base.NOT_ANSWERS:
            self.assertEqual(skill.record_state(text, H, "demo"), (None, "answer", None))
        self.assertEqual(skill.record_state(REFUSED, H, "demo"), (None, "refused", None))


class TestWhenTheDeleteIsMade(unittest.TestCase):
    SHAPES = ([("absent", records())] + [("removable", records(record()))]
              + [("blocked", records(*items)) for items, _ in base.OTHERS]
              + [("blocked", records(record(ttl=300)))])

    def test_never_in_a_plan(self):
        for mode in ("plan", None):
            for state, answer in self.SHAPES:
                with self.subTest(mode=mode, answer=answer):
                    r, ctx = run_skill({H: answer}, mode=mode)
                    self.assertFalse(ctx.writable)
                    self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])
                    self.assertEqual(ctx.writes_run, [])
                    self.assertEqual(r.block["mode"], "plan")
                    self.assertEqual(states(r), [(H, state)])
                    self.assertEqual(r.status, {"absent": "unchanged", "blocked": "blocked",
                                                "removable": "would-remove"}[state])
                    self.assertEqual(r.block["outputs"]["removed"], [])
                    self.assertEqual(r.block["outputs"]["deleted"], [])

    def test_never_under_read_only(self):
        args = dict(ARGS, mode="apply")
        ctx = base.RecordContext(skill, SKILL, args, stored(), base.answers_of(
            {H: records(record())}), mode="apply", read_only=True)
        self.assertFalse(ctx.writable)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(args), ctx)
        self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])

    def test_never_for_a_host_that_is_not_removable(self):
        for state, answer in self.SHAPES:
            if state == "removable":
                continue
            with self.subTest(answer=answer):
                r, ctx = run_skill({H: answer})
                self.assertEqual(ctx.methods(), ["secret", "GET", "GET"])
                self.assertEqual(states(r), [(H, state)])
                self.assertEqual(r.lines[-1], "This run changed nothing.")

    def test_a_blocked_host_does_not_hold_the_others(self):
        hosts = ",".join([H3, H, H2])
        r, ctx = run_skill({H3: records(record(H3, comment="mine")),
                            H: [records(record()), records()], H2: records()},
                           args=dict(ARGS, hosts=hosts))
        self.assertEqual(states(r), [(H3, "blocked"), (H, "removed"), (H2, "absent")])
        self.assertEqual(deletes(ctx), [GOLDEN_DELETE])
        self.assertEqual(r.status, "blocked")
        self.assertEqual(r.block["outputs"]["removed"], [H])
        self.assertEqual(r.block["outputs"]["deleted"], [H])
        self.assertEqual(r.block["outputs"]["hosts"][0],
                         {"host": H3, "record": "blocked", "differs": ["comment"]})
        self.assertEqual([p["item"] for p in r.block["pending"]], ["record: " + H3])

    def test_nothing_is_removed_when_a_read_fails(self):
        for bad in (common.Completed(6, "", "curl: (6) Could not resolve host"), REFUSED,
                    "not json"):
            with self.subTest(bad=bad):
                r, ctx = run_skill({H: records(record()), H2: bad},
                                   args=dict(ARGS, hosts=H + "," + H2))
                self.assertEqual((r.status, deletes(ctx), states(r)), ("failed", [], []))
                self.assertEqual(r.lines[-1], "This run changed nothing.")
                self.assertEqual(r.block["outputs"]["key"], "ready")

    def test_nothing_is_read_or_removed_without_the_key_or_the_zone(self):
        r, ctx = run_skill({H: records(record())}, secret=unread(base.NOT_FOUND))
        self.assertEqual((r.status, ctx.methods(), r.block["outputs"]),
                         ("unchanged", ["secret"], {"key": "not stored", "hosts": [],
                                                    "removed": [], "deleted": []}))
        r, ctx = run_skill({H: records(record())}, zone=REFUSED)
        self.assertEqual((r.status, ctx.methods(), r.block["outputs"]["key"]),
                         ("unchanged", ["secret", "GET"], "refused"))
        r, ctx = run_skill({H: records(record())}, zone="not json")
        self.assertEqual((r.status, ctx.methods(), r.block["outputs"]["key"]),
                         ("failed", ["secret", "GET"], None))
        self.assertEqual(r.block["mode"], "apply")


class TestArguments(unittest.TestCase):
    def test_invalid_arguments_run_nothing(self):
        six = ",".join("demo-%s-dev.example.dev" % c for c in "abcdef")
        cases = [
            (dict(ARGS, mode="delete"), "mode must be plan or apply."),
            (dict(ARGS, hosts=six), "hosts is not valid: at most 5 hosts in one call."),
            (dict(ARGS, hosts="other-dev.example.dev"), "must begin with demo-"),
            (dict(ARGS, hosts="demo-dev.example.net"), "one label under example.dev"),
            (dict(ARGS, hosts="acme.demo-api-dev.example.dev"), "second label"),
            (dict(ARGS, hosts=H + "," + H), "given twice"),
            (dict(ARGS, hosts="*.example.dev"), "hosts is not valid"),
            (dict(ARGS, project="Demo"), "project is not valid"),
            (dict((k, v) for k, v in ARGS.items() if k != "hosts"), "hosts is missing."),
            (dict((k, v) for k, v in ARGS.items() if k != "secret"), "secret is missing."),
        ]
        for args, sentence in cases:
            with self.subTest(args=args):
                r, ctx = run_skill({H: records(record())}, mode=None, args=args)
                self.assertEqual((r.status, ctx.calls), ("failed", []))
                self.assertIn(sentence, r.lines[0])
                self.assertEqual(r.block["outputs"], {"key": None, "hosts": [], "removed": [],
                                                      "deleted": []})

    def test_five_hosts_are_taken(self):
        five = ["demo-%s-dev.example.dev" % c for c in "abcde"]
        r, ctx = run_skill(dict((h, records()) for h in five), mode="plan",
                           args=dict(ARGS, hosts=",".join(five)))
        self.assertEqual((r.status, len(states(r))), ("unchanged", 5))

    def test_a_delete_the_allowlist_would_refuse_ends_before_any_write(self):
        # A zone whose id the shared module would refuse cannot be reached: read_zone
        # gives no id then. Here the allowlist itself is made to refuse.
        old = common.WRITE_SHAPES[SKILL]
        common.WRITE_SHAPES[SKILL] = []
        try:
            for mode in ("plan", "apply"):
                r, ctx = run_skill({H: records(record())}, mode=mode)
                self.assertEqual((r.status, deletes(ctx)), ("failed", []))
                self.assertIn("cannot be removed with these arguments", r.lines[0])
        finally:
            common.WRITE_SHAPES[SKILL] = old


class TestTheApply(unittest.TestCase):
    def test_removed_only_when_the_name_read_again_has_no_record(self):
        r, ctx = run_skill({H: [records(record()), records()]})
        self.assertEqual((r.status, states(r)), ("removed", [(H, "removed")]))
        self.assertEqual(r.lines, [
            "Removed the record of demo-dev.example.dev: a CNAME to ghs.googlehosted.com, "
            "not proxied, marked aleogr:demo."])
        self.assertEqual(r.block["pending"], [])

    def test_a_delete_answered_as_done_whose_record_is_still_there_is_failed(self):
        for after in (records(record()), records(record(type="A", content="192.0.2.1")),
                      records(record(), record())):
            r, ctx = run_skill({H: [records(record()), after]})
            self.assertEqual((r.status, states(r)), ("failed", [(H, "failed")]))
            self.assertIn("was answered as done, but the name is read back with a record",
                          r.lines[0])
            self.assertEqual(r.block["outputs"]["deleted"], [H])
            self.assertEqual(r.block["outputs"]["removed"], [])

    def test_a_delete_that_cloudflare_refuses(self):
        r, ctx = run_skill({H: [records(record()), records(record())]}, delete=NOT_DONE)
        self.assertEqual((r.status, states(r)), ("failed", [(H, "failed")]))
        self.assertIn("Cloudflare did not remove it", r.lines[0])
        self.assertIn("the secret cloudflare-dns may edit the DNS records of the zone "
                      "example.dev", r.lines[0])
        self.assertNotIn("Authentication error", shown(r))

    def test_a_delete_that_curl_fails(self):
        failed = common.Completed(28, "", "curl: (28) timed out, key %s" % KEY)
        r, ctx = run_skill({H: [records(record()), records(record())]}, delete=failed)
        self.assertEqual((r.status, states(r)), ("failed", [(H, "failed")]))
        self.assertIn("Cloudflare could not be reached", r.lines[0])
        self.assertEqual(ctx.methods(), ["secret", "GET", "GET", "DELETE", "GET"])
        for word in ("curl: (", KEY, "timed out"):
            self.assertNotIn(word, shown(r))

    def test_a_delete_not_answered_as_done_whose_record_is_gone_is_absent(self):
        for delete in (NOT_DONE, "", common.Completed(28, "", "curl: (28)")):
            r, ctx = run_skill({H: [records(record()), records()]}, delete=delete)
            self.assertEqual(states(r), [(H, "absent")])
            self.assertEqual(r.status, "unchanged")
            self.assertEqual(r.block["outputs"]["deleted"], [H])
            self.assertEqual(r.block["outputs"]["removed"], [])
            self.assertIn("has no DNS record any more", r.lines[0])
            self.assertNotIn("This run changed nothing.", r.lines)

    def test_a_name_that_cannot_be_read_again_is_failed(self):
        for after in ("not json", REFUSED, common.Completed(6, "", "curl: (6)")):
            r, ctx = run_skill({H: [records(record()), after]})
            self.assertEqual((r.status, states(r)), ("failed", [(H, "failed")]))
            self.assertIn("the name could not be read again", r.lines[0])

    def test_a_failed_delete_is_that_host_s_and_the_others_go_on(self):
        hosts = ",".join([H, H2])
        r, ctx = run_skill({H: [records(record()), records(record())],
                            H2: [records(record(H2, id=OTHER_ID)), records()]},
                           args=dict(ARGS, hosts=hosts),
                           delete={RECORD_ID: NOT_DONE, OTHER_ID: DONE})
        self.assertEqual(states(r), [(H, "failed"), (H2, "removed")])
        self.assertEqual(r.status, "failed")
        self.assertEqual(r.block["outputs"]["removed"], [H2])
        self.assertEqual(r.block["outputs"]["deleted"], [H, H2])
        self.assertEqual(len(deletes(ctx)), 2)

    def test_the_overall_status(self):
        gone, mine, other = records(), records(record()), records(record(comment="x"))
        cases = [
            ("plan", {H: gone}, "unchanged"), ("plan", {H: mine}, "would-remove"),
            ("plan", {H: other}, "blocked"), ("plan", {H: mine, H2: other}, "blocked"),
            ("plan", {H: mine, H2: gone}, "would-remove"),
            ("apply", {H: gone}, "unchanged"), ("apply", {H: other}, "blocked"),
            ("apply", {H: [mine, gone]}, "removed"),
            ("apply", {H: [mine, gone], H2: gone}, "removed"),
            ("apply", {H: [mine, gone], H2: other}, "blocked"),
            ("apply", {H: [mine, mine], H2: other}, "failed"),
        ]
        for mode, per_host, status in cases:
            with self.subTest(mode=mode, per_host=per_host):
                fixed = {}
                for host, answer in per_host.items():
                    text = answer if isinstance(answer, list) else [answer]
                    fixed[host] = [t.replace(H, host) for t in text]
                r, _ = run_skill(fixed, mode=mode,
                                 args=dict(ARGS, hosts=",".join(sorted(per_host, key=len))))
                self.assertEqual(r.status, status)

    def test_the_items_of_a_host_that_is_blocked(self):
        r, _ = run_skill({H: records(record(type="A", content="192.0.2.1"))})
        self.assertEqual(r.block["pending"], [{
            "item": "record: " + H, "reason": "manual",
            "how": "look at the record of the name demo-dev.example.dev in the DNS zone "
                   "example.dev, in Cloudflare's dashboard, and remove it by hand if it is "
                   "not wanted: the tooling removes only a CNAME to ghs.googlehosted.com, "
                   "not proxied, with the comment aleogr:demo"}])
        self.assertEqual(r.lines[0], "demo-dev.example.dev has a DNS record that is not the "
                         "one the tooling makes (another type, another target). It is not "
                         "removed: look at the record of that name in the DNS zone "
                         "example.dev and remove it by hand if it is not wanted.")
        r, _ = run_skill({H: records(record(comment="aleogr:other"))})
        self.assertIn("Do not remove or change that record", r.block["pending"][0]["how"])
        self.assertIn("has the DNS record of another project", r.lines[0])
        self.assertNotIn("aleogr:other", shown(r))
        self.assertNotIn("192.0.2.1", shown(r))

    def test_the_result_block(self):
        r, _ = run_skill({H: [records(record()), records()]})
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("dns", "cloudflare", "record-remove", "apply", "removed"))
        self.assertEqual(b["outputs"], {"key": "ready",
                                        "hosts": [{"host": H, "record": "removed"}],
                                        "removed": [H], "deleted": [H]})
        self.assertEqual(b["cost"], {"fixed": False,
                                     "notes": "removing a DNS record costs nothing"})
        self.assertEqual((b["resources"], b["pending"]), ([], []))
        r, _ = run_skill({H: records(record())}, mode="plan")
        self.assertEqual(r.block["outputs"]["hosts"], [{"host": H, "record": "removable"}])
        self.assertEqual(r.lines, [
            "A run with mode=apply would remove the record of demo-dev.example.dev: a CNAME "
            "to ghs.googlehosted.com, not proxied, marked aleogr:demo."])


class TestTheCommand(unittest.TestCase):
    def test_the_command_has_both_modes(self):
        command = os.path.join(base.ROOT, "bin", PLUGIN)
        for extra in ([], ["plan"], ["apply"]):
            p = subprocess.run([command, "--has", SKILL] + extra, stdin=subprocess.DEVNULL,
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            self.assertEqual(p.returncode, 0)


if __name__ == "__main__":
    unittest.main()

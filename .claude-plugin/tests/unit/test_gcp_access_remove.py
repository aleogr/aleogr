"""Unit tests of gcp_access-remove: its golden command (never `--all`), its gates (no
write unless mode=apply, and the reads hold), that the account that runs it is refused
before any policy is read, a service that does not exist, each service by itself, and
that the block holds no e-mail.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (so each command passes the real allowlists); only execute(), the place a
command runs, is replaced: it answers by the longest prefix of the command and records
the writes. No provider command runs. The scenarios access-remove-* cover the rest, in
the direct mode.
"""

import json
import os
import subprocess
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_access-remove"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

PID = "aleogr-dev-demo-ab12"
PERSON = "demo-user@example.com"
OWNER = "owner@example.com"
ARGS = {"projectId": PID, "project": "demo", "region": "us-central1", "components": "web,api",
        "person": PERSON, "mode": "apply"}
# The one write, word for word, as the plan of stage 6.1a gives it.
GOLDEN_REMOVE = ("gcloud iap web remove-iam-policy-binding --resource-type=cloud-run "
                 "--service=demo-web --region=us-central1 --project=%s "
                 "--member=user:%s --role=roles/iap.httpsResourceAccessor "
                 "--condition=None --quiet" % (PID, PERSON))
ACCOUNT = "config get-value account"
DENIED = common.Completed(1, "", "ERROR: PERMISSION_DENIED: secret-text")
MISSING = common.Completed(1, "", "ERROR: (gcloud.run.services.describe) Cannot find service "
                           "[demo-web]")


def ok(obj):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def login(*members, **kw):
    b = {"role": kw.get("role", "roles/iap.httpsResourceAccessor"), "members": list(members)}
    if kw.get("condition"):
        b["condition"] = {"title": kw["condition"], "expression": "true"}
    return {"bindings": [b]}


def policy_key(service):
    return "iap web get-iam-policy --resource-type=cloud-run --service=%s" % service


def remove_key(service):
    return "iap web remove-iam-policy-binding --resource-type=cloud-run --service=%s" % service


BOTH = login("user:" + PERSON, "user:" + OWNER)
ONLY_OWNER = login("user:" + OWNER)


def answers(web=None, api=None, **over):
    """The person is on the list of web and not on api's; a removal on web ends well and
    the policy read after it no longer names the person."""
    a = {
        ACCOUNT: ok(OWNER + "\n"),
        "run services describe demo-web": ok("demo-web\n"),
        "run services describe demo-api": ok("demo-api\n"),
        policy_key("demo-web"): web if web is not None else [ok(BOTH), ok(ONLY_OWNER)],
        policy_key("demo-api"): api if api is not None else ok(ONLY_OWNER),
        remove_key("demo-web"): ok("Updated IAM policy.\n"),
        remove_key("demo-api"): ok("Updated IAM policy.\n"),
    }
    a.update(over)
    return a


class FakeContext(common.Context):
    def __init__(self, args, table, read_only=False):
        mode = args.get("mode") or skill.DEFAULT_MODE
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill,
                                mode if mode in ("plan", "apply") else "plan", args,
                                read_only=read_only)
        self.table = {k: list(v) if isinstance(v, list) else v for k, v in table.items()}
        self.ran = []
        self.writes = []

    def execute(self, argv, timeout=None, bearer=None):
        line = " ".join(argv[1:])
        self.ran.append(line)
        if common.read_refusal(argv) is not None:
            # Reached only through ctx.write, after the allowlist of writes accepted argv.
            self.writes.append(" ".join(argv))
        best = None
        for prefix in self.table:
            if line.startswith(prefix) and (best is None or len(prefix) > len(best)):
                best = prefix
        if best is None:
            return common.Completed(1, "", "ERROR: no answer")
        v = self.table[best]
        if isinstance(v, list):
            return v.pop(0) if len(v) > 1 else v[0]
        return v


def run(table=None, read_only=False, **over):
    args = dict(ARGS, **over)
    args = {k: v for k, v in args.items() if v is not None}
    ctx = FakeContext(args, table if table is not None else answers(), read_only=read_only)
    return skill.run(dict(args), ctx), ctx


def outputs(r):
    return r.block["outputs"]


def block_text(r):
    return json.dumps(r.block)


class TestGolden(unittest.TestCase):
    def test_the_removal_as_the_plan_writes_it(self):
        r, ctx = run()
        self.assertEqual(ctx.writes, [GOLDEN_REMOVE])
        self.assertEqual(GOLDEN_REMOVE.split(" "), [
            "gcloud", "iap", "web", "remove-iam-policy-binding", "--resource-type=cloud-run",
            "--service=demo-web", "--region=us-central1", "--project=aleogr-dev-demo-ab12",
            "--member=user:demo-user@example.com", "--role=roles/iap.httpsResourceAccessor",
            "--condition=None", "--quiet"])
        self.assertEqual(r.status, "updated")
        self.assertEqual(ctx.writes_run, [GOLDEN_REMOVE])

    def test_it_is_this_skill_s_only_write_and_no_other_skill_s(self):
        argv = GOLDEN_REMOVE.split(" ")
        self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))
        self.assertEqual(len(common.WRITE_SHAPES[SKILL]), 1)
        for other in ("gcp_access-grant", "gcp_deploy-setup", "gcp_address-remove",
                      "project-access", "project-apply"):
            self.assertIsNotNone(common.write_refusal(other, argv, root=ROOT), other)
        self.assertIsNotNone(common.read_refusal(argv, PLUGIN))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        self.assertEqual(code.count("ctx.write("), 1)
        for word in ('"--all"', "add-iam-policy-binding", "set-iam-policy",
                     "ctx.run(", "subprocess", "os.environ", "print(", "c.err"):
            self.assertNotIn(word, code, word)

    def test_the_order_of_the_commands(self):
        _, ctx = run()
        self.assertEqual([line.split(" --")[0] for line in ctx.ran], [
            "config get-value account", "run services describe demo-web",
            "run services describe demo-api", "iap web get-iam-policy",
            "iap web get-iam-policy", "iap web remove-iam-policy-binding",
            "iap web get-iam-policy"])

    def test_the_block(self):
        r, _ = run()
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("cloud", "gcp", "access-remove", "apply", "updated"))
        self.assertEqual(b["outputs"], {"removed": ["web"], "absent": ["api"], "missing": [],
                                        "failed": [], "people": {"web": 1, "api": 1}})
        self.assertEqual(b["pending"], [])
        self.assertEqual([x["name"] for x in b["resources"]], ["demo-web", "demo-api"])
        self.assertEqual(b["cost"], {"fixed": False,
                                     "notes": "taking a person off the login has no cost"})
        self.assertNotIn("@", block_text(r))
        self.assertEqual(r.lines, [
            "There is no cost: taking a person off the login costs nothing.",
            "demo-user@example.com was removed from the service demo-web by this run.",
            "demo-user@example.com is not on the list of the service demo-api.",
            "The service demo-web still lets in 1 person.",
            "The service demo-api still lets in 1 person.",
            skill.SEEN_LINE, skill.UNDO_LINE])


class TestGates(unittest.TestCase):
    def test_a_plan_writes_nothing(self):
        for mode in ("plan", None):
            r, ctx = run(mode=mode)
            self.assertEqual(ctx.writes, [])
            self.assertEqual((r.status, r.block["mode"]), ("would-update", "plan"))
            self.assertEqual(outputs(r), {"removed": ["web"], "absent": ["api"], "missing": [],
                                          "failed": [], "people": {"web": 2, "api": 1}})
            self.assertIn("demo-user@example.com would be removed from the service demo-web.",
                          r.lines)
            self.assertIn("The service demo-web lets in 2 people.", r.lines)
            self.assertIn("This plan changed nothing.", r.lines)
            self.assertNotIn("@", block_text(r))

    def test_read_only_cannot_write(self):
        ctx = FakeContext(dict(ARGS), answers(), read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(ARGS), ctx)
        self.assertEqual(ctx.writes, [])

    def test_nobody_to_remove(self):
        for mode in ("plan", "apply"):
            r, ctx = run(answers(web=ok(ONLY_OWNER)), mode=mode)
            self.assertEqual((r.status, ctx.writes), ("unchanged", []))
            self.assertEqual(outputs(r)["absent"], ["web", "api"])
            self.assertEqual(outputs(r)["removed"], [])
            self.assertNotIn(skill.COST_LINE, r.lines)
            self.assertNotIn(skill.UNDO_LINE, r.lines)

    def test_a_failed_read_ends_before_any_write(self):
        cases = [{"run services describe demo-api": DENIED}, {policy_key("demo-api"): DENIED},
                 {policy_key("demo-api"): ok("not json")}, {policy_key("demo-api"): ok("[]")}]
        for over in cases:
            with self.subTest(over=over):
                r, ctx = run(answers(**over))
                self.assertEqual((r.status, ctx.writes), ("failed", []))
                self.assertIn("could not be read; nothing was changed", r.lines[0])
                self.assertNotIn("secret-text", common.render_answer(r))

    def test_a_removal_the_allowlist_would_refuse_ends_before_any_write(self):
        old = common.WRITE_SHAPES[SKILL]
        common.WRITE_SHAPES[SKILL] = []
        try:
            for mode in ("plan", "apply"):
                r, ctx = run(mode=mode)
                self.assertEqual((r.status, ctx.writes), ("failed", []))
                self.assertEqual(r.lines, [skill.UNUSABLE])
        finally:
            common.WRITE_SHAPES[SKILL] = old


class TestTheAccountThatRunsIt(unittest.TestCase):
    def test_refused_before_any_other_read_in_any_case_of_letters(self):
        for account in (PERSON, PERSON.upper(), "Demo-User@Example.com", " " + PERSON + " \n"):
            for mode in ("plan", "apply"):
                with self.subTest(account=account, mode=mode):
                    r, ctx = run(answers(**{ACCOUNT: ok(account + "\n")}), mode=mode)
                    self.assertEqual((r.status, ctx.ran, ctx.writes),
                                     ("failed", [ACCOUNT], []))
                    self.assertEqual(r.lines, [skill.SELF_REFUSED])
                    self.assertNotIn("@", block_text(r))
        r, ctx = run(answers(**{ACCOUNT: ok(OWNER + "\n")}), person=OWNER.upper())
        self.assertEqual((r.status, ctx.ran), ("failed", [ACCOUNT]))

    def test_an_account_that_cannot_be_read_ends_the_run(self):
        for answer in (ok(""), ok("\n"), DENIED, common.Completed(0, "", "(unset)\n")):
            r, ctx = run(answers(**{ACCOUNT: answer}))
            self.assertEqual((r.status, ctx.ran, ctx.writes), ("failed", [ACCOUNT], []))
            self.assertEqual(r.lines, [skill.ACCOUNT_UNREADABLE])

    def test_another_account_and_a_service_account_go_on(self):
        for account in (OWNER, "ci@aleogr-dev-demo-ab12.iam.gserviceaccount.com",
                        "demo-user@example.org", "xdemo-user@example.com"):
            r, _ = run(answers(**{ACCOUNT: ok(account + "\n")}))
            self.assertEqual(r.status, "updated")


class TestAServiceThatDoesNotExist(unittest.TestCase):
    def test_left_out_and_named_never_failed(self):
        r, ctx = run(answers(**{"run services describe demo-api": MISSING}))
        self.assertEqual(r.status, "updated")
        self.assertEqual(outputs(r), {"removed": ["web"], "absent": [], "missing": ["api"],
                                      "failed": [], "people": {"web": 1}})
        self.assertEqual(r.lines[0], "The service of the component api (demo-api) does not "
                         "exist in us-central1: there is nothing to remove there.")
        self.assertFalse([line for line in ctx.ran if "--service=demo-api" in line])
        self.assertEqual([x["name"] for x in r.block["resources"]], ["demo-web"])

    def test_every_service_missing(self):
        for mode in ("plan", "apply"):
            r, ctx = run(answers(**{"run services describe demo-api": MISSING,
                                    "run services describe demo-web": MISSING}), mode=mode)
            self.assertEqual((r.status, ctx.writes), ("unchanged", []))
            self.assertEqual(outputs(r), {"removed": [], "absent": [], "missing": ["web", "api"],
                                          "failed": [], "people": {}})
            self.assertFalse([line for line in ctx.ran if line.startswith("iap")])


class TestWhoIsOnTheList(unittest.TestCase):
    def test_only_the_unconditional_binding_of_the_role(self):
        not_on_it = [
            login("user:" + PERSON, role="roles/run.invoker"),
            login("user:" + PERSON, condition="until friday"),
            login("group:" + PERSON), login("serviceAccount:" + PERSON),
            login("user:x" + PERSON), login("user:" + PERSON + ".br"), {"bindings": []}, {},
        ]
        for policy in not_on_it:
            with self.subTest(policy=policy):
                r, ctx = run(answers(web=ok(policy)))
                self.assertEqual((r.status, ctx.writes), ("unchanged", []))
                self.assertEqual(outputs(r)["absent"], ["web", "api"])

    def test_a_conditional_binding_is_said_and_left(self):
        policy = {"bindings": login("user:" + PERSON, condition="until friday")["bindings"]
                  + BOTH["bindings"]}
        after = {"bindings": login("user:" + PERSON, condition="until friday")["bindings"]
                 + ONLY_OWNER["bindings"]}
        r, ctx = run(answers(web=[ok(policy), ok(after)]))
        self.assertEqual((r.status, ctx.writes), ("updated", [GOLDEN_REMOVE]))
        self.assertIn("A conditional binding of the service demo-web also names the person: "
                      "it is not removed here.", r.lines)
        self.assertNotIn("until friday", common.render_answer(r))

    def test_the_member_is_written_as_the_policy_spells_it(self):
        spelled = "user:Demo-User@Example.com"
        r, ctx = run(answers(web=[ok(login(spelled, "user:" + OWNER)), ok(ONLY_OWNER)]))
        self.assertEqual(ctx.writes, [GOLDEN_REMOVE.replace("user:" + PERSON, spelled)])
        self.assertEqual(outputs(r)["removed"], ["web"])

    def test_two_spellings_are_both_removed(self):
        spelled = "user:Demo-User@example.com"
        r, ctx = run(answers(web=[ok(login(spelled, "user:" + PERSON)), ok(ONLY_OWNER)]))
        self.assertEqual(ctx.writes, [GOLDEN_REMOVE.replace("user:" + PERSON, spelled),
                                      GOLDEN_REMOVE])
        self.assertEqual(r.status, "updated")

    def test_people_are_counted_as_the_listing_counts_them(self):
        policy = {"bindings": [
            {"role": skill.ACCESSOR, "members": ["user:" + OWNER, "group:team@example.com",
                                                 "domain:example.com"]},
            {"role": skill.ACCESSOR, "members": ["user:late@example.com"],
             "condition": {"title": "t", "expression": "true"}},
            {"role": "roles/run.invoker", "members": ["user:other@example.com"]}]}
        r, _ = run(answers(web=ok(policy)), mode="plan")
        self.assertEqual(outputs(r)["people"], {"web": 3, "api": 1})


class TestEachServiceByItself(unittest.TestCase):
    def both_listed(self, **over):
        return answers(api=[ok(BOTH), ok(ONLY_OWNER)], **over)

    def test_a_removal_that_fails_does_not_hold_the_others(self):
        r, ctx = run(self.both_listed(web=ok(BOTH), **{remove_key("demo-web"): DENIED}))
        self.assertEqual(len(ctx.writes), 2)
        self.assertEqual(r.status, "failed")
        self.assertEqual(outputs(r), {"removed": ["api"], "absent": [], "missing": [],
                                      "failed": ["web"], "people": {"web": 2, "api": 1}})
        self.assertIn(skill.REMOVE_FAILED % "demo-web", r.lines)
        self.assertIn("demo-user@example.com was removed from the service demo-api by this "
                      "run.", r.lines)
        self.assertEqual(r.block["pending"], [{
            "item": "web: access", "reason": "The removal was refused.",
            "how": "/aleogr-cloud-gcp:gcp_access-remove projectId=aleogr-dev-demo-ab12 "
                   "project=demo region=us-central1 components=web person=<e-mail> "
                   "mode=apply"}])
        self.assertNotIn("@", block_text(r).replace("<e-mail>", ""))
        self.assertNotIn("secret-text", common.render_answer(r))

    def test_a_removal_that_ran_and_is_read_back_with_the_person(self):
        r, _ = run(answers(web=ok(BOTH)))
        self.assertEqual((r.status, outputs(r)["removed"], outputs(r)["failed"]),
                         ("failed", [], ["web"]))
        self.assertIn(skill.STILL_THERE % "demo-web", r.lines)
        self.assertEqual(r.block["pending"][0]["reason"], skill.REASON_STILL)

    def test_a_policy_that_cannot_be_read_back(self):
        r, _ = run(answers(web=[ok(BOTH), DENIED]))
        self.assertEqual((r.status, outputs(r)["failed"]), ("failed", ["web"]))
        self.assertEqual(outputs(r)["people"], {"web": None, "api": 1})
        self.assertIn(skill.NOT_CONFIRMED % "demo-web", r.lines)
        self.assertEqual(r.block["pending"][0]["reason"], skill.REASON_UNREAD)

    def test_a_removal_that_failed_but_whose_person_is_gone_is_not_this_run_s(self):
        r, _ = run(answers(**{remove_key("demo-web"): DENIED}))
        self.assertEqual((r.status, outputs(r)["removed"], outputs(r)["absent"],
                          outputs(r)["failed"]), ("unchanged", [], ["api", "web"], []))
        self.assertIn("demo-user@example.com is not on the list of the service demo-web any "
                      "more, though the removal of this run did not end well.", r.lines)
        self.assertNotIn("This run changed nothing.", r.lines)


class TestArguments(unittest.TestCase):
    def refused(self, sentence, **over):
        r, ctx = run(**over)
        self.assertEqual((r.status, ctx.ran), ("failed", []), over)
        self.assertIn(sentence, r.lines)
        self.assertEqual(outputs(r), {"removed": [], "absent": [], "missing": [], "failed": [],
                                      "people": None})

    def test_each_argument_is_required(self):
        for name in ("projectId", "project", "region", "components"):
            self.refused("%s is missing." % name, **{name: None})
        self.refused("person is missing.", person=None)

    def test_list_is_not_an_argument(self):
        self.refused(skill.NO_LIST, list="yes")
        self.refused(skill.NO_LIST, list="yes", person=None)

    def test_one_person_only(self):
        grant = skill.G
        for person in ("allUsers", "allAuthenticatedUsers", "team", "example.com",
                       "user:demo-user@example.com", "a@b.com,c@d.com", "a b@example.com",
                       "demo-web@aleogr-dev-demo-ab12.iam.gserviceaccount.com",
                       "x@DEMO.IAM.GSERVICEACCOUNT.COM", "group:team@example.com", "@", ""):
            with self.subTest(person=person):
                r, ctx = run(person=person)
                self.assertEqual((r.status, ctx.ran), ("failed", []))
                if person:
                    self.assertIn(grant.PERSON_RULE, r.lines)

    def test_the_other_arguments(self):
        self.refused("mode must be plan or apply.", mode="remove")
        self.refused("projectId is not a GCP project id.", projectId="Demo")
        self.refused("region is not a Google Cloud region name (such as us-central1).",
                     region="us")
        self.refused("components must be names separated by , with no empty name.",
                     components="web,")
        self.refused("component web is given twice.", components="web,web")


class TestTheCommand(unittest.TestCase):
    def test_the_command_has_both_modes(self):
        command = os.path.join(ROOT, "bin", PLUGIN)
        for extra in ([], ["plan"], ["apply"]):
            p = subprocess.run([command, "--has", SKILL] + extra, stdin=subprocess.DEVNULL,
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            self.assertEqual(p.returncode, 0)


if __name__ == "__main__":
    unittest.main()

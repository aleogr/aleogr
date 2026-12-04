"""Unit tests of gcp_deploy-remove: its golden writes (the two deletes, argument for
argument, and that they are this skill's only), what makes a service and an account
removable, the database's account kept, the read after each delete, the status of the
whole, the refusals of arguments, and that nothing of gcloud's answer is printed. The
scenarios deploy-remove-* cover the rest, in the direct mode.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (so each command passes the real allowlists); only execute() is replaced: it
answers each command from a list and records the writes. No provider command runs.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402
import test_gcp_deploy_list as L  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_deploy-remove"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P, R = L.P, L.R
SHARED = "demo-shared-1"
CI = "demo-ci@%s.iam.gserviceaccount.com" % P
# With mode=apply an account is removed only with the shared project given (M3).
ARGS = {"projectId": P, "project": "demo", "region": R, "components": "old",
        "ciAccount": CI, "sharedProjectId": SHARED, "mode": "apply"}
ok, err, svc = L.ok, L.err, L.svc
NOT_FOUND = err("(gcloud.run.services.describe) Cannot find service [demo-old]")
DENIED = err("(gcloud.x) PERMISSION_DENIED: secret-text")
SERVICE_POLICY = {"bindings": [{"role": "roles/run.developer",
                                "members": ["serviceAccount:" + CI]}]}
ACCOUNT_POLICY = {"bindings": [{"role": "roles/iam.serviceAccountUser",
                                "members": ["serviceAccount:" + CI]}], "etag": "x"}


def account(c="old"):
    return "demo-%s@%s.iam.gserviceaccount.com" % (c, P)


def describe(c="old"):
    return ("gcloud run services describe demo-%s --project=%s --region=%s --format=json"
            % (c, P, R))


def service_policy(c="old"):
    return L.policy_line("demo-" + c)


def listing(c="old"):
    return ("gcloud iam service-accounts list --project=%s --filter=email=%s --format=json"
            % (P, account(c)))


def account_policy(c="old"):
    return ("gcloud iam service-accounts get-iam-policy %s --project=%s --format=json"
            % (account(c), P))


SHARED_POLICY = "gcloud projects get-iam-policy %s --format=json" % SHARED
SERVICES = "gcloud run services list --region=%s --project=%s --format=json" % (R, P)


def delete_service(c="old"):
    # The write, word for word, as the plan of stage 6.1b gives it.
    return "gcloud run services delete demo-%s --region=%s --project=%s --quiet" % (c, R, P)


def delete_account(c="old"):
    return "gcloud iam service-accounts delete %s --project=%s --quiet" % (account(c), P)


def listed(c="old"):
    return ok([{"email": account(c), "disabled": False, "projectId": P}])


class FakeContext(common.Context):
    def __init__(self, args, answers, read_only=False):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill,
                                args.get("mode") or skill.DEFAULT_MODE, args,
                                read_only=read_only)
        self.answers = dict((k, list(v)) for k, v in answers.items())
        self.ran = []
        self.writes = []

    def execute(self, argv, timeout=None, bearer=None):
        line = " ".join(argv)
        self.ran.append(line)
        if common.read_refusal(argv) is not None:
            self.writes.append(line)
        answers = self.answers.get(line)
        if not answers:
            return err("no answer")
        return answers.pop(0) if len(answers) > 1 else answers[0]


def component(c="old", service=None, gone=True, acc=True, acc_policy=None, delete_ok=True,
              acc_gone=True, closed=True):
    """The answers of one component: its service (None: absent), then its account."""
    a = {}
    if service is None:
        a[describe(c)] = [NOT_FOUND]
    else:
        a[describe(c)] = [ok(service), NOT_FOUND if gone else ok(service)]
        a[service_policy(c)] = [ok(SERVICE_POLICY)]
        a[delete_service(c)] = [ok("") if delete_ok else DENIED]
    # The shared project's policy, holding no role of the account, and the project's
    # services, none other running as it: a test that needs others sets its own.
    a[SHARED_POLICY] = [ok({"bindings": []})]
    a[SERVICES] = [ok([service or svc("demo-" + c)])]
    if acc:
        a[listing(c)] = [listed(c), ok([]) if acc_gone else listed(c)]
        a[account_policy(c)] = [ok(acc_policy if acc_policy is not None else ACCOUNT_POLICY)]
        a[delete_account(c)] = [ok("")]
    else:
        a[listing(c)] = [ok([])]
    return a


def run(answers, **over):
    args = {k: v for k, v in dict(ARGS, **over).items() if v is not None}
    ctx = FakeContext(args, answers)
    return skill.run(dict(args), ctx), ctx


def out(r):
    return r.block["outputs"]


def entry(r, c="old"):
    return [e for e in out(r)["components"] if e["component"] == c][0]


def text_of(r):
    return common.render_answer(r)


class TestTheGoldenDeletes(unittest.TestCase):
    def test_the_deletes_argument_for_argument_and_in_order(self):
        r, ctx = run(component(service=svc("demo-old")))
        self.assertEqual(ctx.writes, [delete_service(), delete_account()])
        self.assertEqual(ctx.ran, [describe(), service_policy(), listing(), account_policy(),
                                   SHARED_POLICY, SERVICES, delete_service(), describe(),
                                   delete_account(), listing()])
        self.assertEqual(skill.service_delete_command(P, R, "demo-old"),
                         delete_service().split(" "))
        self.assertEqual(skill.account_delete_command(P, account()),
                         delete_account().split(" "))
        self.assertEqual(r.status, "removed")
        self.assertEqual(entry(r), {"component": "old", "service": "removed",
                                    "account": "removed", "state": "removed"})
        self.assertEqual(out(r)["removed"], ["old"])
        self.assertEqual(r.lines, [skill.SERVICE_REMOVED % "demo-old",
                                   skill.ACCOUNT_REMOVED % "old"])

    def test_they_are_this_skill_s_only_writes(self):
        for line in (delete_service(), delete_account()):
            argv = line.split(" ")
            self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))
            for other in ("gcp_deploy-setup", "gcp_deploy-describe", "gcp_deploy-list",
                          "gcp_address-remove", "gcp_access-remove", "project-apply"):
                self.assertEqual(common.write_refusal(other, argv, root=ROOT),
                                 "gcloud ... delete")
            self.assertIsNotNone(common.read_refusal(argv, PLUGIN))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        self.assertEqual(code.count("ctx.write("), 2)
        for word in ("ctx.run(", "subprocess", "os.environ", "print(", "c.err", '"update"',
                     '"create"', "describe\", account"):
            self.assertNotIn(word, code, word)

    def test_the_plan_writes_nothing(self):
        r, ctx = run(component(service=svc("demo-old")), mode=None)
        self.assertEqual(ctx.writes, [])
        self.assertEqual((r.status, r.block["mode"]), ("would-remove", "plan"))
        self.assertEqual(entry(r), {"component": "old", "service": "removable",
                                    "account": "removable", "state": "removable"})
        self.assertEqual(out(r)["removable"], ["old"])
        self.assertEqual(r.lines, [skill.SERVICE_WOULD % "demo-old",
                                   skill.ACCOUNT_WOULD % "old"])

    def test_read_only_refuses_the_deletes(self):
        args = dict(ARGS)
        ctx = FakeContext(args, component(service=svc("demo-old")), read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(args), ctx)
        self.assertEqual(ctx.writes, [])


class TestTheService(unittest.TestCase):
    def test_not_the_tooling_s_is_blocked_and_its_account_not_read(self):
        for service in (svc("demo-old", environment="hom"), svc("demo-old", component="web"),
                        svc("demo-old", account="demo-web@%s.iam.gserviceaccount.com" % P),
                        svc("demo-old", project="other")):
            with self.subTest(service=service["metadata"]):
                r, ctx = run(component(service=service))
                self.assertEqual(ctx.ran, [describe()])
                self.assertEqual((r.status, entry(r)), ("blocked", {
                    "component": "old", "service": "blocked", "account": None,
                    "state": "blocked", "reason": "not-tooling"}))
                self.assertIn(skill.NOT_TOOLING_LINE % "demo-old", r.lines)

    def test_a_describe_of_another_name_is_a_failed_read(self):
        r, ctx = run(component(service=svc("demo-web")))
        self.assertEqual((r.status, ctx.writes), ("failed", []))

    def test_not_closed_is_blocked(self):
        open_ = svc("demo-old")
        open_["metadata"]["annotations"] = {"run.googleapis.com/invoker-iam-disabled": "true"}
        half = svc("demo-old")
        half["metadata"]["annotations"]["run.googleapis.com/invoker-iam-disabled"] = "true"
        for service, policy in ((open_, SERVICE_POLICY), (half, SERVICE_POLICY),
                                (svc("demo-old"), {"bindings": [
                                    {"role": "roles/run.invoker",
                                     "members": ["allAuthenticatedUsers"]}]})):
            with self.subTest(service=service["metadata"], policy=policy):
                a = component(service=service)
                a[service_policy()] = [ok(policy)]
                r, ctx = run(a)
                self.assertEqual(ctx.writes, [])
                self.assertEqual((entry(r)["service"], entry(r)["reason"]),
                                 ("blocked", "not-closed"))

    def test_a_failed_read_holds_its_component_only(self):
        for answers in ({describe(): [DENIED]},
                        {describe(): [ok("not json")]},
                        {describe(): [ok(svc("demo-old"))], service_policy(): [DENIED]}):
            with self.subTest(answers=list(answers)):
                a = component("new", service=svc("demo-new"))
                a.update(answers)
                r, ctx = run(a, components="old,new")
                self.assertEqual(r.status, "failed")
                self.assertEqual(entry(r), {"component": "old", "service": None,
                                            "account": None, "state": "failed"})
                self.assertEqual(entry(r, "new")["state"], "removed")
                self.assertEqual(ctx.writes, [delete_service("new"), delete_account("new")])
                self.assertNotIn("secret-text", text_of(r))


class TestTheAccount(unittest.TestCase):
    def test_absent_by_the_filtered_list_never_by_its_describe(self):
        r, ctx = run(component(service=None, acc=False))
        self.assertEqual(ctx.ran, [describe(), listing()])
        self.assertEqual((r.status, entry(r)), ("unchanged", {
            "component": "old", "service": "absent", "account": "absent",
            "state": "unchanged"}))
        self.assertIn("This run changed nothing.", r.lines)
        self.assertFalse(any("service-accounts describe" in line for line in ctx.ran))

    def test_the_service_absent_and_the_account_left_is_removed(self):
        # With the shared project given and read, holding no role of the account, and its
        # database user gone (usersGone).
        a = component(service=None)
        a[SHARED_POLICY] = [ok({"bindings": []})]
        r, ctx = run(a, sharedProjectId=SHARED, usersGone="old")
        self.assertEqual(ctx.writes, [delete_account()])
        self.assertEqual(entry(r), {"component": "old", "service": "absent",
                                    "account": "removed", "state": "removed"})

    def test_the_service_absent_without_users_gone_keeps_the_account(self):
        # Its database user may still be on the shared instance: the account stays.
        for over in ({}, {"usersGone": ""}):
            for mode in ("plan", "apply"):
                with self.subTest(mode=mode, over=over):
                    a = component(service=None)
                    a[SHARED_POLICY] = [ok({"bindings": []})]
                    r, ctx = run(a, mode=mode, **over)
                    self.assertEqual(ctx.writes, [])
                    self.assertEqual(entry(r), {
                        "component": "old", "service": "absent", "account": "kept-database",
                        "state": "unchanged", "note": skill.KEPT_DATABASE_LINE % "old"})
                    self.assertEqual(skill.KEPT_DATABASE_LINE % "old",
                                     "The account of old stays until its database user is "
                                     "removed.")

    def test_users_gone_never_overrides_a_role_or_the_own_policy(self):
        a = component(service=None)
        a[SHARED_POLICY] = [ok({"bindings": [
            {"role": "roles/cloudsql.client", "members": ["serviceAccount:" + account()]}]})]
        r, ctx = run(a, usersGone="old")
        self.assertEqual((ctx.writes, entry(r)["account"]), ([], "kept-database"))
        a = component(service=None, acc_policy={"bindings": [
            {"role": "roles/owner", "members": ["user:someone@example.com"]}]})
        a[SHARED_POLICY] = [ok({"bindings": []})]
        r, ctx = run(a, usersGone="old")
        self.assertEqual((ctx.writes, entry(r)["account"]), ([], "kept"))
        r, ctx = run(component(service=None), usersGone="old", sharedProjectId=None)
        self.assertEqual((ctx.writes, entry(r)["account"]), ([], "kept-database"))

    def test_users_gone_does_not_touch_a_service_s_db_user(self):
        a = component(service=svc("demo-old", env=[("DB_USER", "u")]))
        r, ctx = run(a, usersGone="old")
        self.assertEqual(entry(r)["account"], "kept-database")

    def test_the_service_absent_without_the_shared_project_keeps_the_account(self):
        # Its DB_USER can no longer be seen: a second run that lacks the shared project
        # never removes a database component's account.
        for mode in ("plan", "apply"):
            with self.subTest(mode=mode):
                r, ctx = run(component(service=None), mode=mode, sharedProjectId=None)
                self.assertEqual(ctx.writes, [])
                self.assertEqual(entry(r), {
                    "component": "old", "service": "absent", "account": "kept-database",
                    "state": "unchanged", "note": skill.KEPT_DATABASE_LINE % "old"})
                self.assertEqual(r.status, "unchanged")
                self.assertIn(skill.KEPT_DATABASE_LINE % "old", r.lines)

    def test_removable_policies(self):
        for policy in ({}, {"etag": "x"}, {"bindings": []}, ACCOUNT_POLICY):
            with self.subTest(policy=policy):
                r, ctx = run(component(service=svc("demo-old"), acc_policy=policy))
                self.assertEqual(entry(r)["account"], "removed")

    def test_anything_else_is_kept(self):
        user = "roles/iam.serviceAccountUser"
        for bindings in (
                [{"role": user, "members": ["serviceAccount:" + CI, "user:a@example.com"]}],
                [{"role": user, "members": ["user:a@example.com"]}],
                [{"role": "roles/iam.serviceAccountTokenCreator",
                  "members": ["serviceAccount:" + CI]}],
                [{"role": user, "members": ["serviceAccount:" + CI],
                  "condition": {"expression": "true"}}],
                [{"role": user, "members": ["serviceAccount:" + CI]},
                 {"role": user, "members": ["serviceAccount:" + CI]}],
                [{"role": user, "members": ["serviceAccount:demo-ci@other-pro-1.iam."
                                            "gserviceaccount.com"]}]):
            with self.subTest(bindings=bindings):
                r, ctx = run(component(service=svc("demo-old"),
                                       acc_policy={"bindings": bindings}))
                self.assertEqual(ctx.writes, [delete_service()])
                self.assertEqual(entry(r), {"component": "old", "service": "removed",
                                            "account": "kept", "state": "removed",
                                            "note": skill.KEPT_LINE % "old"})
                self.assertIn(skill.KEPT_LINE % "old", r.lines)

    def test_a_database_component_s_account_is_kept(self):
        db = svc("demo-old", env=[("DB_USER", "u")])
        r, ctx = run(component(service=db))
        self.assertEqual(ctx.writes, [delete_service()])
        self.assertEqual(entry(r)["account"], "kept-database")
        self.assertEqual(entry(r)["note"], skill.KEPT_DATABASE_LINE % "old")

    def test_a_role_on_the_shared_project_is_a_database_s(self):
        shared = {"bindings": [{"role": "roles/cloudsql.client",
                                "members": ["serviceAccount:" + account()]}]}
        a = component(service=svc("demo-old"))
        a[SHARED_POLICY] = [ok(shared)]
        r, ctx = run(a, sharedProjectId=SHARED)
        self.assertEqual(entry(r)["account"], "kept-database")
        self.assertEqual(ctx.writes, [delete_service()])
        self.assertNotIn(SHARED, text_of(r))
        # Another member's role there does not hold this account.
        a[SHARED_POLICY] = [ok({"bindings": [{"role": "roles/cloudsql.client", "members": [
            "serviceAccount:" + account("web")]}]})]
        r, ctx = run(a, sharedProjectId=SHARED)
        self.assertEqual(entry(r)["account"], "removed")

    def test_the_shared_policy_unread_keeps_every_account_and_is_read_once(self):
        for answer in (DENIED, ok("not json"), ok([])):
            with self.subTest(answer=answer):
                a = component(service=svc("demo-old"))
                a.update(component("new", service=svc("demo-new")))
                a[SHARED_POLICY] = [answer]
                r, ctx = run(a, sharedProjectId=SHARED, components="old,new")
                self.assertEqual(ctx.ran.count(SHARED_POLICY), 1)
                self.assertEqual([entry(r, c)["account"] for c in ("old", "new")],
                                 ["kept-database", "kept-database"])
                self.assertEqual(ctx.writes, [delete_service(), delete_service("new")])

    def test_an_empty_answer_decides_no_delete(self):
        a = component(service=svc("demo-old"))
        a[account_policy()] = [ok("")]
        r, ctx = run(a)
        self.assertEqual((entry(r)["state"], ctx.writes), ("failed", []))
        a = component(service=svc("demo-old"))
        a[SHARED_POLICY] = [ok("")]
        r, ctx = run(a, sharedProjectId=SHARED)
        self.assertEqual(entry(r)["account"], "kept-database")
        self.assertEqual(ctx.writes, [delete_service()])

    def test_the_shared_policy_is_not_read_without_an_account(self):
        a = component(service=svc("demo-old"), acc=False)
        r, ctx = run(a, sharedProjectId=SHARED)
        self.assertNotIn(SHARED_POLICY, ctx.ran)

    def test_without_shared_project_judged_by_its_own_policy_in_a_plan_only(self):
        # mode=plan (project-plan's read of a project with no database component).
        r, ctx = run(component(service=svc("demo-old")), sharedProjectId=None, mode="plan")
        self.assertNotIn(SHARED_POLICY, ctx.ran)
        self.assertEqual(entry(r)["account"], "removable")
        self.assertIn(skill.ACCOUNT_WOULD % "old", r.lines)

    def test_without_shared_project_apply_never_removes_an_account(self):
        # Whatever DB_USER says: the service with no DB_USER, absent, or with one.
        for service in (svc("demo-old"), None, svc("demo-old", env=[("DB_USER", "u")])):
            with self.subTest(service=service is not None):
                r, ctx = run(component(service=service), sharedProjectId=None)
                self.assertNotIn(delete_account(), ctx.writes)
                self.assertNotIn(SHARED_POLICY, ctx.ran)
                self.assertNotIn(SERVICES, ctx.ran)
                self.assertEqual(entry(r)["account"], "kept-database")
                self.assertEqual(entry(r)["note"], skill.KEPT_DATABASE_LINE % "old")


class TestAnotherServiceRunsAsIt(unittest.TestCase):
    def other(self, account_=None):
        x = svc("demo-other")
        x["spec"]["template"]["spec"]["serviceAccountName"] = account_ or account()
        return x

    def test_an_account_another_service_runs_as_is_kept(self):
        for mode in ("plan", "apply"):
            with self.subTest(mode=mode):
                a = component(service=svc("demo-old"))
                a[SERVICES] = [ok([svc("demo-old"), self.other()])]
                r, ctx = run(a, mode=mode)
                self.assertNotIn(delete_account(), ctx.writes)
                self.assertEqual(entry(r)["account"], "kept")
                self.assertEqual(entry(r)["note"], skill.KEPT_LINE % "old")
                self.assertEqual(ctx.ran.count(SERVICES), 1)

    def test_its_own_service_and_another_account_do_not_hold_it(self):
        a = component(service=svc("demo-old"))
        a[SERVICES] = [ok([svc("demo-old"), self.other(account("web"))])]
        r, ctx = run(a)
        self.assertEqual(entry(r)["account"], "removed")
        # The service absent: the list holds no other running as it.
        a = component(service=None)
        a[SERVICES] = [ok([])]
        r, ctx = run(a, usersGone="old")
        self.assertEqual(entry(r)["account"], "removed")

    def test_a_list_that_cannot_be_read_keeps_it(self):
        for answer in (DENIED, ok("not json"), ok({"a": 1}), ok(""), ok([1])):
            with self.subTest(answer=answer):
                a = component(service=svc("demo-old"))
                a[SERVICES] = [answer]
                r, ctx = run(a)
                self.assertEqual(ctx.writes, [delete_service()])
                self.assertEqual((entry(r)["account"], entry(r)["state"]),
                                 ("kept", "removed"))
                self.assertIn(skill.SERVICES_UNREAD % (P, "old"), r.lines)
                self.assertNotIn("secret-text", text_of(r))

    def test_read_once_a_call_and_only_for_an_account_that_would_be_removable(self):
        a = component(service=svc("demo-old"))
        a.update(component("new", service=svc("demo-new")))
        a[SERVICES] = [ok([svc("demo-old"), svc("demo-new")])]
        r, ctx = run(a, components="old,new")
        self.assertEqual(ctx.ran.count(SERVICES), 1)
        self.assertEqual([entry(r, c)["account"] for c in ("old", "new")],
                         ["removed", "removed"])
        # A kept account (its own policy), a database's, an absent one: no list read.
        a = component(service=svc("demo-old"), acc_policy={"bindings": [
            {"role": "roles/owner", "members": ["user:a@example.com"]}]})
        r, ctx = run(a)
        self.assertNotIn(SERVICES, ctx.ran)
        r, ctx = run(component(service=svc("demo-old", env=[("DB_USER", "u")])))
        self.assertNotIn(SERVICES, ctx.ran)
        r, ctx = run(component(service=svc("demo-old"), acc=False))
        self.assertNotIn(SERVICES, ctx.ran)
        # The list is an allowed read.
        self.assertIsNone(common.read_refusal(SERVICES.split(" "), PLUGIN))

    def test_a_list_that_fails_or_is_not_the_account(self):
        for answer in (DENIED, ok("not json"), ok({"a": 1}), ok(""), ok("{}"),
                       ok([{"email": account("web")}]),
                       ok([{"email": account()}, {"email": account()}])):
            with self.subTest(answer=answer):
                a = component(service=svc("demo-old"))
                a[listing()] = [answer]
                r, ctx = run(a)
                self.assertEqual(ctx.writes, [])
                self.assertEqual(entry(r)["state"], "failed")
                self.assertEqual(entry(r)["service"], "removable")
                self.assertIn(skill.ACCOUNT_UNREAD % ("old", P, "old"), r.lines)


class TestAfterTheDeletes(unittest.TestCase):
    def test_a_service_still_there_holds_its_account(self):
        for delete_ok, line in ((False, skill.SERVICE_DELETE_FAILED % ("demo-old", P)),
                                (True, skill.SERVICE_STILL % "demo-old")):
            with self.subTest(delete_ok=delete_ok):
                r, ctx = run(component(service=svc("demo-old"), gone=False,
                                       delete_ok=delete_ok))
                self.assertEqual(ctx.writes, [delete_service()])
                self.assertEqual((r.status, entry(r)["service"], entry(r)["account"]),
                                 ("failed", "failed", "removable"))
                self.assertIn(line, r.lines)
                self.assertEqual(r.block["pending"][0]["item"], "old")

    def test_gone_though_the_delete_failed(self):
        r, ctx = run(component(service=svc("demo-old"), delete_ok=False))
        self.assertEqual(entry(r)["service"], "absent")
        self.assertIn(skill.SERVICE_GONE % "demo-old", r.lines)
        self.assertEqual(entry(r)["account"], "removed")

    def test_not_confirmed(self):
        a = component(service=svc("demo-old"))
        a[describe()] = [ok(svc("demo-old")), DENIED]
        r, ctx = run(a)
        self.assertEqual((r.status, entry(r)["service"]), ("failed", "failed"))
        self.assertEqual(ctx.writes, [delete_service()])
        self.assertIn(skill.SERVICE_NOT_CONFIRMED % "demo-old", r.lines)

    def test_the_account_still_listed(self):
        r, ctx = run(component(service=svc("demo-old"), acc_gone=False))
        self.assertEqual((r.status, entry(r)["account"]), ("failed", "failed"))
        self.assertIn(skill.ACCOUNT_STILL % "old", r.lines)
        a = component(service=svc("demo-old"))
        a[listing()] = [listed(), DENIED]
        r, ctx = run(a)
        self.assertIn(skill.ACCOUNT_NOT_CONFIRMED % "old", r.lines)

    def test_an_account_left_once_its_service_is_gone_needs_attention(self):
        # No plan reads it again (a plan reaches an account only through its service):
        # it is said as left, never "a plan shows what is left".
        failing = component(service=svc("demo-old"))
        failing[delete_account()] = [DENIED]
        failing[listing()] = [listed(), listed()]
        unread = component(service=svc("demo-old"))
        unread[listing()] = [listed(), DENIED]
        for a, first in ((component(service=svc("demo-old"), acc_gone=False),
                          skill.ACCOUNT_STILL % "old"),
                         (failing, skill.ACCOUNT_DELETE_FAILED % ("old", P)),
                         (unread, skill.ACCOUNT_NOT_CONFIRMED % "old")):
            with self.subTest(first=first):
                r, ctx = run(a)
                self.assertEqual((entry(r)["service"], entry(r)["account"]),
                                 ("removed", "failed"))
                left = skill.ACCOUNT_LEFT % ("old", "demo-old", P)
                self.assertEqual(r.lines[-2:], [first, left])
                self.assertEqual(left, "The service of old is gone, so no plan reads its "
                                 "account again: the account demo-old of %s was not removed "
                                 "and needs attention. Remove it, or leave it: it costs "
                                 "nothing." % P)
                self.assertEqual(r.block["pending"], [{
                    "item": "old", "reason": "failed",
                    "how": skill.HOW_ACCOUNT_LEFT % ("demo-old", P, P)}])
                self.assertNotIn("plan shows", text_of(r))
                self.assertNotIn("gserviceaccount", text_of(r))

    def test_the_status_of_several(self):
        a = component("old", service=svc("demo-old"), gone=False)
        a.update(component("new", service=svc("demo-new")))
        a.update(component("www", service=svc("demo-www", environment="prd")))
        r, ctx = run(a, components="old,new,www")
        self.assertEqual(r.status, "failed")
        self.assertEqual((out(r)["failed"], out(r)["removed"], out(r)["blocked"]),
                         (["old"], ["new"], ["www"]))
        r, ctx = run(a, components="new,www")
        self.assertEqual(r.status, "blocked")
        r, ctx = run(a, components="new,www", mode="plan")
        self.assertEqual((r.status, out(r)["removable"]), ("blocked", ["new"]))


class TestTheArguments(unittest.TestCase):
    def refused(self, sentence, **over):
        r, ctx = run(component(service=svc("demo-old")), **over)
        self.assertEqual((r.status, ctx.ran), ("failed", []))
        self.assertIn(sentence, r.lines)

    def test_refusals(self):
        self.refused("components is missing.", components=None)
        self.refused("ciAccount is missing.", ciAccount=None)
        self.refused(skill.COMPONENT_FORM % "ci", components="ci")
        self.refused(skill.COMPONENT_FORM % "deploy-web", components="deploy-web")
        self.refused(skill.COMPONENT_FORM % "Web", components="Web")
        self.refused(skill.COMPONENT_TWICE % "old", components="old,old")
        self.refused(skill.COMPONENTS_FORM, components="old,")
        self.refused(skill.TOO_MANY, components="a,b,c,d,e,f")
        self.refused(skill.CI_FORM % (P, P), ciAccount="demo-ci@other-pro-1.iam."
                                                       "gserviceaccount.com")
        self.refused("sharedProjectId is not a GCP project id.", sharedProjectId="X")
        self.refused("mode must be plan or apply.", mode="yes")
        self.refused(skill.USERS_GONE_FORM, usersGone="web")
        self.refused(skill.USERS_GONE_FORM, usersGone="old,old")
        self.refused(skill.USERS_GONE_FORM, usersGone="old,")
        self.refused("public is not an argument of gcp_deploy-remove.", public="old")
        self.refused(L.skill.PROJECT_ID_FORM % ("demo", "demo"),
                     projectId="aleogr-dev-other-ab12")
        self.refused(skill.SERVICE_LENGTH % ("abcdefghijklmn-abcdefghijklmnop", 31),
                     projectId="aleogr-dev-abcdefghijklmn-ab12", project="abcdefghijklmn",
                     ciAccount="demo-ci@aleogr-dev-abcdefghijklmn-ab12.iam.gserviceaccount."
                               "com", components="abcdefghijklmnop")

    def test_five_components_are_accepted(self):
        a = {}
        for c in ("a1", "b1", "c1", "d1", "e1"):
            a.update(component(c, service=None, acc=False))
        r, ctx = run(a, components="a1,b1,c1,d1,e1")
        self.assertEqual(r.status, "unchanged")


class TestNothingPrivateIsPrinted(unittest.TestCase):
    def test_no_account_member_setting_or_error(self):
        db = svc("demo-old", env=[("DB_USER", "secret-user")])
        a = component(service=db)
        a[SHARED_POLICY] = [ok({"bindings": [{"role": "roles/owner",
                                              "members": ["user:owner@example.com"]}]})]
        r, ctx = run(a, sharedProjectId=SHARED)
        text = text_of(r)
        for word in ("@", "secret-", "gserviceaccount", SHARED, "example.com", "ERROR"):
            self.assertNotIn(word, text)


if __name__ == "__main__":
    unittest.main()

"""Unit tests of gcp_deploy-list: its one read, the three rules that make a service the
tooling's, `database`, `publicMembers` (read only for a service that is not the
tooling's), a list that fails or is not a list of services, and that no account, member
or setting's value is printed. The scenarios deploy-list-* cover the rest, in the direct
mode.

The skill's run() is given a context whose reads are the real ctx.read (so each command
passes the real allowlist of reads); only execute() is replaced: it answers each command
from a dict. No provider command runs.
"""

import copy
import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_deploy-list"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P = "aleogr-dev-demo-ab12"
R = "us-central1"
ARGS = {"projectId": P, "project": "demo", "region": R}
LIST = "gcloud run services list --region=%s --project=%s --format=json" % (R, P)


def policy_line(service):
    return ("gcloud run services get-iam-policy %s --project=%s --region=%s --format=json"
            % (service, P, R))


def ok(obj):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


def svc(name, component=None, environment="dev", project="demo", account=None, env=()):
    """A service as `run services list --format=json` gives each one."""
    component = component if component is not None else name.split("-", 1)[1]
    labels = {"cloud.googleapis.com/location": R}
    if project is not None:
        labels["aleogr-project"] = project
    if environment is not None:
        labels["aleogr-environment"] = environment
    if component:
        labels["aleogr-component"] = component
    return {
        "apiVersion": "serving.knative.dev/v1", "kind": "Service",
        "metadata": {"name": name, "labels": labels,
                     "annotations": {"run.googleapis.com/iap-enabled": "true"}},
        "spec": {"template": {"spec": {
            "serviceAccountName": account if account is not None else
            "%s@%s.iam.gserviceaccount.com" % (name, P),
            "containers": [{"image": "x", "env": [{"name": k, "value": v} for k, v in env]}]}}},
    }


class FakeContext(common.Context):
    def __init__(self, args, answers):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill, "plan", args)
        self.answers = answers
        self.ran = []

    def execute(self, argv, timeout=None, bearer=None):
        line = " ".join(argv)
        self.ran.append(line)
        return self.answers.get(line, err("no answer"))


def run(answers, **over):
    args = {k: v for k, v in dict(ARGS, **over).items() if v is not None}
    ctx = FakeContext(args, answers)
    return skill.run(dict(args), ctx), ctx


def out(r):
    return r.block["outputs"]


def text_of(r):
    return common.render_answer(r)


class TestTheRead(unittest.TestCase):
    def test_one_read_and_an_empty_project(self):
        r, ctx = run({LIST: ok([])})
        self.assertEqual(ctx.ran, [LIST])
        self.assertEqual((r.status, out(r)), ("unchanged", {"services": [],
                                                            "policyUnread": []}))
        self.assertEqual(r.lines, [skill.NONE_LINE % (P, R)])
        self.assertEqual(r.block["mode"], "plan")
        self.assertIsNone(common.read_refusal(LIST.split(" "), PLUGIN))

    def test_a_list_that_fails_is_failed_never_empty(self):
        for answer in (err("PERMISSION_DENIED: x"), ok(""), ok("not json"), ok({}),
                       ok([{"metadata": {}}]), ok(["demo-web"]),
                       ok([svc("demo-web"), svc("demo-web")]),
                       ok([svc("Demo-web")]), ok([svc("demo-web-")]), ok("null")):
            with self.subTest(answer=answer):
                r, ctx = run({LIST: answer})
                self.assertEqual(r.status, "failed")
                self.assertIsNone(out(r)["services"])
                self.assertEqual(ctx.ran, [LIST])
                self.assertNotIn("PERMISSION_DENIED", text_of(r))

    def test_the_arguments(self):
        for over, sentence in (
                ({"projectId": None}, "projectId is missing."),
                ({"project": None}, "project is missing."),
                ({"region": None}, "region is missing."),
                ({"projectId": "aleogr-dev-other-ab12"}, skill.PROJECT_ID_FORM % ("demo", "demo")),
                ({"projectId": "aleogr-shared-ab12"}, skill.PROJECT_ID_FORM % ("demo", "demo")),
                ({"project": "Demo"}, skill.PROJECT_FORM),
                ({"region": "central"}, "region is not a Google Cloud region name (such as "
                                        "us-central1).")):
            with self.subTest(over=over):
                r, ctx = run({LIST: ok([])}, **over)
                self.assertEqual((r.status, ctx.ran), ("failed", []))
                self.assertIn(sentence, r.lines)
                self.assertIsNone(out(r)["services"])


class TestTheToolingS(unittest.TestCase):
    def test_the_three_rules(self):
        services = [svc("demo-web"), svc("demo-api", env=[("DB_USER", "u"), ("DB_NAME", "n")])]
        r, ctx = run({LIST: ok(services)})
        self.assertEqual(ctx.ran, [LIST])
        self.assertEqual(out(r)["services"], [
            {"name": "demo-api", "component": "api", "tooling": True, "database": True,
             "publicMembers": None},
            {"name": "demo-web", "component": "web", "tooling": True, "database": False,
             "publicMembers": None}])

    def test_one_rule_broken_is_not_the_tooling_s(self):
        cases = [
            svc("demo-web", environment="hom"),             # another environment
            svc("demo-web", environment=None),              # no environment label
            svc("demo-web", component="api"),               # another component's label
            svc("demo-web", component=""),                  # no component label
            svc("demo-web", project="other"),               # another project's label
            svc("demo-web", account="demo-api@%s.iam.gserviceaccount.com" % P),
            svc("demo-web", account="demo-web@aleogr-dev-demo-zz99.iam.gserviceaccount.com"),
            svc("demo-web", account=""),
            svc("other-web", component="web"),              # another project's name
            svc("demo-ci", component="ci"),                 # a reserved name
            svc("demo-deploy-x", component="deploy-x"),
            svc("demo", component="demo"),
        ]
        for service in cases:
            with self.subTest(service=service["metadata"]):
                name = service["metadata"]["name"]
                r, ctx = run({LIST: ok([service]), policy_line(name): ok({})})
                self.assertEqual(out(r)["services"], [
                    {"name": name, "component": None, "tooling": False, "database": False,
                     "publicMembers": False}])
                self.assertEqual(ctx.ran, [LIST, policy_line(name)])

    def test_the_other_labels_are_not_looked_at(self):
        s = svc("demo-web")
        s["metadata"]["labels"].update({"team": "x", "aleogr-extra": "y"})
        r, ctx = run({LIST: ok([s])})
        self.assertTrue(out(r)["services"][0]["tooling"])

    def test_a_project_whose_name_is_a_prefix(self):
        # In the GCP project of `my-app`, a service of `my` is not the tooling's.
        pid = "aleogr-dev-my-app-ab12"
        s = svc("my-app-web", component="web")
        s["metadata"]["labels"]["aleogr-project"] = "my-app"
        s["spec"]["template"]["spec"]["serviceAccountName"] = (
            "my-app-web@%s.iam.gserviceaccount.com" % pid)
        line = "gcloud run services list --region=%s --project=%s --format=json" % (R, pid)
        r, ctx = run({line: ok([s])}, projectId=pid, project="my-app")
        self.assertEqual(out(r)["services"][0]["component"], "web")
        r, ctx = run({line: ok([s])}, projectId=pid, project="my")
        self.assertEqual(r.status, "failed")  # the id is not of the project my


class TestPublicMembers(unittest.TestCase):
    def test_read_only_for_a_service_not_the_tooling_s(self):
        other = svc("other-site", component="", project=None, environment=None,
                    account="x@y.iam.gserviceaccount.com")
        for members, expected in ((["allUsers"], True), (["allAuthenticatedUsers"], True),
                                  (["user:a@example.com"], False), ([], False)):
            with self.subTest(members=members):
                p = {"bindings": [{"role": "roles/run.invoker", "members": members}]}
                r, ctx = run({LIST: ok([other, svc("demo-web")]),
                              policy_line("other-site"): ok(p)})
                self.assertEqual(ctx.ran, [LIST, policy_line("other-site")])
                self.assertEqual(out(r)["services"][1]["publicMembers"], expected)
                self.assertEqual(skill.OPEN_LINE in r.lines, expected)
                self.assertNotIn("allUsers\"", text_of(r))

    def test_any_role(self):
        p = {"bindings": [{"role": "roles/run.viewer", "members": ["allUsers"]}]}
        r, ctx = run({LIST: ok([svc("demo-x", account="")]), policy_line("demo-x"): ok(p)})
        self.assertTrue(out(r)["services"][0]["publicMembers"])

    def test_an_unread_policy_is_null_and_said(self):
        for answer in (err("PERMISSION_DENIED"), ok("not json"), ok([])):
            with self.subTest(answer=answer):
                r, ctx = run({LIST: ok([svc("demo-x", account="")]),
                              policy_line("demo-x"): answer})
                self.assertEqual(r.status, "unchanged")
                self.assertIsNone(out(r)["services"][0]["publicMembers"])
                self.assertEqual(out(r)["policyUnread"], ["demo-x"])
                self.assertIn(skill.POLICY_UNREAD, r.lines)


class TestNothingPrivateIsPrinted(unittest.TestCase):
    def test_no_account_member_or_setting(self):
        services = [svc("demo-api", env=[("DB_USER", "secret-user"), ("DB_NAME", "secret-db")]),
                    svc("other", component="", account="someone@x.iam.gserviceaccount.com")]
        p = {"bindings": [{"role": "roles/run.invoker", "members": ["user:a@example.com"]}]}
        r, ctx = run({LIST: ok(services), policy_line("other"): ok(p)})
        text = text_of(r)
        for word in ("@", "secret-", "gserviceaccount", "cloud.googleapis", "example.com"):
            self.assertNotIn(word, text)

    def test_it_only_reads(self):
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        for word in ("ctx.write", "ctx.run(", "WRITES", "subprocess", "print("):
            self.assertNotIn(word, code, word)

    def test_the_list_is_not_changed_by_the_reader(self):
        services = [svc("demo-web")]
        before = copy.deepcopy(services)
        run({LIST: ok(services)})
        self.assertEqual(services, before)



ACCOUNTS = "gcloud iam service-accounts list --project=%s --format=json" % P


def account(name, project_id=P):
    return {"email": "%s@%s.iam.gserviceaccount.com" % (name, project_id),
            "name": "projects/%s/serviceAccounts/%s@%s.iam.gserviceaccount.com"
                    % (project_id, name, project_id),
            "projectId": project_id, "disabled": False}


class TestTheAccounts(unittest.TestCase):
    def test_left_accounts_without_a_service(self):
        accounts = [account("demo-web"), account("demo-old"), account("demo-ci"),
                    account("demo-zeta"), account("other-x"), account("demo-Bad"),
                    account("demo-deploy-x"), account("123456789012-compute"),
                    {"email": "demo-far@elsewhere-ab12.iam.gserviceaccount.com"}]
        r, ctx = run({LIST: ok([svc("demo-web")]), ACCOUNTS: ok(accounts)}, accounts="yes")
        self.assertEqual(ctx.ran, [LIST, ACCOUNTS])
        self.assertIsNone(common.read_refusal(ACCOUNTS.split(" "), PLUGIN))
        self.assertEqual(r.status, "unchanged")
        self.assertEqual(out(r)["accounts"], [{"name": "demo-old", "component": "old"},
                                              {"name": "demo-zeta", "component": "zeta"}])
        self.assertEqual(r.lines[-2:], [skill.ACCOUNT_LINE % ("demo-old", "old"),
                                        skill.ACCOUNT_LINE % ("demo-zeta", "zeta")])
        text = text_of(r)
        for word in ("@", "gserviceaccount", "123456789012", "other-x", "demo-ci"):
            self.assertNotIn(word, text)

    def test_none_left(self):
        r, ctx = run({LIST: ok([]), ACCOUNTS: ok([])}, accounts="yes")
        self.assertEqual((r.status, out(r)["accounts"]), ("unchanged", []))
        r, ctx = run({LIST: ok([]), ACCOUNTS: ok("")}, accounts="yes")
        self.assertEqual((r.status, out(r)["accounts"]), ("unchanged", []))

    def test_a_list_that_fails_is_failed(self):
        for answer in (err("PERMISSION_DENIED: x"), ok("not json"), ok({}), ok([1])):
            with self.subTest(answer=answer):
                r, ctx = run({LIST: ok([svc("demo-web")]), ACCOUNTS: answer}, accounts="yes")
                self.assertEqual(r.status, "failed")
                self.assertIsNone(out(r)["accounts"])
                self.assertEqual(len(out(r)["services"]), 1)
                self.assertIn(skill.ACCOUNTS_FAILED % P, r.lines)
                self.assertNotIn("PERMISSION_DENIED", text_of(r))

    def test_not_asked_not_read(self):
        r, ctx = run({LIST: ok([])})
        self.assertEqual(ctx.ran, [LIST])
        self.assertNotIn("accounts", out(r))

    def test_the_argument(self):
        for value in ("no", "", "YES"):
            with self.subTest(value=value):
                r, ctx = run({LIST: ok([])}, accounts=value)
                self.assertEqual((r.status, ctx.ran), ("failed", []))
                self.assertIn("accounts must be yes.", r.lines)


if __name__ == "__main__":
    unittest.main()

"""Unit tests of gcp_deploy-setup: its golden commands (every write exactly as the
SKILL.md writes it), its gates (no write is built unless mode=apply and the reads hold),
and the rules no scenario covers.

The skill's run() is given a context whose read() answers from a dict (longest prefix of
the command, after `gcloud`) and whose execute() (where ctx.write runs a command that
passed the allowlist of writes) records the write and answers from another dict. No
provider command runs. The scenarios deploy-setup-* cover the rest, in the direct mode.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_deploy-setup"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

PID = "aleogr-dev-demo-ab12"
CI = "demo-ci@%s.iam.gserviceaccount.com" % PID
AGENT = "serviceAccount:service-123456789012@gcp-sa-iap.iam.gserviceaccount.com"
ME = "demo-user@example.com"
IMAGE = "us-docker.pkg.dev/cloudrun/container/hello:latest"
ARGS = {"projectId": PID, "project": "demo", "region": "us-central1", "components": "web",
        "maxInstances": "2", "cpu": "1", "memory": "512Mi", "ciAccount": CI,
        "environment": "dev", "placeholderImage": IMAGE, "mode": "apply"}
ACCOUNT = "demo-web@%s.iam.gserviceaccount.com" % PID
MISSING_SERVICE = common.Completed(1, "", "ERROR: (gcloud.run.services.describe) Cannot find "
                                          "service [demo-web]")
MISSING_ACCOUNT = common.Completed(1, "", "ERROR: NOT_FOUND: Service account %s does not "
                                          "exist." % ACCOUNT)
DENIED = common.Completed(1, "", "ERROR: PERMISSION_DENIED: secret-text")

# The SKILL.md's commands, word for word, for the service demo-web (a value it writes in
# double quotes is one argument here, without its quotes).
GOLDEN = {
    "5.1": "gcloud iap web remove-iam-policy-binding --resource-type=cloud-run "
           "--service=demo-web --region=us-central1 --project=%s --member=allUsers "
           "--role=roles/iap.httpsResourceAccessor --all --quiet" % PID,
    "5.2": "gcloud run services remove-iam-policy-binding demo-web --member=allUsers "
           "--role=roles/run.invoker --region=us-central1 --project=%s --all --quiet" % PID,
    "5.3": "gcloud run services update demo-web --iap --region=us-central1 --project=%s "
           "--quiet" % PID,
    "5.4": "gcloud run services update demo-web --invoker-iam-check --region=us-central1 "
           "--project=%s --quiet" % PID,
    "6a": "gcloud iam service-accounts create demo-web --project=%s --display-name=demo web "
          "--quiet" % PID,
    "6b": "gcloud iam service-accounts add-iam-policy-binding %s --member=serviceAccount:%s "
          "--role=roles/iam.serviceAccountUser --project=%s --condition=None --quiet"
          % (ACCOUNT, CI, PID),
    "6c": "gcloud run deploy demo-web --image=%s --no-allow-unauthenticated --iap "
          "--service-account=%s --min=0 --max=2 --cpu=1 --memory=512Mi --cpu-throttling "
          "--labels=aleogr-project=demo,aleogr-environment=dev,aleogr-component=web "
          "--region=us-central1 --project=%s --quiet" % (IMAGE, ACCOUNT, PID),
    "6d1": "gcloud run services update demo-web --service-account=%s --min=0 --max=2 "
           "--scaling=auto --min-instances=default --cpu=1 --memory=512Mi --cpu-throttling "
           "--update-labels=aleogr-project=demo,aleogr-environment=dev,aleogr-component=web "
           "--region=us-central1 --project=%s --quiet" % (ACCOUNT, PID),
    "6d2": "gcloud run services add-iam-policy-binding demo-web --member=%s "
           "--role=roles/run.invoker --region=us-central1 --project=%s --condition=None "
           "--quiet" % (AGENT, PID),
    "6e": "gcloud run services add-iam-policy-binding demo-web --member=serviceAccount:%s "
          "--role=roles/run.developer --region=us-central1 --project=%s --condition=None "
          "--quiet" % (CI, PID),
    "6f": "gcloud iap web add-iam-policy-binding --resource-type=cloud-run --service=demo-web "
          "--region=us-central1 --project=%s --member=user:%s "
          "--role=roles/iap.httpsResourceAccessor --condition=None --quiet" % (PID, ME),
    "6g": "gcloud run services update demo-web --update-env-vars=^##^DB_NAME=demo_dev##"
          "DB_USER=demo-web@%s.iam --region=us-central1 --project=%s --quiet" % (PID, PID),
}


def split(line):
    """A golden line as argv: the display name is the one argument with a space."""
    words = line.split(" ")
    if "--display-name=demo" in words:
        i = words.index("--display-name=demo")
        words[i:i + 2] = ["--display-name=demo web"]
    return words


def service(**over):
    """A service as declared, as `run services describe --format=json` gives it."""
    s = {
        "metadata": {
            "name": "demo-web",
            "labels": {"aleogr-project": "demo", "aleogr-environment": "dev",
                       "aleogr-component": "web"},
            "annotations": {"run.googleapis.com/maxScale": "2",
                            "run.googleapis.com/iap-enabled": "true"},
        },
        "spec": {"template": {
            "metadata": {"annotations": {"run.googleapis.com/cpu-throttling": "true"}},
            "spec": {"serviceAccountName": ACCOUNT, "containers": [{
                "image": IMAGE, "resources": {"limits": {"cpu": "1000m", "memory": "512Mi"}},
                "env": []}]}}},
        "status": {"url": "https://demo-web-123456789012.us-central1.run.app"},
    }
    for path, value in over.items():
        obj = s
        keys = path.split("/")
        for k in keys[:-1]:
            obj = obj[int(k)] if isinstance(obj, list) else obj[k]
        obj[keys[-1]] = value
    return s


def policy(*bindings):
    return {"bindings": [{"role": r, "members": list(m)} for r, m in bindings]}


SERVICE_POLICY = policy(("roles/run.developer", ["serviceAccount:" + CI]),
                        ("roles/run.invoker", [AGENT]))
ACCOUNT_POLICY = policy(("roles/iam.serviceAccountUser", ["serviceAccount:" + CI]))
LOGIN_POLICY = policy(("roles/iap.httpsResourceAccessor", ["user:" + ME]))


def ok(obj):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def reads(**over):
    """The answers of the reads (by the leading words after `gcloud`)."""
    a = {
        "projects describe": ok("123456789012\n"),
        "config get-value account": ok(ME + "\n"),
        "run services describe": ok(service()),
        "run services get-iam-policy": ok(SERVICE_POLICY),
        "iam service-accounts get-iam-policy": ok(ACCOUNT_POLICY),
        "iap web get-iam-policy": ok(LOGIN_POLICY),
    }
    keys = {"number": "projects describe", "me": "config get-value account",
            "service": "run services describe", "policy": "run services get-iam-policy",
            "account": "iam service-accounts get-iam-policy", "login": "iap web get-iam-policy"}
    for k, v in over.items():
        a[keys[k]] = v if isinstance(v, (common.Completed, list)) else ok(v)
    return a


class FakeContext(common.Context):
    """reads: {prefix: Completed or [Completed, ...] (one per call, the last repeated)};
    writes: {prefix: Completed or [...]}; a write with no answer exits 0."""

    def __init__(self, args, reads_, writes=None, read_only=False):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill,
                                args.get("mode") or skill.DEFAULT_MODE, args,
                                read_only=read_only)
        self.reads_ = {k: list(v) if isinstance(v, list) else v for k, v in reads_.items()}
        self.writes_ = {k: list(v) if isinstance(v, list) else v
                        for k, v in (writes or {}).items()}
        self.calls = []
        self.writes = []
        self.waits = 0

    @staticmethod
    def _answer(table, line):
        best = None
        for prefix in table:
            if line.startswith(prefix) and (best is None or len(prefix) > len(best)):
                best = prefix
        if best is None:
            return common.Completed(0, "", "")
        v = table[best]
        if isinstance(v, list):
            return v.pop(0) if len(v) > 1 else v[0]
        return v

    def read(self, argv, timeout=None):
        assert common.read_refusal(argv) is None, argv
        if argv[0] == "sleep":
            self.waits += 1
            self.calls.append("sleep")
            return common.Completed(0, "", "")
        line = " ".join(argv[1:])
        self.calls.append(line)
        return self._answer(self.reads_, line)

    def execute(self, argv, timeout=None):
        # Reached only through ctx.write, after the allowlist of writes accepted argv.
        self.writes.append(list(argv))
        self.calls.append("WRITE " + " ".join(argv[1:]))
        return self._answer(self.writes_, " ".join(argv[1:]))


def run(reads_=None, writes=None, read_only=False, **over):
    args = dict(ARGS, **over)
    args = {k: v for k, v in args.items() if v is not None}
    common.reset_wait_budget()
    ctx = FakeContext(args, reads_ if reads_ is not None else reads(), writes, read_only)
    return skill.run(dict(args), ctx), ctx


def lines_of(ctx):
    return [" ".join(w) for w in ctx.writes]


class TestGoldenCommands(unittest.TestCase):
    def setUp(self):
        args = dict(ARGS, env="web:DB_NAME=demo_dev;web:DB_USER=demo-web@%s.iam" % PID)
        _, _, settings = skill.validate(args)
        self.args = args
        self.c = skill.Component("web", args, settings)
        self.info = {"agent": AGENT, "me": "user:" + ME}

    def built(self):
        c, args, info = self.c, self.args, self.info
        a = type("A", (), {"account_name_differs": True, "words": ["scaling", "labels"],
                           "manual": True, "template_min": True, "cpu_differs": True,
                           "memory_differs": True, "throttling_differs": True})()
        return {
            "5.1": skill.iap_remove_command(c, args, "allUsers", "roles/iap.httpsResourceAccessor"),
            "5.2": skill.run_remove_command(c, args, "allUsers", "roles/run.invoker"),
            "5.3": skill.login_command(c, args),
            "5.4": skill.invoker_command(c, args),
            "6a": skill.account_command(c, args),
            "6b": skill.act_as_command(c, args),
            "6c": skill.deploy_command(c, args),
            "6d1": skill.repair_command(c, args, skill.repair_flags(c, a, args)),
            "6d2": skill.agent_command(c, args, info),
            "6e": skill.ci_command(c, args),
            "6f": skill.access_command(c, args, info),
            "6g": skill.env_command(c, args, c.settings),
        }

    def test_every_write_as_the_skill_writes_it(self):
        built = self.built()
        self.assertEqual(sorted(built), sorted(GOLDEN))
        for key, argv in built.items():
            with self.subTest(step=key):
                self.assertEqual(argv, split(GOLDEN[key]))
                self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))

    def test_the_service_is_never_public(self):
        for argv in self.built().values():
            text = " ".join(argv)
            self.assertNotIn("--allow-unauthenticated", argv)
            self.assertNotIn("--no-iap", argv)
            self.assertNotIn("--no-invoker-iam-check", argv)
            self.assertNotIn("set-iam-policy", text)
            self.assertNotRegex(text, r"add-iam-policy-binding .*all(Authenticated)?Users")
            self.assertNotRegex(text, r"--(set|remove|clear)-env-vars|--env-vars-file")
        deploy = self.built()["6c"]
        self.assertIn("--no-allow-unauthenticated", deploy)
        self.assertIn("--iap", deploy)
        self.assertIn("--min=0", deploy)

    def test_a_create_runs_its_writes_in_the_skill_s_order(self):
        a = reads(service=[MISSING_SERVICE, ok(service())], account=[MISSING_ACCOUNT,
                                                                     ok(ACCOUNT_POLICY)],
                  login=ok(LOGIN_POLICY))
        r, ctx = run(a, env="web:DB_NAME=demo_dev;web:DB_USER=demo-web@%s.iam" % PID)
        self.assertEqual(r.status, "created")
        self.assertEqual(ctx.writes, [split(GOLDEN[k]) for k in ("6a", "6b", "6c", "6e",
                                                                  "6f", "6g")])
        self.assertEqual(r.block["outputs"]["envSet"], {"web": ["DB_NAME", "DB_USER"]})
        self.assertEqual(r.block["outputs"]["created"], ["web"])

    def test_a_repair_carries_only_what_differs(self):
        svc = service(**{"metadata/annotations": {"run.googleapis.com/maxScale": "3",
                                                  "run.googleapis.com/iap-enabled": "true"}})
        r, ctx = run(reads(service=[ok(svc), ok(service())]))
        self.assertEqual(r.status, "updated")
        self.assertEqual(lines_of(ctx), [
            "gcloud run services update demo-web --min=0 --max=2 --region=us-central1 "
            "--project=%s --quiet" % PID])

    def test_the_security_pass_in_its_order(self):
        svc = service(**{"metadata/annotations": {
            "run.googleapis.com/maxScale": "2",
            "run.googleapis.com/invoker-iam-disabled": "true"}})
        pol = policy(("roles/run.developer", ["serviceAccount:" + CI]),
                     ("roles/run.invoker", [AGENT, "allUsers", "allAuthenticatedUsers"]))
        login = policy(("roles/iap.httpsResourceAccessor", ["user:" + ME, "allUsers"]))
        r, ctx = run(reads(service=[ok(svc), ok(service())], policy=[ok(pol),
                                                                     ok(SERVICE_POLICY)],
                           login=[ok(login), ok(LOGIN_POLICY)]))
        self.assertEqual(r.status, "updated")
        w = lines_of(ctx)
        self.assertEqual(w[0], GOLDEN["5.1"])
        self.assertEqual(w[1], GOLDEN["5.2"])
        self.assertEqual(w[2], GOLDEN["5.2"].replace("--member=allUsers",
                                                     "--member=allAuthenticatedUsers"))
        self.assertEqual(w[3], GOLDEN["5.3"])
        self.assertEqual(w[4], GOLDEN["5.4"])
        self.assertEqual(len(w), 5)
        # The policy is read again, alone, right after the login was turned on.
        i = ctx.calls.index("WRITE " + GOLDEN["5.3"][len("gcloud "):])
        self.assertTrue(ctx.calls[i + 1].startswith("run services get-iam-policy demo-web"))


class TestGates(unittest.TestCase):
    """No write command is built unless mode=apply, the arguments hold and the reads
    hold."""

    def assert_no_write(self, r, ctx, status=None):
        if status:
            self.assertEqual(r.status, status)
        self.assertEqual(ctx.writes, [])
        self.assertFalse(any(c.startswith("WRITE") for c in ctx.calls))

    def needs_work(self):
        return reads(service=MISSING_SERVICE, account=MISSING_ACCOUNT)

    def test_mode_absent_is_a_plan(self):
        r, ctx = run(self.needs_work(), mode=None)
        self.assert_no_write(r, ctx, "would-create")
        self.assertEqual(r.block["mode"], "plan")
        self.assertIn("This plan changed nothing.", r.lines)

    def test_mode_plan(self):
        r, ctx = run(self.needs_work(), mode="plan")
        self.assert_no_write(r, ctx, "would-create")
        self.assertEqual(r.block["outputs"]["created"], [])

    def test_mode_with_another_value(self):
        for mode in ("APPLY", "yes", ""):
            with self.subTest(mode=mode):
                r, ctx = run(self.needs_work(), mode=mode)
                self.assert_no_write(r, ctx, "failed")
                self.assertEqual(ctx.calls, [])
                self.assertIn("mode must be plan or apply.", r.lines)

    def test_read_only_refuses_every_write(self):
        args = dict(ARGS)
        ctx = FakeContext(args, reads(), read_only=True)
        self.assertFalse(ctx.writable)
        with self.assertRaises(common.WriteRefused):
            ctx.write(split(GOLDEN["6c"]))
        self.assertEqual(ctx.writes, [])

    def test_an_argument_missing_or_broken(self):
        for over in ({"placeholderImage": None}, {"ciAccount": "x@y"}, {"maxInstances": "0"},
                     {"maxInstances": "02"}, {"cpu": "4"}, {"memory": "4Gi"},
                     {"environment": "test"}, {"placeholderImage": "gcr.io/x/hello"},
                     {"placeholderImage": IMAGE + "@sha256:abc"},
                     {"env": "web:A=has space"}, {"env": "api:A=1"}, {"components": "web,web"}):
            with self.subTest(over=over):
                r, ctx = run(**over)
                self.assert_no_write(r, ctx, "failed")
                self.assertEqual(ctx.calls, [])
                self.assertEqual(r.block["resources"], [])

    def test_a_failed_read_writes_nothing(self):
        for over in ({"number": common.Completed(0, "", "")}, {"me": ok("")},
                     {"service": DENIED}, {"policy": DENIED}, {"account": DENIED},
                     {"login": DENIED}, {"service": ok("not json")}):
            with self.subTest(over=over):
                r, ctx = run(reads(**over))
                self.assert_no_write(r, ctx, "failed")
                self.assertNotIn("secret-text", common.render_answer(r))

    def test_an_active_account_no_write_takes(self):
        # The account is read from gcloud: one that the shape of 6f refuses ends the run
        # before any write, in both modes.
        for mode in ("plan", "apply"):
            r, ctx = run(reads(me=ok("someone@localhost\n"), login=ok({})), mode=mode)
            self.assert_no_write(r, ctx, "failed")
            self.assertEqual(r.lines, [skill.ME_UNUSABLE])

    def test_a_role_no_remove_takes(self):
        login = {"bindings": [{"role": "roles/x y", "members": ["allUsers"]}]}
        for mode in ("plan", "apply"):
            r, ctx = run(reads(login=ok(login)), mode=mode)
            self.assert_no_write(r, ctx, "failed")
            self.assertEqual(r.lines, [skill.REMOVE_UNUSABLE % "demo-web"])


class TestPaths(unittest.TestCase):
    def test_unchanged_runs_no_write_and_reads_once(self):
        r, ctx = run()
        self.assertEqual((r.status, ctx.writes, r.block["pending"]), ("unchanged", [], []))
        self.assertEqual(len(ctx.calls), 6)
        self.assertNotIn("@", common.render_block(r.block))

    def test_the_poll_is_only_for_an_account_this_run_created(self):
        refused = common.Completed(1, "", "NOT_FOUND: does not exist")
        a = reads(account=ok({}))  # the account exists, without the CI binding
        r, ctx = run(a, writes={"iam service-accounts add-iam-policy-binding": refused})
        self.assertEqual(ctx.waits, 0)
        self.assertEqual(r.status, "failed")
        self.assertIn(skill.ACT_AS_FAILED % ACCOUNT, r.lines)
        self.assertIn("The binding was refused after 1 try.", r.lines)

    def test_a_refusal_that_waiting_does_not_cure_ends_the_poll(self):
        a = reads(service=MISSING_SERVICE, account=MISSING_ACCOUNT)
        r, ctx = run(a, writes={"iam service-accounts add-iam-policy-binding": DENIED})
        self.assertEqual((ctx.waits, r.status), (0, "created"))
        self.assertFalse(any("run deploy" in w for w in lines_of(ctx)))

    def test_the_wait_budget_ends_the_poll_as_the_tenth_refusal(self):
        refused = common.Completed(1, "", "NOT_FOUND: does not exist")
        a = reads(service=MISSING_SERVICE, account=MISSING_ACCOUNT)
        args = dict(ARGS)
        common.reset_wait_budget()
        ctx = FakeContext(args, a, {"iam service-accounts add-iam-policy-binding": refused})
        for _ in range(14):  # 14 of the 16 waits of the budget are spent already
            self.assertTrue(common.wait_allowed())
            common._waited[0] += common.WAIT_SECONDS
        r = skill.run(dict(args), ctx)
        self.assertEqual(ctx.waits, 2)
        self.assertEqual(r.status, "created")
        self.assertIn(common.WAIT_BUDGET_SENTENCE, r.lines)
        self.assertIn("The binding was refused after 3 tries.", r.lines)
        self.assertEqual([p["item"] for p in r.block["pending"]], ["web: service"])
        common.reset_wait_budget()

    def test_a_refused_access_does_not_stop_the_settings(self):
        a = reads(login=ok({}))
        r, ctx = run(a, writes={"iap web add-iam-policy-binding": DENIED},
                     env="web:DB_NAME=demo_dev")
        self.assertEqual(lines_of(ctx)[-1], "gcloud run services update demo-web "
                         "--update-env-vars=^##^DB_NAME=demo_dev --region=us-central1 "
                         "--project=%s --quiet" % PID)
        self.assertIn(skill.ACCESS_ITEM, r.block["pending"])
        self.assertEqual(r.block["pending"].count(skill.ACCESS_ITEM), 1)

    def test_a_refused_access_goes_on_with_the_settings_then_the_next_component(self):
        # The reading of step 6f chosen in part 3b (docs/DESIGN.md section 18): a refused
        # grant is not a stop; the component's settings (6g, last for it) are still set,
        # right after the refusal.
        a = reads(login=ok({}))
        r, ctx = run(a, writes={"iap web add-iam-policy-binding": DENIED},
                     env="web:DB_NAME=demo_dev;web:DB_USER=demo-web@%s.iam" % PID)
        writes = lines_of(ctx)
        grant = [i for i, w in enumerate(writes) if w.startswith("gcloud iap web add")]
        update = [i for i, w in enumerate(writes) if "--update-env-vars=" in w]
        self.assertEqual(len(grant), 1)
        self.assertEqual(update, [grant[0] + 1])
        self.assertIn(skill.ACCESS_FAILED % "demo-web", r.lines)
        self.assertIn("Its settings DB_NAME, DB_USER were set.", r.lines)
        self.assertEqual(r.block["outputs"]["envSet"], {"web": ["DB_NAME", "DB_USER"]})
        self.assertEqual(r.block["pending"].count(skill.ACCESS_ITEM), 1)
        self.assertEqual(r.status, "updated")

    def test_only_a_refused_access_is_unchanged(self):
        r, ctx = run(reads(login=ok({})), writes={"iap web add-iam-policy-binding": DENIED})
        self.assertEqual(r.status, "unchanged")
        self.assertEqual(r.block["pending"], [skill.ACCESS_ITEM])

    def test_a_failed_create_whose_read_fails(self):
        a = reads(service=[MISSING_SERVICE, DENIED])
        r, ctx = run(a, writes={"run deploy": DENIED})
        self.assertEqual(r.status, "failed")
        self.assertIn(skill.CREATE_UNREADABLE % "demo-web", r.lines)
        self.assertEqual(lines_of(ctx)[-1].split(" ")[:3], ["gcloud", "run", "deploy"])

    def test_a_failed_create_that_created_nothing(self):
        a = reads(service=MISSING_SERVICE)
        r, ctx = run(a, writes={"run deploy": DENIED})
        self.assertEqual(r.status, "failed")
        self.assertIn(skill.CREATE_FAILED % "demo-web", r.lines)
        self.assertEqual(r.block["pending"][0]["item"], "web: service")

    def test_the_deploy_is_never_run_twice(self):
        a = reads(service=[MISSING_SERVICE, ok(service(**{"metadata/annotations": {}}))])
        r, ctx = run(a, writes={"run deploy": DENIED})
        self.assertEqual(sum(1 for w in lines_of(ctx) if " run deploy " in " " + w), 1)

    def test_a_stop_in_6_after_a_change_is_not_failed(self):
        svc = service(**{"metadata/labels": {}})
        a = reads(service=svc, policy=policy(("roles/run.developer", ["serviceAccount:" + CI])))
        r, ctx = run(a, writes={"run services add-iam-policy-binding": DENIED})
        self.assertEqual(r.status, "updated")
        self.assertIn(skill.AGENT_FAILED % "demo-web", r.lines)
        self.assertEqual(r.block["outputs"]["updated"], ["web"])

    def test_a_stop_at_the_first_command_of_6_is_failed(self):
        a = reads(service=service(**{"metadata/labels": {}}))
        r, ctx = run(a, writes={"run services update": DENIED})
        self.assertEqual(r.status, "failed")
        self.assertIn(skill.REPAIR_FAILED % "demo-web", r.lines)
        self.assertEqual([p["item"] for p in r.block["pending"]], ["web: labels"])

    def test_a_failed_read_after_the_change(self):
        a = reads(service=[ok(service(**{"metadata/labels": {}})), DENIED])
        r, _ = run(a)
        self.assertEqual(r.block["pending"],
                         [{"item": "web: read", "reason": skill.REASON_READ, "how": skill.HOW}])

    def test_the_block_holds_no_e_mail_and_no_value(self):
        a = reads(service=[MISSING_SERVICE, ok(service())], account=[MISSING_ACCOUNT,
                                                                     ok(ACCOUNT_POLICY)],
                  login=[ok({})])
        r, _ = run(a, writes={"iap web add-iam-policy-binding": DENIED},
                   env="web:DB_NAME=secret-value")
        block = common.render_block(r.block)
        self.assertNotIn("@", block)
        self.assertNotIn("secret-value", common.render_answer(r))

    def test_the_runner_as_a_service_account(self):
        r, ctx = run(reads(me=ok("deployer@%s.iam.gserviceaccount.com\n" % PID), login=ok({})))
        self.assertEqual(r.status, "updated")
        self.assertIn("--member=serviceAccount:deployer@%s.iam.gserviceaccount.com" % PID,
                      ctx.writes[0])

    def test_read_failure_in_step_3_reports_the_services_read(self):
        a = reads(service=[ok(service()), DENIED])
        r, _ = run(a, components="web,api")
        self.assertEqual(r.status, "failed")
        self.assertEqual([s["component"] for s in r.block["outputs"]["services"]], ["web"])
        self.assertEqual(r.lines, [skill.READ_FAILED % ("demo-api", PID)])



# ---------------------------------------------------------------------------
# A component declared public (stage 5c)

GOLDEN_OPEN = ("gcloud run services update demo-web --no-iap --no-invoker-iam-check "
               "--region=us-central1 --project=%s --quiet" % PID)
OPEN_ANNOTATIONS = {"run.googleapis.com/maxScale": "2",
                    "run.googleapis.com/invoker-iam-disabled": "true"}
# Exactly open, as a real open service was read: no iap-enabled annotation, the invoker
# check disabled, the agent not bound, no public member.
OPEN_SERVICE = service(**{"metadata/annotations": OPEN_ANNOTATIONS})
OPEN_POLICY = policy(("roles/run.developer", ["serviceAccount:" + CI]))
# Half open, one way and the other.
INVOKER_OFF = service(**{"metadata/annotations": dict(
    OPEN_ANNOTATIONS, **{"run.googleapis.com/iap-enabled": "true"})})
LOGIN_OFF = service(**{"metadata/annotations": {"run.googleapis.com/maxScale": "2"}})
PUBLIC_MEMBER = policy(("roles/run.developer", ["serviceAccount:" + CI]),
                       ("roles/run.invoker", ["allUsers"]))
NOT_PUBLIC = ("--allow-unauthenticated", "--member=allUsers",
              "--member=allAuthenticatedUsers")


def open_reads(**over):
    return reads(**dict({"service": ok(OPEN_SERVICE), "policy": ok(OPEN_POLICY)}, **over))


def out(r):
    return r.block["outputs"]


class TestTheOpeningCommand(unittest.TestCase):
    def component(self, public):
        return skill.Component("web", ARGS, {}, public)

    def test_as_the_plan_writes_it_and_on_the_allowlist(self):
        argv = skill.open_command(self.component(True), ARGS)
        self.assertEqual(argv, GOLDEN_OPEN.split(" "))
        self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))

    def test_it_is_not_built_for_a_component_that_is_not_public(self):
        with self.assertRaises(ValueError):
            skill.open_command(self.component(False), ARGS)

    def test_the_allowlist_takes_that_shape_only(self):
        base = GOLDEN_OPEN.split(" ")
        for argv in (base[:5] + ["--no-iap"] + base[7:],
                     base[:5] + ["--no-invoker-iam-check"] + base[7:],
                     base[:7] + ["--ingress=all"] + base[7:],
                     base[:7] + ["--allow-unauthenticated"] + base[7:],
                     base[:5] + ["--allow-unauthenticated"] + base[7:],
                     base[:5] + [base[6], base[5]] + base[7:],
                     base[:-1], base + ["--async"]):
            self.assertIsNotNone(common.write_refusal(SKILL, argv, root=ROOT), argv)
        for other in ("gcp_address-setup", "gcp_access-grant", "gcp_deploy-describe"):
            self.assertIsNotNone(common.write_refusal(other, base, root=ROOT), other)

    def test_the_module_builds_it_in_one_place(self):
        with open(skill.__file__, encoding="utf-8") as f:
            text = f.read()
        self.assertEqual(text.count('"--no-iap"'), 1)
        self.assertEqual(text.count('"--no-invoker-iam-check"'), 1)
        self.assertEqual(text.count("open_command(c, args)"), 2)  # its def and its one use
        self.assertNotIn('"--allow-unauthenticated"', text)
        self.assertNotRegex(text, r"add-iam-policy-binding[^\n]*all(Authenticated)?Users")


class TestPublicArguments(unittest.TestCase):
    def refused(self, sentence, **over):
        r, ctx = run(**over)
        self.assertEqual((r.status, ctx.calls), ("failed", []))
        self.assertIn(sentence, r.lines)

    def test_a_public_name_that_is_not_a_component(self):
        self.refused("public names api, which is not one of components.", public="web,api")

    def test_a_confirmation_outside_public(self):
        self.refused("confirmPublic names web, which is not one of public.",
                     confirmPublic="web")
        self.refused("confirmPublic names api, which is not one of public.",
                     components="web,api", public="web", confirmPublic="web,api")

    def test_an_empty_name(self):
        self.refused("public must be names separated by , with no empty name.",
                     public="web,")
        self.refused("confirmPublic must be names separated by , with no empty name.",
                     public="web", confirmPublic=",web")

    def test_close_only_with_another_value(self):
        for value in ("no", "true", ""):
            self.refused("closeOnly must be yes.", closeOnly=value)

    def test_an_empty_public_is_no_public_component(self):
        r, ctx = run(public="")
        self.assertEqual((r.status, ctx.writes), ("unchanged", []))
        self.assertEqual(out(r)["services"][0]["open"], False)
        self.assertEqual((out(r)["opened"], out(r)["closed"], out(r)["unconfirmed"]),
                         ([], [], []))


class TestWithoutPublic(unittest.TestCase):
    """Without `public=` an open service is a fault to repair, and the block is as it
    always was."""

    def test_an_open_service_is_closed_and_set_up_as_any_other(self):
        a = open_reads(service=[ok(OPEN_SERVICE), ok(service())],
                       policy=[ok(OPEN_POLICY), ok(SERVICE_POLICY)])
        r, ctx = run(a)
        self.assertEqual(lines_of(ctx), [GOLDEN["5.3"], GOLDEN["5.4"]])
        self.assertEqual(r.status, "updated")
        self.assertEqual(out(r)["services"], [
            {"component": "web", "exists": True, "asDeclared": True, "differences": [],
             "placeholder": True, "url": "https://demo-web-123456789012.us-central1.run.app"}])
        self.assertEqual(sorted(out(r)), ["created", "differing", "missing", "services",
                                          "updated", "urls", "waiting"])

    def test_the_plan_tells_it_with_the_differences_of_any_service(self):
        r, ctx = run(open_reads(), mode="plan")
        self.assertEqual(out(r)["services"][0]["differences"], ["public", "login", "agent"])
        self.assertNotIn("open", out(r)["services"][0])
        self.assertEqual(ctx.writes, [])

    def test_a_confirmation_alone_is_refused(self):
        r, ctx = run(open_reads(), confirmPublic="web")
        self.assertEqual((r.status, ctx.calls), ("failed", []))


class TestPublicComponent(unittest.TestCase):
    def assert_never_public(self, ctx):
        for argv in ctx.writes:
            for word in NOT_PUBLIC:
                if word == "--allow-unauthenticated" or "add-iam-policy-binding" in argv:
                    self.assertNotIn(word, argv)

    def test_exactly_open_is_as_declared_and_nothing_is_changed(self):
        # The agent is not bound and the person running is not on the allowed list:
        # neither is added, there is no login to get through.
        for mode in ("apply", "plan"):
            with self.subTest(mode=mode):
                r, ctx = run(open_reads(login=ok({})), public="web", mode=mode)
                self.assertEqual((r.status, ctx.writes, r.block["pending"]),
                                 ("unchanged", [], []))
                self.assertEqual(out(r)["services"][0]["asDeclared"], True)
                self.assertEqual(out(r)["services"][0]["differences"], [])
                self.assertEqual(out(r)["services"][0]["open"], True)
                self.assertEqual((out(r)["opened"], out(r)["closed"], out(r)["unconfirmed"]),
                                 ([], [], []))
                self.assertIn(skill.OPEN_LINE % "demo-web", r.lines)
                self.assertFalse(any("through the login" in line for line in r.lines))

    def test_exactly_open_with_a_confirmation_runs_no_write(self):
        r, ctx = run(open_reads(), public="web", confirmPublic="web")
        self.assertEqual((r.status, ctx.writes), ("unchanged", []))

    def test_closed_and_not_confirmed_ends_pending_with_the_question(self):
        r, ctx = run(public="web")
        self.assertEqual((r.status, ctx.writes), ("pending", []))
        self.assertEqual(out(r)["services"][0]["differences"], ["closed"])
        self.assertEqual(out(r)["services"][0]["asDeclared"], False)
        self.assertEqual(out(r)["services"][0]["open"], False)
        self.assertEqual((out(r)["unconfirmed"], out(r)["opened"]), (["web"], []))
        self.assertEqual(r.block["pending"], [
            {"item": "confirm public web", "reason": "manual",
             "how": "Run gcp_deploy-setup again with the same arguments, confirmPublic=web "
                    "and mode=apply."}])
        self.assertEqual(r.lines, [
            "The service demo-web is declared public and is closed: it is opened only with "
            "confirmPublic=web.",
            "Its address is https://demo-web-123456789012.us-central1.run.app.",
            "It still runs the placeholder image: the first deploy of CI replaces it.",
            "This run changed nothing.",
            "Open `demo-web` to the PUBLIC? Anyone on the internet will reach it with no "
            "login.",
            "Nothing was opened: it waits for the confirmation. Run gcp_deploy-setup again "
            "with the same arguments, confirmPublic=web and mode=apply."])
        self.assertNotIn("@", common.render_block(r.block))

    def test_closed_and_not_confirmed_is_set_up_as_any_service(self):
        # The person running is put on the allowed list: the service has a login.
        r, ctx = run(reads(login=[ok({}), ok(LOGIN_POLICY)]), public="web")
        self.assertEqual(lines_of(ctx), [GOLDEN["6f"]])
        self.assertEqual(r.status, "updated")
        self.assertEqual(out(r)["unconfirmed"], ["web"])
        self.assertEqual([p["item"] for p in r.block["pending"]], ["confirm public web"])
        self.assertIn(skill.QUESTION % "demo-web", r.lines)

    def test_closed_and_confirmed_is_opened_by_the_one_write(self):
        a = reads(service=[ok(service()), ok(OPEN_SERVICE)],
                  policy=[ok(SERVICE_POLICY), ok(OPEN_POLICY)])
        r, ctx = run(a, public="web", confirmPublic="web")
        self.assertEqual(lines_of(ctx), [GOLDEN_OPEN])
        self.assertEqual((r.status, r.block["pending"]), ("updated", []))
        self.assertEqual((out(r)["opened"], out(r)["unconfirmed"], out(r)["updated"]),
                         (["web"], [], ["web"]))
        self.assertEqual(out(r)["services"][0]["open"], True)
        self.assertEqual(out(r)["services"][0]["asDeclared"], True)
        self.assertIn(skill.OPENED_LINE % "demo-web", r.lines)
        self.assertNotIn(skill.QUESTION % "demo-web", r.lines)

    def test_the_opening_does_not_let_the_person_in_or_bind_the_agent(self):
        # Closed, the agent not bound, the person not on the list, a setting to repair:
        # the repair runs, then the opening, last; neither 6d2 nor 6f.
        svc = service(**{"metadata/annotations": {"run.googleapis.com/maxScale": "3",
                                                  "run.googleapis.com/iap-enabled": "true"}})
        a = reads(service=[ok(svc), ok(OPEN_SERVICE)], policy=ok(OPEN_POLICY), login=ok({}))
        r, ctx = run(a, public="web", confirmPublic="web")
        self.assertEqual(lines_of(ctx), [
            "gcloud run services update demo-web --min=0 --max=2 --region=us-central1 "
            "--project=%s --quiet" % PID, GOLDEN_OPEN])
        self.assertEqual((r.status, r.block["pending"]), ("updated", []))

    def test_the_settings_are_set_before_the_opening(self):
        a = reads(service=[ok(service()), ok(OPEN_SERVICE)],
                  policy=[ok(SERVICE_POLICY), ok(OPEN_POLICY)])
        r, ctx = run(a, public="web", confirmPublic="web", env="web:A=1")
        w = lines_of(ctx)
        self.assertEqual(len(w), 2)
        self.assertIn("--update-env-vars=^##^A=1", w[0])
        self.assertEqual(w[1], GOLDEN_OPEN)

    def test_half_open_is_closed_whole_without_a_confirmation(self):
        for name, svc, pol, expected in (
                ("the invoker check off", INVOKER_OFF, SERVICE_POLICY, [GOLDEN["5.4"]]),
                ("the login off", LOGIN_OFF, OPEN_POLICY, [GOLDEN["5.3"]]),
                ("open with the agent bound", OPEN_SERVICE, SERVICE_POLICY,
                 [GOLDEN["5.3"], GOLDEN["5.4"]]),
                ("a public member", OPEN_SERVICE, PUBLIC_MEMBER,
                 [GOLDEN["5.2"], GOLDEN["5.3"], GOLDEN["5.4"]])):
            with self.subTest(shape=name):
                a = reads(service=[ok(svc), ok(service())],
                          policy=[ok(pol), ok(SERVICE_POLICY)])
                r, ctx = run(a, public="web")
                self.assertEqual(lines_of(ctx), expected)
                self.assertEqual(r.status, "updated")
                self.assertEqual((out(r)["closed"], out(r)["opened"], out(r)["unconfirmed"]),
                                 (["web"], [], ["web"]))
                self.assertEqual(out(r)["services"][0]["differences"], ["closed"])
                self.assertEqual(out(r)["services"][0]["open"], False)
                self.assertEqual([p["item"] for p in r.block["pending"]],
                                 ["confirm public web"])
                self.assertIn(skill.QUESTION % "demo-web", r.lines)

    def test_half_open_is_told_with_the_differences_of_any_service(self):
        for svc, pol, words in ((INVOKER_OFF, SERVICE_POLICY, ["public"]),
                                (LOGIN_OFF, OPEN_POLICY, ["login", "agent"]),
                                (OPEN_SERVICE, SERVICE_POLICY, ["public", "login"]),
                                (OPEN_SERVICE, PUBLIC_MEMBER, ["public", "login", "agent"])):
            r, ctx = run(reads(service=ok(svc), policy=ok(pol)), public="web", mode="plan")
            self.assertEqual(out(r)["services"][0]["differences"], words)
            self.assertEqual(out(r)["services"][0]["open"], False)
            self.assertEqual((r.status, ctx.writes), ("would-update", []))
            self.assertIn(skill.WOULD_CLOSE_WHOLE % "demo-web", r.lines)

    def test_half_open_and_confirmed_is_closed_whole_then_opened_last(self):
        a = reads(service=[ok(INVOKER_OFF), ok(OPEN_SERVICE)],
                  policy=[ok(SERVICE_POLICY), ok(OPEN_POLICY)])
        r, ctx = run(a, public="web", confirmPublic="web")
        self.assertEqual(lines_of(ctx), [GOLDEN["5.4"], GOLDEN_OPEN])
        self.assertEqual((out(r)["closed"], out(r)["opened"]), (["web"], ["web"]))

    def test_a_public_member_of_the_login_is_removed_and_the_service_stays_open(self):
        login = policy(("roles/iap.httpsResourceAccessor", ["allUsers"]))
        r, ctx = run(open_reads(login=[ok(login), ok({})]), public="web")
        self.assertEqual(lines_of(ctx), [GOLDEN["5.1"]])
        self.assertEqual((out(r)["closed"], out(r)["services"][0]["open"]), ([], True))

    def test_a_missing_service_is_created_closed_and_opened_when_confirmed(self):
        a = reads(service=[MISSING_SERVICE, ok(OPEN_SERVICE)],
                  account=[MISSING_ACCOUNT, ok(ACCOUNT_POLICY)],
                  policy=ok(OPEN_POLICY), login=ok({}))
        r, ctx = run(a, public="web", confirmPublic="web")
        self.assertEqual(ctx.writes, [split(GOLDEN[k]) for k in ("6a", "6b", "6c", "6e")]
                         + [GOLDEN_OPEN.split(" ")])
        self.assertIn("--no-allow-unauthenticated", ctx.writes[2])
        self.assertIn("--iap", ctx.writes[2])
        self.assertEqual((r.status, r.block["pending"]), ("created", []))
        self.assertEqual((out(r)["created"], out(r)["opened"]), (["web"], ["web"]))

    def test_a_missing_service_not_confirmed_is_created_closed_and_asked(self):
        a = reads(service=[MISSING_SERVICE, ok(service())],
                  account=[MISSING_ACCOUNT, ok(ACCOUNT_POLICY)])
        r, ctx = run(a, public="web")
        self.assertEqual(ctx.writes, [split(GOLDEN[k]) for k in ("6a", "6b", "6c", "6e",
                                                                  "6f")])
        self.assertEqual(r.status, "created")
        self.assertEqual((out(r)["opened"], out(r)["unconfirmed"]), ([], ["web"]))
        self.assertEqual([p["item"] for p in r.block["pending"]], ["confirm public web"])

    def test_the_plan_of_a_missing_public_service(self):
        a = reads(service=MISSING_SERVICE, account=MISSING_ACCOUNT)
        r, ctx = run(a, public="web", mode="plan")
        self.assertIn(skill.CLOSED_LINE % ("demo-web", "web"), r.lines)
        self.assertEqual((r.status, ctx.writes, out(r)["unconfirmed"]),
                         ("would-create", [], ["web"]))
        r, ctx = run(a, public="web", confirmPublic="web", mode="plan")
        self.assertIn(skill.WOULD_OPEN % "demo-web", r.lines)
        self.assertEqual((ctx.writes, out(r)["unconfirmed"]), ([], []))

    def test_the_plan_of_a_closed_public_service(self):
        r, ctx = run(public="web", mode="plan")
        self.assertEqual((r.status, ctx.writes), ("would-update", []))
        self.assertIn("The service demo-web (https://demo-web-123456789012.us-central1.run.app)"
                      " differs: closed.", r.lines)
        self.assertIn(skill.CLOSED_LINE % ("demo-web", "web"), r.lines)
        r, ctx = run(public="web", confirmPublic="web", mode="plan")
        self.assertIn(skill.WOULD_OPEN % "demo-web", r.lines)
        self.assertEqual(ctx.writes, [])

    def test_a_failed_opening(self):
        r, ctx = run(writes={"run services update demo-web --no-iap": DENIED},
                     public="web", confirmPublic="web")
        self.assertEqual(lines_of(ctx), [GOLDEN_OPEN])
        self.assertEqual(r.status, "failed")
        self.assertIn(skill.OPEN_FAILED % "demo-web", r.lines)
        self.assertEqual(out(r)["opened"], [])
        self.assertEqual(r.block["pending"], [{"item": "web: closed",
                                               "reason": skill.REASON_FAILED,
                                               "how": skill.HOW}])
        self.assertNotIn("secret-text", common.render_answer(r))

    def test_a_failed_pass_opens_nothing(self):
        r, ctx = run(reads(service=ok(INVOKER_OFF)),
                     writes={"run services update demo-web --invoker-iam-check": DENIED},
                     public="web", confirmPublic="web")
        self.assertEqual(lines_of(ctx), [GOLDEN["5.4"]])
        self.assertEqual((r.status, out(r)["opened"]), ("failed", []))

    def test_only_the_component_named_is_open(self):
        # Both services are exactly open; only web is declared public: api is closed by
        # the pass, and nothing opens it, whatever the confirmation says of web.
        a = {
            "projects describe": ok("123456789012\n"),
            "config get-value account": ok(ME + "\n"),
            "run services describe demo-web": ok(OPEN_SERVICE),
            "run services get-iam-policy demo-web": ok(OPEN_POLICY),
            "run services describe demo-api": ok(OPEN_SERVICE),
            "run services get-iam-policy demo-api": ok(OPEN_POLICY),
            "iam service-accounts get-iam-policy": ok(ACCOUNT_POLICY),
            "iap web get-iam-policy": ok(LOGIN_POLICY),
        }
        r, ctx = run(a, components="web,api", public="web", confirmPublic="web")
        w = lines_of(ctx)
        self.assertEqual(w[:2], [GOLDEN["5.3"].replace("demo-web", "demo-api"),
                                 GOLDEN["5.4"].replace("demo-web", "demo-api")])
        self.assertFalse(any("demo-web" in line.split(" ")[4] for line in w))
        self.assertFalse(any("--no-iap" in line for line in w))
        self.assertEqual(out(r)["closed"], ["api"])
        self.assert_never_public(ctx)

    def test_no_run_passes_a_public_flag_or_member(self):
        for a, over in ((reads(), {"public": "web", "confirmPublic": "web"}),
                        (reads(service=[MISSING_SERVICE, ok(service())],
                               account=[MISSING_ACCOUNT, ok(ACCOUNT_POLICY)]),
                         {"public": "web", "confirmPublic": "web"}),
                        (reads(service=ok(OPEN_SERVICE), policy=ok(PUBLIC_MEMBER)),
                         {"public": "web"}),
                        (reads(service=ok(OPEN_SERVICE), policy=ok(PUBLIC_MEMBER)),
                         {"public": "web", "closeOnly": "yes"})):
            _r, ctx = run(a, **over)
            self.assertTrue(ctx.writes)
            for argv in ctx.writes:
                self.assertNotIn("--allow-unauthenticated", argv)
                if "--member=allUsers" in argv or "--member=allAuthenticatedUsers" in argv:
                    self.assertIn("remove-iam-policy-binding", argv)


# ---------------------------------------------------------------------------
# closeOnly=yes

CLOSE_ARGS = {"projectId": PID, "project": "demo", "environment": "dev",
              "region": "us-central1", "components": "web", "closeOnly": "yes",
              "mode": "apply"}
PASS_WRITES = ("--iap", "--invoker-iam-check", "remove-iam-policy-binding")


def close(reads_=None, writes=None, **over):
    args = dict(CLOSE_ARGS, **over)
    args = {k: v for k, v in args.items() if v is not None}
    common.reset_wait_budget()
    ctx = FakeContext(args, reads_ if reads_ is not None else reads(), writes)
    return skill.run(dict(args), ctx), ctx


class TestCloseOnly(unittest.TestCase):
    def assert_only_the_pass(self, ctx):
        for argv in ctx.writes:
            self.assertTrue(any(word in argv for word in PASS_WRITES), argv)
            self.assertNotIn("deploy", argv)
            self.assertNotIn("add-iam-policy-binding", argv)
            self.assertNotIn("--no-iap", argv)
        self.assertFalse(any(c.startswith(("config get-value", "iam service-accounts"))
                             for c in ctx.calls))

    def test_it_needs_only_its_six_arguments(self):
        r, ctx = close()
        self.assertEqual((r.status, ctx.writes, r.block["pending"]), ("unchanged", [], []))
        self.assertEqual(ctx.calls, [
            "projects describe %s --format=value(projectNumber)" % PID,
            "run services describe demo-web --project=%s --region=us-central1 --format=json"
            % PID,
            "run services get-iam-policy demo-web --project=%s --region=us-central1 "
            "--format=json" % PID,
            "iap web get-iam-policy --resource-type=cloud-run --service=demo-web "
            "--region=us-central1 --project=%s --format=json" % PID])
        self.assertEqual(out(r), {"closeOnly": True, "missing": [], "toClose": [],
                                  "closed": [],
                                  "services": [{"component": "web", "exists": True,
                                                "open": False}]})
        self.assertEqual(r.lines, [skill.CLOSE_NOTHING % "demo-web",
                                   "This run changed nothing.", skill.CLOSE_ONLY_END])

    def test_each_of_the_five_is_required(self):
        for key in skill.REQUIRED_TO_CLOSE:
            r, ctx = close(**{key: None})
            self.assertEqual((r.status, ctx.calls), ("failed", []))
            self.assertEqual(r.lines, ["%s is missing." % key])
            self.assertEqual(out(r), {"closeOnly": True, "services": [], "missing": [],
                                      "toClose": [], "closed": []})

    def test_the_other_arguments_are_not_read(self):
        # Values the full run refuses, and a confirmation: none is read.
        r, ctx = close(open_reads(), public="web", maxInstances="99", cpu="7", memory="1",
                       ciAccount="x", placeholderImage="example.com/x", env="bad",
                       confirmPublic="api")
        self.assertEqual((r.status, ctx.writes), ("unchanged", []))
        self.assertEqual(out(r)["services"], [{"component": "web", "exists": True,
                                               "open": True}])
        self.assertIn(skill.OPEN_LINE % "demo-web", r.lines)

    def test_a_public_name_outside_components_is_still_refused(self):
        r, ctx = close(public="api")
        self.assertEqual((r.status, ctx.calls), ("failed", []))

    def test_an_open_service_no_longer_declared_public_is_closed(self):
        for public in (None, ""):
            a = open_reads(service=[ok(OPEN_SERVICE), ok(service())],
                           policy=[ok(OPEN_POLICY), ok(SERVICE_POLICY)])
            r, ctx = close(a, public=public)
            self.assertEqual(lines_of(ctx), [GOLDEN["5.3"], GOLDEN["5.4"]])
            self.assertEqual((r.status, r.block["pending"]), ("updated", []))
            self.assertEqual((out(r)["closed"], out(r)["toClose"]), (["web"], []))
            self.assertEqual(out(r)["services"][0]["open"], False)
            self.assertEqual(r.lines, [skill._PASS_DONE["login"] % "demo-web",
                                       skill._PASS_DONE["invoker"] % "demo-web",
                                       skill.CLOSE_ONLY_END])
            self.assert_only_the_pass(ctx)

    def test_a_declared_public_service_half_open_is_closed_whole(self):
        a = reads(service=[ok(OPEN_SERVICE), ok(service())],
                  policy=[ok(PUBLIC_MEMBER), ok(SERVICE_POLICY)])
        r, ctx = close(a, public="web")
        self.assertEqual(lines_of(ctx), [GOLDEN["5.2"], GOLDEN["5.3"], GOLDEN["5.4"]])
        self.assertEqual((r.status, out(r)["closed"]), ("updated", ["web"]))
        self.assert_only_the_pass(ctx)

    def test_nothing_else_is_repaired(self):
        # Behind the login, with a setting that differs, the agent not bound, the CI
        # account without its role and the person not on the list: closeOnly leaves all.
        svc = service(**{"metadata/annotations": {"run.googleapis.com/maxScale": "9",
                                                  "run.googleapis.com/iap-enabled": "true"}})
        r, ctx = close(reads(service=ok(svc), policy=ok({}), login=ok({})))
        self.assertEqual((r.status, ctx.writes), ("unchanged", []))

    def test_a_missing_service_is_not_created(self):
        r, ctx = close(reads(service=MISSING_SERVICE), public="web")
        self.assertEqual((r.status, ctx.writes), ("unchanged", []))
        self.assertEqual((out(r)["missing"], out(r)["services"]),
                         (["web"], [{"component": "web", "exists": False, "open": False}]))
        self.assertEqual(len(ctx.calls), 2)
        self.assertIn(skill.CLOSE_MISSING % "demo-web", r.lines)

    def test_the_plan_says_what_would_be_closed_and_writes_nothing(self):
        r, ctx = close(open_reads(), mode="plan")
        self.assertEqual((r.status, ctx.writes), ("would-update", []))
        self.assertEqual((out(r)["toClose"], out(r)["closed"]), (["web"], []))
        self.assertEqual(r.lines, [
            "The service demo-web would be closed: its login would be turned on, its "
            "invoker check would be turned back on.", "This plan changed nothing."])
        r, ctx = close(open_reads(), mode=None, public="web")
        self.assertEqual((r.status, ctx.writes, r.block["mode"]), ("unchanged", [], "plan"))

    def test_read_only_refuses_the_pass(self):
        args = dict(CLOSE_ARGS)
        ctx = FakeContext(args, open_reads(), None, True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(args), ctx)
        self.assertEqual(ctx.writes, [])

    def test_a_failed_command_of_the_pass_is_failed(self):
        r, ctx = close(open_reads(),
                       writes={"run services update demo-web --iap": DENIED})
        self.assertEqual(lines_of(ctx), [GOLDEN["5.3"], GOLDEN["5.4"]])
        self.assertEqual(r.status, "failed")
        self.assertEqual(out(r)["toClose"], ["web"])
        self.assertEqual(r.block["pending"], [{"item": "web: close",
                                               "reason": skill.REASON_FAILED,
                                               "how": skill.HOW_CLOSE}])
        self.assertIn(skill.STILL_NO_LOGIN % "demo-web", r.lines)
        self.assertIn(skill.RUN_AGAIN_NOW, r.lines)
        self.assertNotIn("secret-text", common.render_answer(r))

    def test_a_service_read_open_after_the_pass_is_failed(self):
        r, ctx = close(open_reads())  # the reads after the change still show it open
        self.assertEqual(lines_of(ctx), [GOLDEN["5.3"], GOLDEN["5.4"]])
        self.assertEqual((r.status, out(r)["toClose"]), ("failed", ["web"]))
        self.assertIn(skill.CLOSE_STILL % "demo-web", r.lines)
        self.assertEqual(r.block["pending"], [{"item": "web: close",
                                               "reason": skill.REASON_NOT_CLOSED,
                                               "how": skill.HOW_CLOSE}])

    def test_a_failed_read_after_the_pass_is_failed(self):
        r, ctx = close(open_reads(service=[ok(OPEN_SERVICE), DENIED]))
        self.assertEqual(r.status, "failed")
        self.assertEqual(r.block["pending"], [{"item": "web: read",
                                               "reason": skill.REASON_READ,
                                               "how": skill.HOW_CLOSE}])
        self.assertIn(skill.CLOSE_UNREAD % "demo-web", r.lines)

    def test_a_failed_read_changes_nothing(self):
        r, ctx = close(reads(policy=DENIED))
        self.assertEqual((r.status, ctx.writes), ("failed", []))
        self.assertEqual(r.lines, [skill.CLOSE_READ_FAILED % ("demo-web", PID)])

    def test_a_second_run_finds_nothing_to_close(self):
        r, ctx = close(public="")
        self.assertEqual((r.status, ctx.writes, out(r)["closed"]), ("unchanged", [], []))

    def test_the_block_holds_no_e_mail(self):
        login = policy(("roles/iap.httpsResourceAccessor", ["user:" + ME, "allUsers"]))
        r, ctx = close(reads(login=[ok(login), ok(LOGIN_POLICY)]))
        self.assertEqual(lines_of(ctx), [GOLDEN["5.1"]])
        self.assertEqual(r.status, "updated")
        self.assertNotIn("@", common.render_block(r.block))


class TimeLimitContext(FakeContext):
    """The run's time limit is reached while its `at`-th write is still running."""

    def __init__(self, args, reads_, at):
        FakeContext.__init__(self, args, reads_)
        self.at = at

    def execute(self, argv, timeout=None):
        if len(self.writes) + 1 == self.at:
            self.writes.append(list(argv))
            raise common.TimeLimit(argv)
        return FakeContext.execute(self, argv, timeout)


class TestAborted(unittest.TestCase):
    def aborted(self, at):
        a = reads(service=[MISSING_SERVICE, ok(service())], account=[MISSING_ACCOUNT,
                                                                     ok(ACCOUNT_POLICY)],
                  login=ok(LOGIN_POLICY))
        common.reset_wait_budget()
        ctx = TimeLimitContext(dict(ARGS), a, at)
        r, code, why = common.run_skill(skill, dict(ARGS), ctx)
        self.assertEqual((code, why), (common.EXIT_SOFTWARE, "time limit reached"))
        self.assertEqual(r.status, "failed")
        self.assertEqual(r.block["cost"], common.ABORTED_COST)
        self.assertEqual((r.lines[0], r.lines[-1]),
                         (common.TIME_LIMIT_SENTENCE, common.READ_STATE_SENTENCE))
        return r, ctx

    def test_after_the_first_write_it_says_what_may_exist(self):
        for at in (2, 3):  # the act-as grant after the account, the deploy
            with self.subTest(at=at):
                r, ctx = self.aborted(at)
                self.assertEqual(len(ctx.writes), at)
                self.assertTrue(r.lines[1].startswith(
                    "Before it stopped, this run had already run these writes: `gcloud iam "
                    "service-accounts create demo-web "), r.lines[1])
                self.assertEqual(r.lines[2:-1], [skill.ABORT_LINE])
                self.assertIn("running this skill again with the same arguments goes on",
                              skill.ABORT_LINE)

    def test_the_first_write_itself_is_still_running(self):
        r, ctx = self.aborted(1)
        self.assertEqual(len(ctx.writes), 1)
        self.assertEqual(len(r.lines), 3)



class TestCloseOnlyAnUndeclaredComponent(unittest.TestCase):
    """Stage 6.1b: the orchestrator passes closeOnly=yes the undeclared components alone,
    without public=. Such a call closes an open service of a component in `components`,
    and reads or touches no other service (here web, declared public and open)."""

    def test_it_closes_the_undeclared_one_and_touches_no_other(self):
        old = service(**{"metadata/name": "demo-old",
                         "metadata/labels": {"aleogr-project": "demo",
                                             "aleogr-environment": "dev",
                                             "aleogr-component": "old"},
                         "metadata/annotations": OPEN_ANNOTATIONS})
        closed_old = service(**{"metadata/name": "demo-old"})
        a = reads()
        a.update({
            "run services describe demo-old": [ok(old), ok(closed_old)],
            "run services get-iam-policy demo-old": [ok(PUBLIC_MEMBER), ok(OPEN_POLICY)],
            "iap web get-iam-policy --resource-type=cloud-run --service=demo-old": ok({}),
            # The declared public service: open, and never to be read or touched here.
            "run services describe demo-web": ok(OPEN_SERVICE),
            "run services get-iam-policy demo-web": ok(OPEN_POLICY),
        })
        r, ctx = close(a, components="old")
        self.assertEqual(r.status, "updated")
        self.assertEqual((out(r)["closed"], out(r)["toClose"]), (["old"], []))
        self.assertEqual(out(r)["services"], [{"component": "old", "exists": True,
                                               "open": False}])
        self.assertEqual(lines_of(ctx), [
            GOLDEN["5.2"].replace("demo-web", "demo-old"),
            GOLDEN["5.3"].replace("demo-web", "demo-old"),
            GOLDEN["5.4"].replace("demo-web", "demo-old")])
        for call in ctx.calls:
            self.assertNotIn("demo-web", call)
            if call.startswith(("run services", "iap web", "WRITE")):
                self.assertIn("demo-old", call)
        self.assertNotIn("--no-iap", " ".join(" ".join(w) for w in ctx.writes))

    def test_without_public_it_keeps_nothing_open(self):
        # The same component exactly open: without public= the pass closes it whole.
        old = service(**{"metadata/name": "demo-old",
                         "metadata/annotations": OPEN_ANNOTATIONS})
        a = reads(service=[ok(old), ok(service(**{"metadata/name": "demo-old"}))],
                  policy=[ok(OPEN_POLICY), ok(SERVICE_POLICY)])
        r, ctx = close(a, components="old")
        self.assertEqual(lines_of(ctx), [GOLDEN["5.3"].replace("demo-web", "demo-old"),
                                         GOLDEN["5.4"].replace("demo-web", "demo-old")])
        self.assertEqual((r.status, out(r)["closed"]), ("updated", ["old"]))


if __name__ == "__main__":
    unittest.main()

"""Unit tests of gcp_environment-remove: its arguments, its golden commands (the eight
reads with the providers', the one delete, and that they are this skill's only), each
kind of finding, the reads not made when an API is off, the role on the shared project
that keeps the project, the read after the delete, a read that fails, and that nothing
of gcloud's answer is printed but the first line of a refused delete. The scenarios
environment-remove-* cover the rest, in the direct mode.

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

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_environment-remove"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P = "aleogr-dev-demo-ab12"
R = "us-central1"
SHARED = "demo-shared-1"
NUMBER = "123456789012"
TOOLING = ["cloudresourcemanager", "artifactregistry", "iam", "iamcredentials", "sts", "run",
           "iap", "sqladmin"]
SERVICES = ",".join(n + ".googleapis.com" for n in TOOLING)
ARGS = {"projectId": P, "project": "demo", "environment": "dev", "region": R,
        "services": SERVICES, "sharedProjectId": SHARED, "mode": "apply"}

DESCRIBE = "gcloud projects describe %s --format=json" % P
ENABLED = "gcloud services list --enabled --project=%s --format=value(config.name)" % P
BUCKETS = "gcloud storage buckets list --project=%s --format=json" % P
RUN = "gcloud run services list --region=%s --project=%s --format=json" % (R, P)
ACCOUNTS = "gcloud iam service-accounts list --project=%s --format=json" % P
REPOSITORIES = ("gcloud artifacts repositories list --project=%s --location=all --format=json"
                % P)
POOLS = ("gcloud iam workload-identity-pools list --location=global --project=%s "
         "--format=json" % P)
PROVIDERS = ("gcloud iam workload-identity-pools providers list "
             "--workload-identity-pool=github --location=global --project=%s --format=json"
             % P)
POLICY = "gcloud projects get-iam-policy %s --format=json" % SHARED
# The write, word for word, as the plan of stage 6.1c-2 gives it.
DELETE = "gcloud projects delete %s --quiet" % P
READS = [DESCRIBE, ENABLED, BUCKETS, RUN, ACCOUNTS, REPOSITORIES, POOLS, PROVIDERS, POLICY]


def ok(obj=""):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


DENIED = err("(gcloud.x) PERMISSION_DENIED: secret-text for demo-user@example.com")


def project(state="ACTIVE", labels=None, number=NUMBER):
    return ok({"projectId": P, "projectNumber": number, "lifecycleState": state,
               "labels": {"aleogr-project": "demo", "aleogr-environment": "dev"}
               if labels is None else labels})


def enabled(extra=(), less=()):
    names = [n for n in TOOLING + ["cloudapis", "storage", "pubsub", "logging"]
             if n not in less] + list(extra)
    return ok("".join(n + ".googleapis.com\n" for n in names))


def svc(name="demo-web", component="web", account=None, labels=None):
    return {"metadata": {"name": name, "labels": labels if labels is not None else {
        "aleogr-project": "demo", "aleogr-environment": "dev",
        "aleogr-component": component}},
        "spec": {"template": {"spec": {
            "serviceAccountName": account or "%s@%s.iam.gserviceaccount.com" % (name, P)}}}}


def account(local, domain=None):
    return {"email": "%s@%s" % (local, domain or "%s.iam.gserviceaccount.com" % P)}


OWN_ACCOUNTS = [account("demo-web"), account("demo-ci"),
                account(NUMBER + "-compute", "developer.gserviceaccount.com"),
                account(P, "appspot.gserviceaccount.com")]


def repo(name="demo", location=R, pid=P):
    return {"name": "projects/%s/locations/%s/repositories/%s" % (pid, location, name)}


def pool(name="github", state="ACTIVE"):
    return {"name": "projects/%s/locations/global/workloadIdentityPools/%s" % (NUMBER, name),
            "state": state}


def provider(name="github", state="ACTIVE"):
    return {"name": "projects/%s/locations/global/workloadIdentityPools/github/providers/%s"
                    % (NUMBER, name), "state": state}


def policy(*members):
    return ok({"bindings": [{"role": "roles/cloudsql.client", "members": [
        "serviceAccount:other-web@aleogr-dev-other-cd34.iam.gserviceaccount.com"]
        + list(members)}], "etag": "x"})


def clean(**over):
    """The answers of a project that holds only what the tooling made."""
    a = {DESCRIBE: [project(), project("DELETE_REQUESTED")], ENABLED: [enabled()],
         BUCKETS: [ok([])], RUN: [ok([svc()])], ACCOUNTS: [ok(OWN_ACCOUNTS)],
         REPOSITORIES: [ok([repo()])], POOLS: [ok([pool()])], PROVIDERS: [ok([provider()])],
         POLICY: [policy()], DELETE: [ok("Deleted [https://example.invalid/%s].\n" % P)]}
    a.update(over)
    return a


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


def run(answers, **over):
    args = {k: v for k, v in dict(ARGS, **over).items() if v is not None}
    ctx = FakeContext(args, answers)
    return skill.run(dict(args), ctx), ctx


def out(r):
    return r.block["outputs"]


def text_of(r):
    return "\n".join(r.lines) + "\n" + common.render_block(r.block)


def found(r):
    return [(f["kind"], f["name"]) for f in out(r)["findings"]]


class TestArguments(unittest.TestCase):
    def test_each_rule_is_refused_before_any_command(self):
        cases = [
            ({"projectId": None}, "projectId is missing."),
            ({"project": None}, "project is missing."),
            ({"environment": None}, "environment is missing."),
            ({"region": None}, "region is missing."),
            ({"services": None}, "services is missing."),
            ({"environment": "qa"}, "environment must be dev, hom or prd."),
            ({"region": "central"}, "region is not a Google Cloud region name"),
            ({"services": "run.googleapis.com,"}, "services must be API names"),
            ({"services": "run"}, "services must be API names"),
            ({"sharedProjectId": "X"}, "sharedProjectId is not a GCP project id."),
            ({"sharedProjectId": P}, "sharedProjectId is the project itself"),
            ({"mode": "now"}, "mode must be plan or apply."),
            ({"components": "web"}, "components is not an argument of gcp_environment-remove."),
            ({"force": "yes"}, "force is not an argument of gcp_environment-remove."),
        ]
        for over, sentence in cases:
            with self.subTest(over=over):
                r, ctx = run(clean(), **over)
                self.assertEqual(r.status, "failed")
                self.assertTrue(any(line.startswith(sentence) for line in r.lines), r.lines)
                self.assertEqual(ctx.ran, [])
                self.assertEqual(out(r)["state"], None)

    def test_an_id_of_another_form_is_refused(self):
        # The shared project's, another environment's, another project's, no random part.
        for pid in ("aleogr-shared-zz99", SHARED, "aleogr-hom-demo-ab12",
                    "aleogr-dev-other-ab12", "aleogr-dev-demo", "aleogr-dev-demo-web-ab12",
                    "demo-dev-ab12xy"):
            with self.subTest(pid=pid):
                r, ctx = run(clean(), projectId=pid)
                self.assertEqual(r.status, "failed")
                self.assertEqual(
                    r.lines[0],
                    "projectId is not the GCP project of the environment dev of the project "
                    "demo (aleogr-dev-demo-<random>).")
                self.assertEqual(ctx.ran, [])


class TestGoldenCommands(unittest.TestCase):
    def test_the_reads_in_order_and_the_delete(self):
        r, ctx = run(clean())
        self.assertEqual(ctx.ran, READS + [DELETE, DESCRIBE])
        self.assertEqual(ctx.writes, [DELETE])
        self.assertEqual(r.status, "removed")
        self.assertEqual(out(r), {"projectId": P, "state": "removed", "findings": [],
                                  "sharedRoles": False})
        self.assertEqual(r.lines, [
            "Removed the GCP project %s." % P,
            "Google keeps the GCP project %s for 30 days: gcloud projects undelete %s brings "
            "it back in that time. An environment declared again gets a new GCP project."
            % (P, P)])
        self.assertEqual(r.block["pending"], [])
        self.assertNotIn("example.invalid", text_of(r))

    def test_each_command_passes_its_allowlist(self):
        self.assertEqual(" ".join(skill.delete_command(P)), DELETE)
        self.assertIsNone(common.write_refusal(SKILL, skill.delete_command(P), root=ROOT))
        self.assertIsNotNone(common.write_refusal(SKILL, skill.delete_command(SHARED),
                                                  root=ROOT))
        for line in READS:
            self.assertIsNone(common.read_refusal(line.split(" ")), line)
            self.assertIsNotNone(common.write_refusal(SKILL, line.split(" "), root=ROOT))

    def test_the_google_own_services_are_the_27_of_the_proof(self):
        own = skill.GOOGLE_OWN_SERVICES
        self.assertEqual(len(own), 27)
        self.assertEqual(len(set(own)), 27)
        self.assertTrue(all(n.endswith(".googleapis.com") for n in own))
        # None of the tooling's own, and nothing that holds what the check cannot see
        # beyond the plan's known limit.
        for name in TOOLING + ["secretmanager", "compute", "firestore", "cloudfunctions",
                               "cloudscheduler", "billingbudgets"]:
            self.assertNotIn(name + ".googleapis.com", own)
        for name in ("bigquery", "pubsub", "datastore", "storage", "logging", "cloudapis"):
            self.assertIn(name + ".googleapis.com", own)


class TestPlan(unittest.TestCase):
    def test_a_plan_reads_and_never_deletes(self):
        for mode in ("plan", None):
            r, ctx = run(clean(), mode=mode)
            self.assertEqual(ctx.ran, READS)
            self.assertEqual(ctx.writes, [])
            self.assertEqual(r.status, "would-remove")
            self.assertEqual(r.block["mode"], "plan")
            self.assertEqual(out(r)["state"], "removable")
            self.assertEqual(r.lines, [
                "A run with mode=apply would delete the GCP project %s, with every service, "
                "account and image in it." % P])

    def test_read_only_never_deletes(self):
        ctx = FakeContext(dict(ARGS), clean(), read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(ARGS), ctx)
        self.assertEqual(ctx.writes, [])


class TestAbsent(unittest.TestCase):
    def test_not_found_and_being_deleted_read_nothing_else(self):
        cases = [(err("(gcloud.projects.describe) NOT_FOUND: Requested entity was not found."),
                  "The GCP project %s does not exist." % P),
                 (project("DELETE_REQUESTED"),
                  "The GCP project %s is already being deleted: Google keeps it for 30 days "
                  "from its delete." % P)]
        for answer, line in cases:
            with self.subTest(line=line):
                r, ctx = run(clean(**{DESCRIBE: [answer]}))
                self.assertEqual(ctx.ran, [DESCRIBE])
                self.assertEqual(r.status, "unchanged")
                self.assertEqual(out(r)["state"], "absent")
                self.assertEqual(r.lines, [line])

    def test_a_project_that_cannot_be_read_is_not_absent(self):
        # PERMISSION_DENIED says "or it may not exist": it is not "missing".
        for answer in (DENIED, ok(""), ok("[]"), ok({"projectId": "aleogr-dev-other-cd34",
                                                     "lifecycleState": "ACTIVE",
                                                     "projectNumber": NUMBER}),
                       project("DELETE_IN_PROGRESS"), project(number=None),
                       project(number="abc")):
            r, ctx = run(clean(**{DESCRIBE: [answer]}))
            self.assertEqual(r.status, "failed")
            self.assertEqual(out(r)["state"], "failed")
            self.assertEqual(ctx.ran, [DESCRIBE])
            self.assertNotIn("secret-text", text_of(r))
            self.assertNotIn("@", text_of(r))


class TestFindings(unittest.TestCase):
    def blocked(self, last=-1, **over):
        r, ctx = run(clean(**over))
        self.assertEqual(r.status, "blocked")
        self.assertEqual(out(r)["state"], "blocked")
        self.assertEqual(ctx.writes, [])
        self.assertEqual(r.lines[last], "The GCP project %s is not removed: it holds what this "
                                      "tooling did not make, and needs attention." % P)
        self.assertEqual([p["reason"] for p in r.block["pending"]], ["blocked"])
        # No read stops the others.
        self.assertEqual(ctx.ran, READS)
        return r

    def test_a_label(self):
        for labels, names in (({"aleogr-project": "other", "aleogr-environment": "dev"},
                               ["aleogr-project=demo"]),
                              ({"aleogr-project": "demo", "aleogr-environment": "hom"},
                               ["aleogr-environment=dev"]),
                              ({}, ["aleogr-project=demo", "aleogr-environment=dev"])):
            r = self.blocked(**{DESCRIBE: [project(labels=labels)]})
            self.assertEqual(found(r), [("label", n) for n in names])
            self.assertEqual(r.lines[0], "The GCP project does not have the label %s that the "
                                         "tooling gave it." % names[0])
            self.assertNotIn("other", text_of(r).replace("another", ""))

    def test_an_api(self):
        r = self.blocked(**{ENABLED: [enabled(["secretmanager", "compute"])]})
        self.assertEqual(found(r), [("api", "compute.googleapis.com"),
                                    ("api", "secretmanager.googleapis.com")])
        self.assertEqual(r.lines[0], "The GCP project has the API compute.googleapis.com "
                                     "enabled, which the tooling did not enable.")

    def test_an_api_of_the_tooling_s_list_is_one_only_when_passed(self):
        r, _ctx = run(clean(), services=SERVICES.replace(",sqladmin.googleapis.com", ""))
        self.assertEqual(found(r), [("api", "sqladmin.googleapis.com")])

    def test_a_bucket(self):
        r = self.blocked(**{BUCKETS: [ok([{"name": "demo-uploads"}, {"name": "a.b_c"}])]})
        self.assertEqual(found(r), [("bucket", "a.b_c"), ("bucket", "demo-uploads")])
        self.assertIn("The GCP project holds the bucket demo-uploads, which the tooling did "
                      "not make.", r.lines)

    def test_a_service(self):
        cases = [svc("handmade", "x", labels={}),
                 svc("demo-api", "api", labels={"aleogr-project": "demo",
                                                "aleogr-environment": "hom",
                                                "aleogr-component": "api"}),
                 svc("demo-api", "api", account="other@%s.iam.gserviceaccount.com" % P)]
        for other in cases:
            name = other["metadata"]["name"]
            r = self.blocked(**{RUN: [ok([svc(), other])]})
            self.assertEqual(found(r), [("service", name)])
            self.assertEqual(r.lines[0], "The GCP project holds the service %s, which the "
                                         "tooling did not make." % name)

    def test_an_account(self):
        others = [account("uploader"), account("demo"), account("other-web"),
                  account("999999999999-compute", "developer.gserviceaccount.com"),
                  account("aleogr-dev-other-cd34", "appspot.gserviceaccount.com"),
                  account("demo-web", "aleogr-dev-other-cd34.iam.gserviceaccount.com")]
        r = self.blocked(**{ACCOUNTS: [ok(OWN_ACCOUNTS + others)]})
        self.assertEqual(sorted(n for _k, n in found(r)), sorted([
            "uploader", "demo", "other-web", "999999999999-compute",
            "aleogr-dev-other-cd34", "demo-web"]))
        self.assertIn("The GCP project holds the account uploader, which the tooling did not "
                      "make.", r.lines)
        self.assertNotIn("@", text_of(r))

    def test_the_tooling_s_accounts_are_none(self):
        r, _ctx = run(clean(**{ACCOUNTS: [ok(OWN_ACCOUNTS + [account("demo-api"),
                                                               account("demo-old")])]}))
        self.assertEqual(r.status, "removed")

    def test_a_repository(self):
        r = self.blocked(**{REPOSITORIES: [ok([repo(), repo("tools"),
                                               repo("demo", "europe-west1")])]})
        self.assertEqual(out(r)["findings"], [
            {"kind": "repository", "name": "demo", "location": "europe-west1"},
            {"kind": "repository", "name": "tools", "location": R}])
        self.assertEqual(r.lines[0], "The GCP project holds the image repository demo in "
                                     "europe-west1, which the tooling did not make.")

    def test_a_pool(self):
        r, ctx = run(clean(**{POOLS: [ok([pool("other"), pool("gone", "DELETED")])]}))
        self.assertEqual(found(r), [("pool", "other")])
        # No pool github: its providers are not read.
        self.assertNotIn(PROVIDERS, ctx.ran)
        self.assertEqual(r.lines[0], "The GCP project holds the workload identity pool other, "
                                     "which the tooling did not make.")

    def test_a_deleted_pool_github_is_absent(self):
        r, ctx = run(clean(**{POOLS: [ok([pool("github", "DELETED")])]}))
        self.assertEqual(r.status, "removed")
        self.assertNotIn(PROVIDERS, ctx.ran)

    def test_a_provider(self):
        r = self.blocked(**{PROVIDERS: [ok([provider(), provider("gitlab"),
                                            provider("old", "DELETED")])]})
        self.assertEqual(found(r), [("provider", "gitlab")])
        self.assertEqual(r.lines[0], "The GCP project holds the provider gitlab of the "
                                     "workload identity pool github, which the tooling did "
                                     "not make.")

    def test_two_findings_and_a_role_in_one_answer(self):
        member = "serviceAccount:demo-web@%s.iam.gserviceaccount.com" % P
        r = self.blocked(last=-2, **{BUCKETS: [ok([{"name": "demo-uploads"}])],
                                     RUN: [ok([svc(), svc("handmade", "x", labels={})])],
                                     POLICY: [policy(member)]})
        self.assertEqual(r.lines[-1], skill.KEPT_LINE)
        self.assertEqual(found(r), [("bucket", "demo-uploads"), ("service", "handmade")])
        self.assertEqual(out(r)["sharedRoles"], True)
        self.assertEqual(len(r.lines), 4)

    def test_nothing_and_none_are_fine(self):
        r, _ctx = run(clean(**{RUN: [ok([])], REPOSITORIES: [ok([])], POOLS: [ok([])]}))
        self.assertEqual(r.status, "removed")


class TestApiOff(unittest.TestCase):
    def test_a_read_whose_api_is_off_is_not_made(self):
        cases = [(["run"], [RUN]), (["artifactregistry"], [REPOSITORIES]),
                 (["iam"], [ACCOUNTS, POOLS, PROVIDERS]), (["storage"], [BUCKETS]),
                 (["run", "artifactregistry", "iam", "storage"],
                  [BUCKETS, RUN, ACCOUNTS, REPOSITORIES, POOLS, PROVIDERS])]
        for less, skipped in cases:
            with self.subTest(less=less):
                answers = clean(**{ENABLED: [enabled(less=less)]})
                for line in skipped:
                    answers[line] = [DENIED]
                r, ctx = run(answers, mode="plan")
                self.assertEqual(ctx.ran, [x for x in READS if x not in skipped])
                self.assertEqual(r.status, "would-remove")

    def test_the_buckets_are_read_with_any_of_the_three_storage_apis(self):
        for api in ("storage-api", "storage-component"):
            r, ctx = run(clean(**{ENABLED: [enabled([api], less=["storage"])]}), mode="plan")
            self.assertIn(BUCKETS, ctx.ran)

    def test_no_api_at_all_is_not_understood(self):
        for answer in (ok(""), ok("\n"), ok("not a service\n"), ok("[]")):
            r, ctx = run(clean(**{ENABLED: [answer]}))
            self.assertEqual(r.status, "failed")
            self.assertEqual(ctx.ran, [DESCRIBE, ENABLED])


class TestKept(unittest.TestCase):
    def test_a_role_on_the_shared_project_keeps_it(self):
        for local in ("demo-web", "demo-ci", "demo-old", "anything"):
            member = "serviceAccount:%s@%s.iam.gserviceaccount.com" % (local, P)
            r, ctx = run(clean(**{POLICY: [policy(member)]}))
            self.assertEqual(r.status, "unchanged")
            self.assertEqual(out(r)["state"], "kept")
            self.assertEqual(out(r)["sharedRoles"], True)
            self.assertEqual(ctx.writes, [])
            self.assertEqual(r.lines, ["The GCP project stays until the roles of its accounts "
                                       "on the shared platform are removed."])
            self.assertNotIn(SHARED, text_of(r))
            self.assertNotIn("@", text_of(r))

    def test_a_member_of_another_project_or_a_person_does_not(self):
        r, _ctx = run(clean(**{POLICY: [policy(
            "serviceAccount:demo-web@aleogr-hom-demo-ab12.iam.gserviceaccount.com",
            "user:demo-user@example.com",
            "serviceAccount:x@%s0.iam.gserviceaccount.com" % P)]}))
        self.assertEqual(r.status, "removed")

    def test_without_the_shared_project_it_is_never_removable(self):
        for mode in ("plan", "apply"):
            r, ctx = run(clean(), sharedProjectId=None, mode=mode)
            self.assertEqual(ctx.ran, READS[:-1])
            self.assertEqual(r.status, "unchanged")
            self.assertEqual(out(r)["state"], "kept")
            self.assertEqual(out(r)["sharedRoles"], None)
            self.assertEqual(ctx.writes, [])
            self.assertTrue(r.lines[0].startswith("The GCP project stays: the shared project "
                                                  "was not given"))

    def test_a_policy_that_cannot_be_read_is_failed(self):
        for answer in (DENIED, ok(""), ok("[]"), ok({"bindings": "x"})):
            r, ctx = run(clean(**{POLICY: [answer]}))
            self.assertEqual(r.status, "failed")
            self.assertEqual(ctx.writes, [])
            self.assertEqual(r.lines, ["The access policy of the shared project could not be "
                                       "read; nothing was removed. Check that the active "
                                       "gcloud account may read it."])


class TestAReadThatFails(unittest.TestCase):
    def test_each_read_failed_or_not_understood_removes_nothing(self):
        bad = {BUCKETS: [ok(""), ok("{}"), ok([{"name": 3}]), ok(["x"])],
               RUN: [ok(""), ok("{}"), ok([{"metadata": {}}])],
               ACCOUNTS: [ok(""), ok("{}"), ok([{"email": 3}]), ok([{}])],
               REPOSITORIES: [ok(""), ok([{"name": "demo"}]),
                              ok([repo(pid="aleogr-dev-other-cd34")])],
               POOLS: [ok(""), ok([{"name": "github"}]), ok("Listed 0 items.")],
               PROVIDERS: [ok(""), ok([{"name": "github"}])]}
        for line in READS[1:-1]:
            for answer in [DENIED] + bad.get(line, []):
                with self.subTest(line=line, answer=answer.out):
                    r, ctx = run(clean(**{line: [answer]}))
                    self.assertEqual(r.status, "failed")
                    self.assertEqual(out(r)["state"], "failed")
                    self.assertEqual(ctx.writes, [])
                    # At once: no later read.
                    self.assertEqual(ctx.ran[-1], line)
                    self.assertEqual(len(r.lines), 1)
                    self.assertIn("nothing was removed", r.lines[0])
                    self.assertNotIn("secret-text", text_of(r))
                    self.assertNotIn("@", text_of(r))


class TestTheDelete(unittest.TestCase):
    def test_refused_and_still_active_says_google_s_first_line(self):
        refused = common.Completed(
            1, "", "ERROR: (gcloud.projects.delete) [demo-user@example.com] does not have "
                   "permission to access projects instance [%s:delete] in %s.\nmore" % (P, SHARED))
        r, ctx = run(clean(**{DESCRIBE: [project(), project()], DELETE: [refused]}))
        self.assertEqual(ctx.ran, READS + [DELETE, DESCRIBE])
        self.assertEqual(r.status, "failed")
        self.assertEqual(out(r)["state"], "failed")
        self.assertEqual(r.lines, [
            "The GCP project %s could not be removed: [<account>] does not have permission to "
            "access projects instance [%s:delete] in <shared project id>." % (P, P)])
        self.assertNotIn("example.com", text_of(r))
        self.assertNotIn(SHARED, text_of(r))
        self.assertNotIn("undelete", text_of(r))

    def test_the_read_after_decides(self):
        # Refused, yet being deleted when read again: removed.
        r, _ctx = run(clean(**{DELETE: [DENIED]}))
        self.assertEqual(r.status, "removed")
        # Ended well, yet still active: failed, never said removed.
        r, _ctx = run(clean(**{DESCRIBE: [project(), project()]}))
        self.assertEqual(r.status, "failed")
        self.assertTrue(r.lines[0].startswith("The delete of the GCP project %s ended well, "
                                              "but" % P))
        # Ended well, and the project cannot be read again.
        r, _ctx = run(clean(**{DESCRIBE: [project(), DENIED]}))
        self.assertEqual(r.status, "failed")
        self.assertTrue(r.lines[0].startswith("The delete of the GCP project %s ran, but" % P))
        self.assertNotIn("secret-text", text_of(r))

    def test_nothing_is_deleted_unless_removable(self):
        member = "serviceAccount:demo-web@%s.iam.gserviceaccount.com" % P
        for over in ({BUCKETS: [ok([{"name": "demo-uploads"}])]}, {POLICY: [policy(member)]},
                     {DESCRIBE: [project("DELETE_REQUESTED")]}, {RUN: [DENIED]}):
            _r, ctx = run(clean(**over))
            self.assertEqual(ctx.writes, [])


class TestTheSkillFile(unittest.TestCase):
    def test_it_is_a_shell_over_the_command(self):
        with open(os.path.join(ROOT, "skills", SKILL, "SKILL.md"), encoding="utf-8") as f:
            text = f.read()
        self.assertIn('"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" gcp_environment-remove '
                      '<arguments>', text)
        self.assertIn('"${CLAUDE_PLUGIN_ROOT}/bin/aleogr-cloud-gcp" --read-only '
                      'gcp_environment-remove <arguments>', text)
        self.assertIn('"action": "environment-remove"', text)
        self.assertNotIn("deploy-remove", text)
        self.assertIn(skill.KEPT_LINE, text)
        self.assertIn(skill.UNDELETE_LINE % ("<id>", "<id>"), text)
        self.assertIn(skill.FINDING_LINES["service"] % "<name>", text)
        self.assertEqual((skill.FAMILY, skill.PROVIDER, skill.ACTION),
                         ("cloud", "gcp", "environment-remove"))


if __name__ == "__main__":
    unittest.main()

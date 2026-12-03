"""Unit tests of gcp_address-setup: its golden write (the create, argument for argument,
and that it is this skill's only), its gates (every path that must not write builds no
write), what "the login is on" means, each host's state and the status of the whole,
the create that answers `already exists in this region`, and that nothing of gcloud's
answer is printed. The scenarios address-setup-* cover the rest, in the direct mode.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (so each command passes the real allowlists); only execute(), the place a
command runs, is replaced: it answers each command from a list and records the writes.
No provider command runs.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_address-setup"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)
D = skill.D

P = "aleogr-dev-demo-ab12"
R = "us-central1"
H1, S1 = "demo-dev.example.dev", "demo-web"
H2, S2 = "demo-api-dev.example.dev", "demo-api"
ARGS = {"projectId": P, "region": R, "project": "demo", "domain": "example.dev",
        "addresses": "%s=%s,%s=%s" % (H1, S1, H2, S2),
        "mode": "apply"}
ONE = "%s=%s" % (H1, S1)


def describe(host):
    return ("gcloud beta run domain-mappings describe --domain=%s --region=%s --project=%s "
            "--format=json" % (host, R, P))


def create(host, service):
    # The write, word for word, as the plan of stage 5a-2 gives it (task 1).
    return ("gcloud beta run domain-mappings create --service=%s --domain=%s --region=%s "
            "--project=%s" % (service, host, R, P))


def service_read(service):
    return ("gcloud run services describe %s --project=%s --region=%s --format=json"
            % (service, P, R))


def policy_read(service):
    return ("gcloud run services get-iam-policy %s --project=%s --region=%s --format=json"
            % (service, P, R))


RECORD = ("Creating......done.\nWaiting for certificate provisioning. You must configure "
          "your DNS records for certificate issuance to begin.\nNAME: demo-dev\nRECORD TYPE: "
          "CNAME\nCONTENTS: ghs.googlehosted.com.\n")


def mapping(host, service, ready=False):
    state = {"status": "True"} if ready else {"status": "Unknown",
                                              "reason": "CertificatePending"}
    return {"metadata": {"name": host, "namespace": "123456789012"},
            "spec": {"routeName": service},
            "status": {"conditions": [dict(state, type="Ready")],
                       "resourceRecords": [{"rrdata": "ghs.googlehosted.com."}]}}


def refused_mapping(host, service):
    """The mapping Google marked as failed: `Ready` `False` (a name in use elsewhere)."""
    doc = mapping(host, service)
    doc["status"]["conditions"] = [
        {"type": "Ready", "status": "False", "reason": "MappingAlreadyExists",
         "message": "Domain mapping to [%s] is already in use elsewhere." % host},
        {"type": "CertificateProvisioned", "status": "Unknown"},
        {"type": "DomainRoutable", "status": "False"}]
    return doc


def service(name, iap="true", invoker_off=None):
    annotations = {"run.googleapis.com/ingress": "all"}
    if iap is not None:
        annotations["run.googleapis.com/iap-enabled"] = iap
    if invoker_off is not None:
        annotations["run.googleapis.com/invoker-iam-disabled"] = invoker_off
    return {"metadata": {"name": name, "namespace": "123456789012",
                         "annotations": annotations},
            "status": {"url": "https://%s-123456789012.us-central1.run.app" % name}}


AGENT = "serviceAccount:service-123456789012@gcp-sa-iap.iam.gserviceaccount.com"


def policy(*extra):
    return {"bindings": [{"role": "roles/run.invoker", "members": [AGENT]}] + list(extra),
            "etag": "BwYxxxxxxxx="}


def ok(obj):
    return common.Completed(0, json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


NOT_FOUND = err("(gcloud.beta.run.domain-mappings.describe) NOT_FOUND: Resource of kind "
                "'DOMAIN_MAPPING' does not exist.")
DENIED = err("(gcloud.beta.run.domain-mappings.describe) PERMISSION_DENIED: Permission "
             "'run.domainmappings.get' denied.")
BETA = err("(gcloud.beta) You do not currently have this command group installed.  Using it "
           "requires the installation of components: [beta]")
CREATED = common.Completed(0, "", RECORD)
EXISTS = err("(gcloud.beta.run.domain-mappings.create) Domain mapping to [%s] already exists "
             "in this region." % H1)
REFUSED = err("(gcloud.beta.run.domain-mappings.create) The provided domain does not appear "
              "to be verified for the current account so a domain mapping cannot be created.")
NO_SERVICE = err("(gcloud.run.services.describe) Cannot find service [demo-web]")


def login_on(name):
    return {service_read(name): [ok(service(name))], policy_read(name): [ok(policy())]}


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
            # Reached only through ctx.write, after the allowlist of writes accepted argv.
            self.writes.append(list(argv))
        answers = self.answers.get(line)
        return answers.pop(0) if answers else common.Completed(1, "", "ERROR: no answer")


def run(answers, read_only=False, **over):
    args = dict(ARGS, **over)
    args = {k: v for k, v in args.items() if v is not None}
    ctx = FakeContext(args, answers, read_only=read_only)
    return skill.run(dict(args), ctx), ctx


def merged(*parts):
    out = {}
    for part in parts:
        out.update(part)
    return out


def creating(host=H1, svc=S1, answer=CREATED, after=None):
    """The answers of a host that is missing, whose service has the login on, and whose
    create answers `answer`; `after` is what the read after the create shows."""
    reads = [NOT_FOUND]
    if after is not None:
        reads.append(after)
    return merged(login_on(svc), {describe(host): reads, create(host, svc): [answer]})


def outputs(r):
    return r.block["outputs"]


def states(r):
    return [a["state"] for a in outputs(r)["addresses"]]


def text_of(r):
    return common.render_answer(r) + common.render_json(r)


class TestGoldenCommands(unittest.TestCase):
    def test_the_create_argument_for_argument(self):
        r, ctx = run(creating(after=ok(mapping(H1, S1))), addresses=ONE)
        self.assertEqual(ctx.writes, [create(H1, S1).split(" ")])
        self.assertEqual(ctx.writes, [[
            "gcloud", "beta", "run", "domain-mappings", "create", "--service=demo-web",
            "--domain=demo-dev.example.dev", "--region=us-central1",
            "--project=aleogr-dev-demo-ab12"]])
        self.assertEqual(ctx.ran, [describe(H1), service_read(S1), policy_read(S1),
                                   create(H1, S1), describe(H1)])
        self.assertEqual(ctx.writes_run, [create(H1, S1)])
        self.assertIsNone(common.write_refusal(SKILL, ctx.writes[0], root=ROOT))
        self.assertEqual(r.status, "created")

    def test_the_block_of_a_create(self):
        r, _ = run(creating(after=ok(mapping(H1, S1))), addresses=ONE)
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("cloud", "gcp", "address-setup", "apply", "created"))
        self.assertEqual(b["resources"], [{"type": "domain-mapping",
                                           "id": "%s/%s/%s" % (P, R, H1), "name": H1,
                                           "labels": {}}])
        self.assertEqual(b["outputs"], {
            "addresses": [{"host": H1, "service": S1, "state": "created"}],
            "ready": [], "waiting": [], "created": [H1], "would-create": [], "blocked": [],
            "other": [], "refused": [], "failed": [], "createRan": [H1]})
        self.assertEqual(b["cost"], skill.COST)
        self.assertEqual(b["cost"]["fixed"], False)
        self.assertEqual(b["pending"], [])
        self.assertEqual(r.lines, [skill.COST_LINE, skill.CREATED_LINE % (H1, S1),
                                   skill.AFTER_LINE])

    def test_the_create_is_this_skill_s_only(self):
        argv = skill.create_command(P, R, H1, S1)
        self.assertEqual(argv, create(H1, S1).split(" "))
        for name in common.WRITE_SHAPES:
            self.assertEqual(common.write_refusal(name, argv) is None, name == SKILL, name)
        self.assertEqual(len(common.WRITE_SHAPES[SKILL]), 1)
        self.assertEqual(common.WRITE_TOOLS[SKILL], "gcloud")
        self.assertIsNotNone(common.read_refusal(argv), "the create is not a read")

    def test_the_create_is_held_to_the_project_of_its_gcp_project(self):
        # Finding 2: the guard itself, argument for argument. The project is read from
        # `--project` (aleogr-<environment>-<project>-<random>, in one way only), and
        # the service and the host's first label both begin with `<project>-`.
        def refusal(project_id, host, service):
            return common.write_refusal(SKILL, skill.create_command(project_id, R, host,
                                                                    service), root=ROOT)
        for project_id, host, service in (
                (P, H1, S1), (P, "demo-web-dev.example.dev", S1),
                ("aleogr-dev-a-b-ab12", "a-b-dev.example.dev", "a-b-web"),
                ("aleogr-dev-a-ab12", "a-dev.example.dev", "a-webby"),
                # a name of `a` that `a-b` would also derive: the collision of the names
                ("aleogr-dev-a-ab12", "a-b-dev.example.dev", "a-b-web"),
                ("aleogr-prd-demo-0000", "demo-prd.example.dev", "demo-api"),
                # the domain and its depth are not the guard's to know
                (P, "demo-dev.sub.example.dev", S1), (P, "demo-dev.example.net", S1)):
            self.assertIsNone(refusal(project_id, host, service), (project_id, host, service))
        for project_id, host, service, why in (
                # the project `a-b` never takes a name of the project `a`
                ("aleogr-dev-a-b-ab12", "a-dev.example.dev", "a-b-web", "host"),
                ("aleogr-dev-a-b-ab12", "a-web-dev.example.dev", "a-b-web", "host"),
                ("aleogr-dev-a-b-ab12", "a-b-dev.example.dev", "a-webby", "service"),
                (P, "other-dev.example.dev", S1, "host"),
                (P, "other-dev.example.net", S1, "host"),  # the review's probe
                (P, "demos-dev.example.dev", S1, "host"),
                (P, "demo.example.dev", S1, "host"),
                (P, H1, "other-web", "service"), (P, H1, "demoxx-web", "service"),
                (P, "other-dev.example.dev", "other-web", "host"),
                # a GCP project that is not a project's environment
                ("demo-project-1", H1, S1, "--project"),
                ("aleogr-shared-ab12", "shared-dev.example.dev", "shared-web", "--project"),
                ("aleogr-dev-demo-ab123", H1, S1, "--project"),
                ("aleogr-dev-demo-AB12", H1, S1, "--project"),
                ("aleogr-qa-demo-ab12", H1, S1, "--project")):
            got = refusal(project_id, host, service)
            self.assertIsNotNone(got, (project_id, host, service))
        def why(project_id, host, service):
            return common._address_check(skill.create_command(project_id, R, host, service)[1:])
        self.assertIsNone(why(P, H1, S1))
        self.assertEqual(why("aleogr-dev-a-b-ab12", "a-dev.example.dev", "a-b-web"),
                         "the host is not an address of the project that --project names")
        self.assertEqual(why(P, H1, "other-web"),
                         "the service is not one of the project that --project names")
        self.assertEqual(why("demo-project-1", H1, S1),
                         "--project is not the GCP project of a project's environment")

    def test_a_create_the_guard_refuses_is_never_tried_by_the_skill(self):
        # The skill's validation lets a generic project id through; the guard does not.
        for mode in ("plan", "apply"):
            ctx_answers = {
                "gcloud beta run domain-mappings describe --domain=%s --region=%s "
                "--project=demo-project-1 --format=json" % (H1, R): [NOT_FOUND],
                "gcloud run services describe %s --project=demo-project-1 --region=%s "
                "--format=json" % (S1, R): [ok(service(S1))],
                "gcloud run services get-iam-policy %s --project=demo-project-1 --region=%s "
                "--format=json" % (S1, R): [ok(policy())]}
            r, ctx = run(ctx_answers, addresses=ONE, projectId="demo-project-1", mode=mode)
            self.assertEqual(ctx.writes, [])
            self.assertEqual((r.status, states(r)), ("failed", ["failed"]))
            self.assertEqual(r.lines, [skill.UNUSABLE % H1])

    def test_neighbours_of_the_create_are_refused(self):
        base = create(H1, S1).split(" ")
        for argv in (base + ["--force-override"], base + ["--async"], base + ["--quiet"],
                     base[:1] + base[2:],  # without beta
                     ["gcloud", "alpha"] + base[2:],
                     base[:4] + ["delete"] + base[6:],
                     base[:4] + ["update"] + base[5:],
                     base[:5] + [base[6], base[5]] + base[7:],  # another order
                     base[:6] + ["--domain=*.example.dev"] + base[7:],
                     base[:6] + ["--domain=example.dev"] + base[7:],
                     base + ["--certificate-management=none"]):
            self.assertIsNotNone(common.write_refusal(SKILL, argv, root=ROOT), argv)

    def test_the_module_builds_no_other_change_and_no_wait(self):
        with open(skill.__file__, encoding="utf-8") as f:
            text = f.read()
        self.assertEqual(text.count("ctx.write("), 1)
        for word in ("ctx.wait", "ctx.run(", "ctx.call", "time.sleep", '"sleep"', '"delete"',
                     '"update"', "--force-override", "allow-unauthenticated", "--no-iap",
                     "add-iam-policy-binding", "set-iam-policy"):
            self.assertNotIn(word, text)

    def test_no_run_waits(self):
        waits = []
        for answers, over in ((creating(after=ok(mapping(H1, S1))), {}),
                              ({describe(H1): [ok(mapping(H1, S1))]}, {}),
                              (creating(), {"mode": "plan"})):
            args = dict(ARGS, addresses=ONE, **over)
            ctx = FakeContext(args, answers)
            ctx.wait = lambda counted=True: waits.append(1)
            skill.run(dict(args), ctx)
            self.assertFalse(any(line.startswith("sleep") for line in ctx.ran))
        self.assertEqual(waits, [])


class TestGates(unittest.TestCase):
    def assert_no_write(self, r, ctx):
        self.assertEqual((ctx.writes, ctx.writes_run), ([], []))
        self.assertFalse(any(" create " in line for line in ctx.ran))

    def test_mode_absent_is_a_plan(self):
        r, ctx = run(creating(), addresses=ONE, mode=None)
        self.assert_no_write(r, ctx)
        self.assertEqual((r.status, r.block["mode"], states(r)),
                         ("would-create", "plan", ["would-create"]))
        self.assertEqual(ctx.ran, [describe(H1), service_read(S1), policy_read(S1)])

    def test_mode_plan_says_what_it_would_create(self):
        r, ctx = run(creating(), addresses=ONE, mode="plan")
        self.assert_no_write(r, ctx)
        self.assertEqual(r.lines, [skill.COST_LINE, skill.WOULD_LINE % (H1, S1),
                                   skill.AFTER_LINE])
        self.assertEqual(r.block["pending"], [])
        self.assertEqual(r.block["resources"], [])

    def test_mode_with_another_value(self):
        for mode in ("now", "APPLY", "apply "):
            r, ctx = run(creating(), addresses=ONE, mode=mode)
            self.assertEqual((r.status, ctx.ran, r.block["mode"]), ("failed", [], "plan"))
            self.assertEqual(r.lines, ["mode must be plan or apply."])

    def test_read_only_refuses_the_write(self):
        args = dict(ARGS, addresses=ONE)
        ctx = FakeContext(args, creating(), read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(args), ctx)
        self.assertEqual(ctx.writes, [])

    def test_a_plan_s_context_refuses_the_write(self):
        args = dict(ARGS, addresses=ONE, mode="plan")
        ctx = FakeContext(args, {})
        with self.assertRaises(common.WriteRefused):
            ctx.write(skill.create_command(P, R, H1, S1))
        self.assertEqual(ctx.ran, [])

    def test_arguments(self):
        for over, sentence in (({"projectId": None}, "projectId is missing."),
                               ({"region": None}, "region is missing."),
                               ({"addresses": None}, "addresses is missing."),
                               ({"project": None}, "project is missing."),
                               ({"domain": None}, "domain is missing."),
                               ({"project": "Demo"}, D.PROJECT_FORM),
                               ({"domain": "Example.dev"}, D.DOMAIN_FORM),
                               ({"addresses": "other-dev.example.net=%s" % S1},
                                D.HOST_DOMAIN % (1, "example.dev", "demo", "example.dev")),
                               ({"addresses": "demo-dev.sub.example.dev=%s" % S1},
                                D.HOST_DOMAIN % (1, "example.dev", "demo", "example.dev")),
                               ({"addresses": "other-dev.example.dev=%s" % S1},
                                D.HOST_PROJECT % (1, "demo")),
                               ({"addresses": "%s=other-web" % H1},
                                D.SERVICE_PROJECT % (1, "demo")),
                               ({"projectId": "Demo"}, "projectId is not a GCP project id."),
                               ({"addresses": "%s=%s,%s=%s" % (H1, S1, H1, S2)},
                                D.HOST_TWICE % H1),
                               ({"addresses": "www.Example.dev=%s" % S1}, D.HOST_FORM % 1),
                               ({"addresses": "%s=web" % H1}, D.SERVICE_FORM % 1),
                               ({"addresses": H1}, D.ADDRESSES_FORM)):
            r, ctx = run(creating(), **over)
            self.assertEqual((r.status, ctx.ran), ("failed", []), over)
            self.assertIn(sentence, r.lines)
            self.assertEqual(outputs(r)["addresses"], [])

    def test_a_failed_read_stops_before_anything_is_made(self):
        answers = merged(creating(), {describe(H2): [DENIED]})
        r, ctx = run(answers)
        self.assert_no_write(r, ctx)
        self.assertEqual(ctx.ran, [describe(H1), describe(H2)])
        self.assertEqual(r.status, "failed")
        self.assertEqual(r.lines, [skill.READ_FAILED % (H2, P)])
        self.assertEqual(outputs(r)["addresses"], [])
        self.assertNotIn("betaMissing", outputs(r))

    def test_the_beta_commands_are_not_installed(self):
        r, ctx = run({describe(H1): [BETA]})
        self.assert_no_write(r, ctx)
        self.assertEqual((r.status, ctx.ran), ("failed", [describe(H1)]))
        self.assertEqual(r.lines, [skill.BETA_MISSING])
        self.assertIn("gcloud components install beta", skill.BETA_MISSING)
        self.assertIs(outputs(r)["betaMissing"], True)

    def test_a_mapped_host_is_never_touched_and_its_service_never_read(self):
        for ready, word in ((True, "ready"), (False, "waiting")):
            r, ctx = run({describe(H1): [ok(mapping(H1, S1, ready))]}, addresses=ONE)
            self.assert_no_write(r, ctx)
            self.assertEqual(ctx.ran, [describe(H1)])
            self.assertEqual((r.status, states(r), r.block["pending"]),
                             ("unchanged", [word], []))
            self.assertEqual(r.lines[-1], "This run changed nothing.")
            self.assertEqual(len(r.block["resources"]), 1)

    def test_a_host_mapped_to_another_service_is_left_for_the_owner(self):
        r, ctx = run({describe(H1): [ok(mapping(H1, "demo-old", True))]}, addresses=ONE)
        self.assert_no_write(r, ctx)
        self.assertEqual(ctx.ran, [describe(H1)])
        self.assertEqual((r.status, states(r)), ("unchanged", ["other"]))
        self.assertEqual(r.block["pending"], [{
            "item": H1, "reason": "other",
            "how": "if demo-dev.example.dev should reach the service demo-web, remove its "
                   "mapping by hand (gcloud beta run domain-mappings delete "
                   "--domain=demo-dev.example.dev --region=us-central1 "
                   "--project=aleogr-dev-demo-ab12), then run gcp_address-setup again with "
                   "the same arguments"}])
        self.assertEqual(r.block["resources"], [])
        self.assertNotIn("demo-old", text_of(r))

    def test_a_create_the_allowlist_would_refuse_is_never_tried(self):
        old = skill.create_command
        skill.create_command = lambda *a: old(*a) + ["--force-override"]
        try:
            for mode in ("plan", "apply"):
                r, ctx = run(creating(), addresses=ONE, mode=mode)
                self.assert_no_write(r, ctx)
                self.assertEqual((r.status, states(r)), ("failed", ["failed"]))
                self.assertEqual(r.lines, [skill.UNUSABLE % H1])
        finally:
            skill.create_command = old


class TestTheLogin(unittest.TestCase):
    """A mapping is made only for a service that exists with its login on."""

    def blocked(self, answers, sentence, how, ran=None):
        for mode in ("plan", "apply"):
            full = merged({describe(H1): [NOT_FOUND]}, answers)
            r, ctx = run(full, addresses=ONE, mode=mode)
            self.assertEqual(ctx.writes, [], mode)
            self.assertEqual((r.status, states(r)), ("unchanged", ["blocked"]), mode)
            self.assertEqual(r.lines[0], sentence)
            self.assertEqual(r.block["pending"], [{"item": H1, "reason": "blocked",
                                                   "how": how}])
            self.assertEqual(r.block["resources"], [])
            if ran is not None:
                self.assertEqual(ctx.ran, ran)

    def test_the_service_does_not_exist(self):
        for text in ("(gcloud.run.services.describe) Cannot find service [demo-web]",
                     "NOT_FOUND: Resource 'demo-web' of kind 'SERVICE'",
                     "Service [demo-web] could not be found."):
            self.blocked({service_read(S1): [err(text)]},
                         skill.BLOCKED_MISSING % (H1, S1, P), skill.HOW_MISSING % S1,
                         ran=[describe(H1), service_read(S1)])

    def test_the_login_is_off(self):
        for iap in (None, "false", "True", ""):
            self.blocked({service_read(S1): [ok(service(S1, iap=iap))],
                          policy_read(S1): [ok(policy())]},
                         skill.BLOCKED_LOGIN % (H1, S1), skill.HOW_LOGIN % S1)

    def test_a_public_member_in_any_role(self):
        for member in ("allUsers", "allAuthenticatedUsers"):
            for role in ("roles/run.invoker", "roles/run.viewer"):
                self.blocked({service_read(S1): [ok(service(S1))],
                              policy_read(S1): [ok(policy({"role": role,
                                                           "members": [member]}))]},
                             skill.BLOCKED_LOGIN % (H1, S1), skill.HOW_LOGIN % S1)

    def test_the_invoker_check_is_off(self):
        for value in ("true", "True", " TRUE "):
            self.blocked({service_read(S1): [ok(service(S1, invoker_off=value))],
                          policy_read(S1): [ok(policy())]},
                         skill.BLOCKED_LOGIN % (H1, S1), skill.HOW_LOGIN % S1)

    def test_the_invoker_check_said_to_be_on_is_on(self):
        answers = merged(creating(after=ok(mapping(H1, S1))),
                         {service_read(S1): [ok(service(S1, invoker_off="false"))]})
        r, ctx = run(answers, addresses=ONE)
        self.assertEqual((r.status, len(ctx.writes)), ("created", 1))

    def test_a_service_that_could_not_be_read_is_that_host_s_failure(self):
        for answers in ({service_read(S1): [err("PERMISSION_DENIED: denied")]},
                        {service_read(S1): [common.Completed(0, "", "")]},
                        {service_read(S1): [common.Completed(0, "not json", "")]},
                        {service_read(S1): [ok(service("demo-other"))],
                         policy_read(S1): [ok(policy())]},
                        {service_read(S1): [ok(service(S1))],
                         policy_read(S1): [err("PERMISSION_DENIED: denied")]},
                        {service_read(S1): [ok(service(S1))],
                         policy_read(S1): [common.Completed(0, "[]", "")]}):
            for mode in ("plan", "apply"):
                r, ctx = run(merged({describe(H1): [NOT_FOUND]}, answers), addresses=ONE,
                             mode=mode)
                self.assertEqual(ctx.writes, [])
                self.assertEqual((r.status, states(r)), ("failed", ["failed"]))
                self.assertEqual(r.lines, [skill.SERVICE_UNREADABLE % (H1, S1, P)])
                self.assertEqual(r.block["pending"], [{"item": H1, "reason": "failed",
                                                       "how": skill.HOW_FAILED}])

    def test_the_reads_are_the_ones_of_gcp_deploy_setup(self):
        deploy = load_skill(PLUGIN, "gcp_deploy-setup")
        self.assertTrue(os.path.samefile(deploy.__file__, skill.S.__file__))
        with open(skill.__file__, encoding="utf-8") as f:
            text = f.read()
        self.assertNotIn('"services"', text)
        self.assertNotIn("get-iam-policy", text)

    def test_the_service_is_read_right_before_its_create(self):
        answers = merged(creating(H1, S1, after=ok(mapping(H1, S1))),
                         creating(H2, S2, after=ok(mapping(H2, S2))))
        r, ctx = run(answers)
        self.assertEqual(ctx.ran, [
            describe(H1), describe(H2),
            service_read(S1), policy_read(S1), create(H1, S1), describe(H1),
            service_read(S2), policy_read(S2), create(H2, S2), describe(H2)])
        self.assertEqual((r.status, states(r)), ("created", ["created", "created"]))

    def test_a_blocked_host_does_not_stop_the_others(self):
        answers = merged(creating(H2, S2, after=ok(mapping(H2, S2))),
                         {describe(H1): [NOT_FOUND], service_read(S1): [NO_SERVICE]})
        r, ctx = run(answers)
        self.assertEqual(ctx.writes, [create(H2, S2).split(" ")])
        self.assertEqual((r.status, states(r)), ("created", ["blocked", "created"]))
        self.assertEqual([p["item"] for p in r.block["pending"]], [H1])
        self.assertEqual(outputs(r)["blocked"], [H1])
        self.assertEqual(outputs(r)["created"], [H2])


class TestPaths(unittest.TestCase):
    def test_states_are_in_the_argument_s_order(self):
        answers = merged(creating(H1, S1, after=ok(mapping(H1, S1))),
                         {describe(H2): [ok(mapping(H2, S2, True))]})
        for addresses, expected in (("%s=%s,%s=%s" % (H1, S1, H2, S2), [H1, H2]),
                                    ("%s=%s,%s=%s" % (H2, S2, H1, S1), [H2, H1])):
            r, _ = run(dict((k, list(v)) for k, v in answers.items()), addresses=addresses)
            self.assertEqual([a["host"] for a in outputs(r)["addresses"]], expected)
            self.assertEqual(r.status, "created")

    def test_a_create_that_fails_says_only_the_sentence_and_the_others_go_on(self):
        answers = merged(creating(H1, S1, answer=REFUSED),
                         creating(H2, S2, after=ok(mapping(H2, S2))))
        r, ctx = run(answers)
        self.assertEqual(len(ctx.writes), 2)
        self.assertEqual(ctx.ran.count(describe(H1)), 1, "a refused create is not read again")
        self.assertEqual((r.status, states(r)), ("created", ["failed", "created"]))
        self.assertIn(skill.CREATE_FAILED % (H1, S1, P), r.lines)
        self.assertEqual(r.block["pending"], [{"item": H1, "reason": "failed",
                                               "how": skill.HOW_FAILED}])
        self.assertEqual([x["name"] for x in r.block["resources"]], [H2])
        self.assertNotIn("verified for the current account", text_of(r))

    def test_failed_only_when_nothing_was_made(self):
        r, _ = run(creating(answer=REFUSED), addresses=ONE)
        self.assertEqual((r.status, states(r)), ("failed", ["failed"]))
        self.assertEqual(r.lines, [skill.CREATE_FAILED % (H1, S1, P)])
        answers = merged(creating(answer=REFUSED),
                         {describe(H2): [ok(mapping(H2, S2, True))]})
        r, _ = run(answers)
        self.assertEqual((r.status, states(r)), ("failed", ["failed", "ready"]))

    def test_already_exists_is_read_again_and_judged_by_that_read(self):
        for after, status, state in ((ok(mapping(H1, S1)), "unchanged", "waiting"),
                                     (ok(mapping(H1, S1, True)), "unchanged", "ready"),
                                     (ok(mapping(H1, "demo-old")), "unchanged", "other"),
                                     (NOT_FOUND, "failed", "failed"),
                                     (DENIED, "failed", "failed")):
            r, ctx = run(creating(answer=EXISTS, after=after), addresses=ONE)
            self.assertEqual(ctx.ran, [describe(H1), service_read(S1), policy_read(S1),
                                       create(H1, S1), describe(H1)])
            self.assertEqual((r.status, states(r)), (status, [state]))
            self.assertEqual(outputs(r)["created"], [])
            self.assertNotIn("already exists in this region", text_of(r))
        self.assertEqual(r.lines, [skill.NOT_CONFIRMED % H1])

    def test_appeared_says_so(self):
        r, _ = run(creating(answer=EXISTS, after=ok(mapping(H1, S1))), addresses=ONE)
        self.assertEqual(r.lines, [skill.APPEARED % H1, D.WAITING_LINE % (H1, S1),
                                   "This run changed nothing."])
        self.assertEqual(r.block["pending"], [])
        self.assertEqual(len(r.block["resources"]), 1)

    def test_already_exists_is_matched_by_its_whole_wording(self):
        answer = err("ALREADY_EXISTS: something already exists")
        r, ctx = run(creating(answer=answer, after=ok(mapping(H1, S1))), addresses=ONE)
        self.assertEqual((r.status, states(r)), ("failed", ["failed"]))
        self.assertEqual(ctx.ran.count(describe(H1)), 1)

    def test_already_exists_with_a_zero_exit_is_a_create(self):
        answer = common.Completed(0, "", "already exists in this region")
        r, _ = run(creating(answer=answer, after=ok(mapping(H1, S1))), addresses=ONE)
        self.assertEqual((r.status, states(r)), ("created", ["created"]))

    def test_created_whatever_the_read_after_shows(self):
        for after in (ok(mapping(H1, S1)), ok(mapping(H1, S1, True)), NOT_FOUND, DENIED,
                      ok(mapping(H1, "demo-old")), common.Completed(0, "", "")):
            r, ctx = run(creating(after=after), addresses=ONE)
            self.assertEqual((r.status, states(r)), ("created", ["created"]))
            self.assertEqual(ctx.ran.count(describe(H1)), 2, "read again once")
            self.assertEqual(len(r.block["resources"]), 1)
        self.assertIn(skill.CREATED_NOT_READ % H1, r.lines)
        r, _ = run(creating(after=ok(mapping(H1, S1))), addresses=ONE)
        self.assertNotIn(skill.CREATED_NOT_READ % H1, r.lines)

    # -- finding 1: a mapping Google refused (`Ready` `False`) ------------------

    COMMAND = ("gcloud beta run domain-mappings delete --domain=%s --region=%s --project=%s"
               % (H1, R, P))

    def test_a_refused_mapping_is_never_waiting_and_nothing_is_made_for_it(self):
        for mode, last in (("apply", "This run changed nothing."),
                           ("plan", "A run with mode=apply would change nothing.")):
            r, ctx = run({describe(H1): [ok(refused_mapping(H1, S1))]}, addresses=ONE,
                         mode=mode)
            self.assertEqual(ctx.ran, [describe(H1)], "its service is not read")
            self.assertEqual(ctx.writes, [])
            self.assertEqual((r.status, states(r)), ("unchanged", ["refused"]))
            self.assertEqual(outputs(r)["refused"], [H1])
            self.assertEqual((outputs(r)["waiting"], outputs(r)["createRan"]), ([], []))
            self.assertEqual(r.block["resources"], [])
            self.assertEqual(r.lines, [D.REFUSED_LINE % (H1, S1),
                                       "The owner runs, by hand: " + self.COMMAND,
                                       skill.OTHER_NOTE, last])
            self.assertEqual(r.block["pending"], [{
                "item": H1, "reason": "refused",
                "how": D.REFUSED_HOW % (H1, self.COMMAND, skill.AGAIN)}])
            self.assertTrue(r.block["pending"][0]["how"].endswith(
                ", then run gcp_address-setup again with the same arguments"))
            self.assertNotIn("MappingAlreadyExists", text_of(r))
            self.assertNotIn("in use elsewhere", text_of(r))

    def test_a_create_read_back_with_ready_false_never_counts_as_created(self):
        r, ctx = run(creating(after=ok(refused_mapping(H1, S1))), addresses=ONE)
        self.assertEqual(ctx.ran, [describe(H1), service_read(S1), policy_read(S1),
                                   create(H1, S1), describe(H1)])
        self.assertEqual((r.status, states(r)), ("failed", ["refused"]))
        self.assertEqual(outputs(r)["created"], [])
        self.assertEqual(outputs(r)["createRan"], [H1], "the create that ran is named")
        self.assertEqual(r.block["resources"], [])
        self.assertEqual(r.lines, [skill.CREATED_REFUSED % H1, D.REFUSED_LINE % (H1, S1),
                                   "The owner runs, by hand: " + self.COMMAND,
                                   skill.OTHER_NOTE])
        self.assertEqual([p["reason"] for p in r.block["pending"]], ["refused"])
        self.assertNotIn(skill.CREATED_LINE % (H1, S1), r.lines)

    def test_a_refused_create_does_not_stop_the_other_host(self):
        answers = merged(creating(H1, S1, after=ok(refused_mapping(H1, S1))),
                         creating(H2, S2, after=ok(mapping(H2, S2))))
        r, ctx = run(answers)
        self.assertEqual(len(ctx.writes), 2)
        self.assertEqual((r.status, states(r)), ("created", ["refused", "created"]))
        self.assertEqual((outputs(r)["created"], outputs(r)["createRan"]), ([H2], [H1, H2]))
        self.assertEqual([x["name"] for x in r.block["resources"]], [H2])

    def test_a_create_that_exits_non_zero_never_counts_as_created(self):
        # gcloud's own answer for a name in use elsewhere: exit 1, the mapping left behind.
        answer = err("(gcloud.beta.run.domain-mappings.create) Domain mapping to [%s] is "
                     "already in use elsewhere." % H1)
        r, ctx = run(creating(answer=answer, after=ok(mapping(H1, S1))), addresses=ONE)
        self.assertEqual((r.status, states(r)), ("failed", ["failed"]))
        self.assertEqual((outputs(r)["created"], outputs(r)["createRan"]), ([], []))
        self.assertEqual(r.block["resources"], [])
        self.assertNotIn("in use elsewhere", text_of(r))
        # ... and the next run reads what it left: refused, never waiting.
        r, ctx = run({describe(H1): [ok(refused_mapping(H1, S1))]}, addresses=ONE)
        self.assertEqual((r.status, states(r), ctx.writes), ("unchanged", ["refused"], []))

    def test_already_exists_read_back_refused_is_refused(self):
        r, ctx = run(creating(answer=EXISTS, after=ok(refused_mapping(H1, S1))),
                     addresses=ONE)
        self.assertEqual((r.status, states(r)), ("unchanged", ["refused"]))
        self.assertEqual(outputs(r)["createRan"], [])

    def test_the_plan_of_a_mix(self):
        answers = merged(creating(H1, S1),
                         {describe(H2): [ok(mapping(H2, "demo-old"))]})
        r, ctx = run(answers, mode="plan")
        self.assertEqual(ctx.writes, [])
        self.assertEqual((r.status, states(r)), ("would-create", ["would-create", "other"]))
        self.assertEqual([p["reason"] for p in r.block["pending"]], ["other"])

    def test_a_plan_with_nothing_to_make(self):
        r, _ = run({describe(H1): [ok(mapping(H1, S1))]}, addresses=ONE, mode="plan")
        self.assertEqual((r.status, r.block["mode"]), ("unchanged", "plan"))
        self.assertEqual(r.lines[-1], "A run with mode=apply would change nothing.")

    def test_nothing_of_gcloud_s_answer_is_printed(self):
        words = ("123456789012", "ghs.googlehosted", "CertificatePending", "RECORD TYPE",
                 "Creating...", "certificate provisioning", "PERMISSION_DENIED", "NOT_FOUND",
                 "DOMAIN_MAPPING", "already exists in this region", "verified for the "
                 "current account", "command group", "demo-old", "run.app", "BwYxxxxxxxx",
                 "gcp-sa-iap", "Cannot find service")
        cases = (
            creating(after=ok(mapping(H1, S1))),
            creating(answer=EXISTS, after=ok(mapping(H1, S1))),
            creating(answer=EXISTS, after=ok(mapping(H1, "demo-old"))),
            creating(answer=REFUSED),
            creating(answer=err("INTERNAL 123456789012 demo-old"), after=DENIED),
            {describe(H1): [ok(mapping(H1, "demo-old"))]},
            {describe(H1): [DENIED]}, {describe(H1): [BETA]},
            {describe(H1): [NOT_FOUND], service_read(S1): [NO_SERVICE]},
            {describe(H1): [NOT_FOUND], service_read(S1): [ok(service(S1, iap=None))],
             policy_read(S1): [ok(policy({"role": "roles/run.invoker",
                                          "members": ["allUsers"]}))]},
        )
        for answers in cases:
            for mode in ("plan", "apply"):
                r, _ = run(dict((k, list(v)) for k, v in answers.items()), addresses=ONE,
                           mode=mode)
                text = text_of(r)
                for word in words:
                    self.assertNotIn(word, text)

    def test_the_block_holds_only_hosts_and_services_of_the_arguments(self):
        r, _ = run(merged(creating(H1, S1, after=ok(mapping(H1, S1))),
                          {describe(H2): [ok(mapping(H2, "demo-old"))]}))
        o = outputs(r)
        self.assertEqual(sorted(o), sorted(["addresses", "createRan"] + list(skill.STATES)))
        self.assertEqual(o["createRan"], [H1])
        for a in o["addresses"]:
            self.assertEqual(sorted(a), ["host", "service", "state"])
            self.assertIn((a["host"], a["service"]), ((H1, S1), (H2, S2)))
            self.assertIn(a["state"], skill.STATES)

    def test_through_the_real_ending_of_a_run(self):
        args = dict(ARGS, addresses=ONE)
        ctx = FakeContext(args, creating(after=ok(mapping(H1, S1))))
        result, code, why = common.run_skill(skill, dict(args), ctx)
        self.assertEqual((result.status, code, why), ("created", common.EXIT_OK, None))
        doc = json.loads(common.render_json(result))
        self.assertEqual(doc["outputs"]["created"], [H1])
        self.assertEqual(doc["pending"], [])


# ---------------------------------------------------------------------------
# A service of a component declared public (stage 5c)

OPEN_POLICY = {"bindings": [{"role": "roles/run.developer",
                             "members": ["serviceAccount:demo-ci@%s.iam.gserviceaccount.com"
                                         % P]}], "etag": "BwYxxxxxxxx="}


def open_service(name):
    """Exactly open, as a real open service was read: no iap-enabled annotation, the
    invoker check disabled; with OPEN_POLICY, the agent not bound and no public member."""
    return service(name, iap=None, invoker_off="true")


def missing_host(svc, pol, host=H1, name=S1):
    return {describe(host): [NOT_FOUND, ok(mapping(host, name))],
            service_read(name): [ok(svc)], policy_read(name): [ok(pol)],
            create(host, name): [CREATED]}


class TestPublicService(unittest.TestCase):
    def test_exactly_open_is_accepted_for_a_service_in_the_list(self):
        r, ctx = run(missing_host(open_service(S1), OPEN_POLICY), addresses=ONE, public=S1)
        self.assertEqual((r.status, states(r)), ("created", ["created"]))
        self.assertEqual(ctx.writes, [create(H1, S1).split(" ")])
        self.assertIn(skill.OPEN_NOTE % S1, r.lines)
        r, ctx = run(missing_host(open_service(S1), OPEN_POLICY), addresses=ONE, public=S1,
                     mode="plan")
        self.assertEqual((r.status, states(r), ctx.writes),
                         ("would-create", ["would-create"], []))

    def test_the_login_on_is_accepted_as_today(self):
        r, ctx = run(creating(after=ok(mapping(H1, S1))), addresses=ONE, public=S1)
        self.assertEqual((r.status, states(r)), ("created", ["created"]))
        self.assertNotIn(skill.OPEN_NOTE % S1, r.lines)

    def test_exactly_open_is_blocked_for_a_service_not_in_the_list(self):
        for over in ({}, {"public": ""}, {"public": S2}):
            r, ctx = run(missing_host(open_service(S1), OPEN_POLICY), addresses=ONE, **over)
            self.assertEqual((r.status, states(r), ctx.writes),
                             ("unchanged", ["blocked"], []))
            self.assertIn(skill.BLOCKED_LOGIN % (H1, S1), r.lines)

    def test_any_other_shape_is_blocked(self):
        public_member = {"bindings": OPEN_POLICY["bindings"] + [
            {"role": "roles/run.invoker", "members": ["allUsers"]}]}
        other_agent = {"bindings": OPEN_POLICY["bindings"] + [
            {"role": "roles/run.invoker",
             "members": ["serviceAccount:service-999@gcp-sa-iap.iam.gserviceaccount.com"]}]}
        for name, svc, pol in (
                ("the login off alone", service(S1, iap=None), OPEN_POLICY),
                ("the invoker check off alone", service(S1, invoker_off="true"), policy()),
                ("open with the agent bound", open_service(S1), policy()),
                ("open with an agent of another number bound", open_service(S1), other_agent),
                ("open with a public member", open_service(S1), public_member),
                ("the login on with a public member", service(S1), policy(
                    {"role": "roles/run.invoker", "members": ["allAuthenticatedUsers"]}))):
            for mode in ("apply", "plan"):
                with self.subTest(shape=name, mode=mode):
                    r, ctx = run(missing_host(svc, pol), addresses=ONE, public=S1, mode=mode)
                    self.assertEqual((r.status, states(r), ctx.writes),
                                     ("unchanged", ["blocked"], []))
                    self.assertIn(skill.BLOCKED_PUBLIC % (H1, S1), r.lines)
                    self.assertEqual(r.block["pending"], [
                        {"item": H1, "reason": "blocked", "how": skill.HOW_LOGIN % S1}])

    def test_each_service_is_judged_by_its_own_place_in_the_list(self):
        # demo-web is public and open; demo-api is open too and is not in the list.
        a = merged(missing_host(open_service(S1), OPEN_POLICY),
                   missing_host(open_service(S2), OPEN_POLICY, H2, S2))
        r, ctx = run(a, public=S1)
        self.assertEqual((r.status, states(r)), ("created", ["created", "blocked"]))
        self.assertEqual(ctx.writes, [create(H1, S1).split(" ")])

    def test_the_reads_are_the_same_two(self):
        r, ctx = run(missing_host(open_service(S1), OPEN_POLICY), addresses=ONE, public=S1)
        self.assertEqual(ctx.ran, [describe(H1), service_read(S1), policy_read(S1),
                                   create(H1, S1), describe(H1)])

    def test_a_name_that_is_not_a_service_s(self):
        for value, sentence in (("Demo_Web", skill.PUBLIC_NAME % "Demo_Web"),
                                ("demo-web,", skill.PUBLIC_FORM)):
            r, ctx = run({}, addresses=ONE, public=value)
            self.assertEqual((r.status, ctx.ran), ("failed", []))
            self.assertIn(sentence, r.lines)

    def test_a_public_service_with_no_address_in_this_run_is_accepted(self):
        r, ctx = run(creating(after=ok(mapping(H1, S1))), addresses=ONE,
                     public="%s,%s" % (S1, S2))
        self.assertEqual(r.status, "created")


if __name__ == "__main__":
    unittest.main()

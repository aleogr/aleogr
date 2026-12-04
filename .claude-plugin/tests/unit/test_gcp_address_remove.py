"""Unit tests of gcp_address-remove: its golden write (the delete, argument for argument,
and that it is this skill's only), what makes a mapping removable, each host's state and
the status of the whole, the read after a delete, the refusals of arguments, and that
nothing of gcloud's answer is printed. The scenarios address-remove-* cover the rest, in
the direct mode.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (so each command passes the real allowlists); only execute(), the place a
command runs, is replaced: it answers each command from a list and records the writes.
No provider command runs.
"""

import os
import subprocess
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402
import test_gcp_address_setup as base  # noqa: E402

PLUGIN = "aleogr-cloud-gcp"
SKILL = "gcp_address-remove"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P, R = base.P, base.R
H1, H2 = base.H1, base.H2
H3 = "acme.demo-dev.example.dev"
ARGS = {"projectId": P, "region": R, "project": "demo", "domain": "example.dev",
        "hosts": H1, "mode": "apply"}
describe, mapping, refused_mapping = base.describe, base.mapping, base.refused_mapping
ok, err, NOT_FOUND, DENIED, BETA = base.ok, base.err, base.NOT_FOUND, base.DENIED, base.BETA

DELETED = common.Completed(0, "", "Deleting [demo-dev.example.dev]...done.\nMappings to "
                           "[demo-dev.example.dev] now have been deleted.\n")
DELETE_DENIED = err("(gcloud.beta.run.domain-mappings.delete) PERMISSION_DENIED: Permission "
                    "'run.domainmappings.delete' denied.")


def delete(host):
    # The write, word for word, as the plan of stage 6.1a gives it.
    return ("gcloud beta run domain-mappings delete --domain=%s --region=%s --project=%s "
            "--quiet" % (host, R, P))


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


def removing(host=H1, service="demo-web", answer=DELETED, after=NOT_FOUND, ready=False):
    return {describe(host): [ok(mapping(host, service, ready)), after],
            delete(host): [answer]}


def outputs(r):
    return r.block["outputs"]


def states(r):
    return [(a["host"], a["state"]) for a in outputs(r)["addresses"]]


def text_of(r):
    return common.render_answer(r) + common.render_json(r)


class TestTheGoldenDelete(unittest.TestCase):
    def test_the_delete_argument_for_argument(self):
        r, ctx = run(removing())
        self.assertEqual(ctx.writes, [[
            "gcloud", "beta", "run", "domain-mappings", "delete",
            "--domain=demo-dev.example.dev", "--region=us-central1",
            "--project=aleogr-dev-demo-ab12", "--quiet"]])
        self.assertEqual(ctx.ran, [describe(H1), delete(H1), describe(H1)])
        self.assertEqual(ctx.writes_run, [delete(H1)])
        self.assertEqual(skill.delete_command(P, R, H1), delete(H1).split(" "))
        self.assertEqual((r.status, states(r)), ("removed", [(H1, "removed")]))

    def test_it_is_this_skill_s_only_write_and_no_other_skill_s(self):
        argv = delete(H1).split(" ")
        self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))
        self.assertEqual(len(common.WRITE_SHAPES[SKILL]), 1)
        for other in ("gcp_address-setup", "gcp_address-describe", "gcp_address-list",
                      "gcp_deploy-setup", "gcp_access-remove", "project-apply"):
            self.assertEqual(common.write_refusal(other, argv, root=ROOT), "gcloud ... delete")
        self.assertIsNotNone(common.read_refusal(argv, PLUGIN))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        self.assertEqual(code.count("ctx.write("), 1)
        for word in ("ctx.run(", "subprocess", "os.environ", "print(", "--force", "c.err",
                     '"update"', '"create"'):
            self.assertNotIn(word, code, word)

    def test_the_block_of_a_removal(self):
        r, _ = run(removing())
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("cloud", "gcp", "address-remove", "apply", "removed"))
        self.assertEqual(b["outputs"], {
            "addresses": [{"host": H1, "state": "removed"}], "absent": [], "removable": [],
            "removed": [H1], "blocked": [], "failed": [], "deleteRan": [H1]})
        self.assertEqual((b["resources"], b["pending"]), ([], []))
        self.assertEqual(b["cost"], {"fixed": False,
                                     "notes": "removing a domain mapping has no charge"})
        self.assertEqual(r.lines, ["Removed the mapping of the address demo-dev.example.dev "
                                   "to the service demo-web."])


class TestWhatIsRemovable(unittest.TestCase):
    def test_a_service_of_the_project_whatever_its_certificate(self):
        for service in ("demo-web", "demo-api", "demo-a", "demo-status-page", "demo-x1"):
            for ready in (False, True):
                with self.subTest(service=service, ready=ready):
                    r, ctx = run({describe(H1): [ok(mapping(H1, service, ready))]},
                                 mode="plan")
                    self.assertEqual((r.status, states(r), ctx.writes),
                                     ("would-remove", [(H1, "removable")], []))
        doc = mapping(H1, "demo-web")
        del doc["status"]
        r, _ = run({describe(H1): [ok(doc)]}, mode="plan")
        self.assertEqual(states(r), [(H1, "removable")])

    def test_own_service(self):
        for name in ("demo-web", "demo-a", "demo-a-b", "demo-" + "a" * 20):
            self.assertTrue(skill.own_service(name, "demo"), name)
        for name in ("demo", "demo-", "demoweb", "other-web", "demo-Web", "demo--web",
                     "demo-web-", "demo-1web", "demo-" + "a" * 21, "xdemo-web", "", None, 1,
                     "demo-web\n", "demo-web demo-api", "a-web"):
            self.assertFalse(skill.own_service(name, "demo"), name)
        self.assertTrue(skill.own_service("a-b-web", "a"))
        self.assertTrue(skill.own_service("a-b-web", "a-b"))
        self.assertFalse(skill.own_service("a-web", "a-b"))

    def test_another_service_is_blocked_and_never_named(self):
        for service in ("other-web", "legacy-site", "demoweb", "Demo-web", "demo-1x"):
            for mode in ("plan", "apply"):
                with self.subTest(service=service, mode=mode):
                    r, ctx = run({describe(H1): [ok(mapping(H1, service, True))]}, mode=mode)
                    self.assertEqual((r.status, ctx.writes), ("blocked", []))
                    self.assertEqual(outputs(r)["addresses"], [
                        {"host": H1, "state": "blocked", "reason": "other-service"}])
                    self.assertNotIn(service, text_of(r))
                    self.assertEqual([p["item"] for p in r.block["pending"]], [H1])
                    self.assertEqual(r.block["pending"][0]["reason"], "blocked")

    def test_a_mapping_google_refused_is_blocked(self):
        for mode in ("plan", "apply"):
            r, ctx = run({describe(H1): [ok(refused_mapping(H1, "demo-web"))]}, mode=mode)
            self.assertEqual((r.status, ctx.writes), ("blocked", []))
            self.assertEqual(outputs(r)["addresses"], [
                {"host": H1, "state": "blocked", "reason": "refused"}])
            self.assertIn("Google refused the mapping of the address demo-dev.example.dev",
                          r.lines[0])
            self.assertNotIn("MappingAlreadyExists", text_of(r))
            self.assertNotIn("in use elsewhere.", text_of(r))
        # Refused and to another service: the other service decides, and is not named.
        r, _ = run({describe(H1): [ok(refused_mapping(H1, "other-web"))]})
        self.assertEqual(outputs(r)["addresses"][0]["reason"], "other-service")

    def test_no_mapping_is_absent(self):
        for mode in ("plan", "apply"):
            r, ctx = run({describe(H1): [NOT_FOUND]}, mode=mode)
            self.assertEqual((r.status, states(r), ctx.writes),
                             ("unchanged", [(H1, "absent")], []))
            self.assertEqual(r.lines[-1], "This run changed nothing." if mode == "apply"
                             else "A run with mode=apply would change nothing.")

    def test_an_answer_that_is_not_a_mapping_of_the_host_is_a_failed_read(self):
        other_name = mapping(H2, "demo-web")
        no_name = mapping(H1, "demo-web")
        del no_name["metadata"]["name"]
        no_route = mapping(H1, "demo-web")
        del no_route["spec"]
        bad = [ok(other_name), ok(no_name), ok(no_route), ok([]), ok("x"), ok({}),
               common.Completed(0, "not json", ""), common.Completed(0, "", ""), DENIED,
               err("(gcloud.beta.run.domain-mappings.describe) NOT_FOUND: project not found"),
               err("something else")]
        for answer in bad:
            with self.subTest(answer=answer):
                r, ctx = run({describe(H1): [answer], delete(H1): [DELETED]})
                self.assertEqual((r.status, ctx.writes, states(r)), ("failed", [], []))
                self.assertIn("could not be read", r.lines[0])


class TestWhenTheDeleteIsMade(unittest.TestCase):
    def test_never_in_a_plan_and_never_under_read_only(self):
        for mode in ("plan", None):
            r, ctx = run(removing(), mode=mode)
            self.assertFalse(ctx.writable)
            self.assertEqual((ctx.ran, ctx.writes), ([describe(H1)], []))
            self.assertEqual((r.status, r.block["mode"]), ("would-remove", "plan"))
            self.assertEqual(outputs(r)["removable"], [H1])
            self.assertEqual(outputs(r)["deleteRan"], [])
            self.assertEqual(r.lines, ["A run with mode=apply would remove the mapping of "
                                       "the address demo-dev.example.dev to the service "
                                       "demo-web."])
        ctx = FakeContext(dict(ARGS), removing(), read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(ARGS), ctx)
        self.assertEqual(ctx.writes, [])

    def test_every_host_is_read_before_any_delete(self):
        answers = removing()
        answers[describe(H2)] = [DENIED]
        r, ctx = run(answers, hosts=H1 + "," + H2)
        self.assertEqual((r.status, ctx.writes), ("failed", []))
        self.assertEqual(ctx.ran, [describe(H1), describe(H2)])
        self.assertIn("nothing was changed", r.lines[0])

    def test_beta_missing(self):
        r, ctx = run({describe(H1): [BETA]})
        self.assertEqual((r.status, ctx.writes), ("failed", []))
        self.assertIs(outputs(r)["betaMissing"], True)
        self.assertIn("gcloud components install beta", r.lines[0])

    def test_a_blocked_host_does_not_hold_the_others(self):
        answers = removing(H2, "demo-api")
        answers[describe(H1)] = [ok(mapping(H1, "other-web", True))]
        answers[describe(H3)] = [NOT_FOUND]
        r, ctx = run(answers, hosts=",".join([H1, H2, H3]))
        self.assertEqual(states(r), [(H1, "blocked"), (H2, "removed"), (H3, "absent")])
        self.assertEqual(ctx.writes, [delete(H2).split(" ")])
        self.assertEqual(r.status, "blocked")
        self.assertEqual((outputs(r)["removed"], outputs(r)["deleteRan"]), ([H2], [H2]))
        self.assertNotIn("changed nothing", " ".join(r.lines))

    def test_a_delete_the_allowlist_would_refuse_ends_before_any_write(self):
        old = common.WRITE_SHAPES[SKILL]
        common.WRITE_SHAPES[SKILL] = []
        try:
            for mode in ("plan", "apply"):
                r, ctx = run(removing(), mode=mode)
                self.assertEqual((r.status, ctx.writes), ("failed", []))
                self.assertIn("cannot be removed with these arguments", r.lines[0])
        finally:
            common.WRITE_SHAPES[SKILL] = old


class TestTheReadAfterADelete(unittest.TestCase):
    def test_removed_only_when_the_host_read_again_has_no_mapping(self):
        r, ctx = run(removing(after=ok(mapping(H1, "demo-web"))))
        self.assertEqual((r.status, states(r)), ("failed", [(H1, "failed")]))
        self.assertIn("ended well, but the mapping is still read", r.lines[0])
        self.assertEqual((outputs(r)["removed"], outputs(r)["deleteRan"]), ([], [H1]))
        self.assertEqual(r.block["pending"][0]["reason"], "failed")

    def test_a_delete_that_fails(self):
        r, ctx = run(removing(answer=DELETE_DENIED, after=ok(mapping(H1, "demo-web"))))
        self.assertEqual((r.status, states(r)), ("failed", [(H1, "failed")]))
        self.assertEqual(ctx.ran, [describe(H1), delete(H1), describe(H1)])
        self.assertIn("could not be removed, and it is still there", r.lines[0])
        self.assertEqual(outputs(r)["deleteRan"], [])
        self.assertNotIn("PERMISSION_DENIED", text_of(r))

    def test_a_delete_that_fails_whose_mapping_is_gone_is_absent(self):
        r, _ = run(removing(answer=DELETE_DENIED))
        self.assertEqual((r.status, states(r)), ("unchanged", [(H1, "absent")]))
        self.assertIn("has no mapping any more", r.lines[0])
        self.assertEqual((outputs(r)["removed"], outputs(r)["deleteRan"]), ([], []))
        self.assertNotIn("changed nothing", " ".join(r.lines))

    def test_a_host_that_cannot_be_read_again_is_failed(self):
        for after in (DENIED, ok({}), common.Completed(0, "", "")):
            r, _ = run(removing(after=after))
            self.assertEqual((r.status, states(r)), ("failed", [(H1, "failed")]))
            self.assertIn("could not be read again", r.lines[0])

    def test_a_failed_delete_is_that_host_s_and_the_others_go_on(self):
        answers = removing(answer=DELETE_DENIED, after=ok(mapping(H1, "demo-web")))
        answers.update(removing(H2, "demo-api"))
        r, ctx = run(answers, hosts=H1 + "," + H2)
        self.assertEqual(states(r), [(H1, "failed"), (H2, "removed")])
        self.assertEqual(r.status, "failed")
        self.assertEqual(len(ctx.writes), 2)
        self.assertEqual((outputs(r)["removed"], outputs(r)["failed"]), ([H2], [H1]))

    def test_the_overall_status(self):
        gone = [NOT_FOUND]
        other = [ok(mapping(H2, "other-web"))]
        cases = [
            ("plan", {}, {describe(H2): gone}, "would-remove"),
            ("plan", {}, {describe(H2): other}, "blocked"),
            ("apply", {}, {describe(H2): gone}, "removed"),
            ("apply", {}, {describe(H2): other}, "blocked"),
            ("apply", {"after": ok(mapping(H1, "demo-web"))}, {describe(H2): other}, "failed"),
        ]
        for mode, kw, more, status in cases:
            with self.subTest(mode=mode, more=more):
                answers = removing(**kw)
                answers.update(more)
                r, _ = run(answers, hosts=H1 + "," + H2, mode=mode)
                self.assertEqual(r.status, status)


class TestArguments(unittest.TestCase):
    def refused(self, sentence, **over):
        r, ctx = run(removing(), **over)
        self.assertEqual((r.status, ctx.ran), ("failed", []), over)
        self.assertIn(sentence, r.lines)
        self.assertEqual(outputs(r)["addresses"], [])

    def test_each_argument_is_required(self):
        for name in ("projectId", "region", "project", "domain", "hosts"):
            self.refused("%s is missing." % name, **{name: None})

    def test_the_hosts(self):
        six = ",".join("demo-%s-dev.example.dev" % c for c in "abcdef")
        self.refused("hosts has more than 5 hosts: at most 5 in one call.", hosts=six)
        self.refused("hosts must be host names separated by , with no empty name.",
                     hosts=H1 + ",")
        self.refused("the host demo-dev.example.dev is given twice.", hosts=H1 + "," + H1)
        self.refused(skill.HOST_FORM % 1, hosts="*.example.dev")
        self.refused(skill.HOST_FORM % 2, hosts=H1 + ",Demo-api-dev.example.dev")
        self.refused("host 1 does not begin with demo-, the name of the project.",
                     hosts="other-dev.example.dev")
        self.refused("host 1 is not one label under example.dev, such as "
                     "demo-dev.example.dev.", hosts="demo-dev.example.net")
        self.refused("host 1 is not one label under example.dev, such as "
                     "demo-dev.example.dev.", hosts="demo-dev.sub.example.dev")
        self.refused("host 1 has two labels under example.dev and its second label is not "
                     "the project's own address, demo-dev.",
                     hosts="acme.demo-api-dev.example.dev")
        self.refused("host 1 has two labels under example.dev and its second label is not "
                     "the project's own address, demo-dev.",
                     hosts="acme.demo-hom.example.dev")
        self.refused("host 1 has two labels under example.dev and its second label is not "
                     "the project's own address, demo-dev.",
                     hosts="acme.other-dev.example.dev")

    def test_the_gcp_project_is_the_project_s(self):
        sentence = ("projectId is not the GCP project of an environment of the project demo "
                    "(aleogr-<environment>-demo-<random>).")
        for project_id in ("aleogr-shared-zz99", "demo-project-1", "aleogr-dev-other-ab12",
                           "aleogr-dev-demo-b-ab12", "aleogr-dev-demo-ab1"):
            self.refused(sentence, projectId=project_id)
        self.refused("projectId is not a GCP project id.", projectId="Demo")
        self.refused("region is not a Google Cloud region name (such as us-central1).",
                     region="us")
        self.refused("mode must be plan or apply.", mode="delete")
        self.refused(skill.D.PROJECT_FORM, project="Demo")
        self.refused(skill.D.DOMAIN_FORM, domain="Example.dev")

    def test_five_hosts_and_a_tenant_s_address(self):
        five = ["demo-%s-dev.example.dev" % c for c in "abcd"] + [H3]
        r, ctx = run(dict((describe(h), [NOT_FOUND]) for h in five), hosts=",".join(five),
                     mode="plan")
        self.assertEqual((r.status, len(states(r)), len(ctx.ran)), ("unchanged", 5, 5))


class TestTheCommand(unittest.TestCase):
    def test_the_command_has_both_modes(self):
        command = os.path.join(ROOT, "bin", PLUGIN)
        for extra in ([], ["plan"], ["apply"]):
            p = subprocess.run([command, "--has", SKILL] + extra, stdin=subprocess.DEVNULL,
                               stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            self.assertEqual(p.returncode, 0)


if __name__ == "__main__":
    unittest.main()

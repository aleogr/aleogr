"""Unit tests of gcp_address-describe: its one read per host, word for word and in the
argument's order, its four states, the wordings of a mapping that is not there, the
beta commands that are not installed, that nothing of gcloud's answer is printed, and
its arguments. The scenarios address-describe-* cover the rest, in the direct mode.

The skill's run() is given a context whose reads are the real ctx.read (so each command
passes the real table of reads); only execute(), the place a command runs, is replaced.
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
SKILL = "gcp_address-describe"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P = "aleogr-dev-demo-ab12"
R = "us-central1"
H1, S1 = "demo-dev.example.dev", "demo-web"
H2, S2 = "demo-api-dev.example.dev", "demo-api"
ARGS = {"projectId": P, "region": R, "project": "demo", "domain": "example.dev",
        "addresses": "%s=%s,%s=%s" % (H1, S1, H2, S2)}


def golden(host):
    return ("gcloud beta run domain-mappings describe --domain=%s --region=%s --project=%s "
            "--format=json" % (host, R, P))


RECORD_TEXT = ("Waiting for certificate provisioning. You must configure your DNS records "
               "for certificate issuance to begin.")


def mapping(host, service, ready=False, name=True):
    state = {"status": "True"} if ready else {
        "status": "Unknown", "reason": "CertificatePending", "message": RECORD_TEXT}
    doc = {"apiVersion": "domains.cloudrun.com/v1", "kind": "DomainMapping",
           "metadata": {"name": host, "namespace": "123456789012"},
           "spec": {"routeName": service},
           "status": {"conditions": [dict(state, type="Ready"),
                                     dict(state, type="CertificateProvisioned"),
                                     {"type": "DomainRoutable", "status": "True"}],
                      "resourceRecords": [{"name": host.split(".")[0], "type": "CNAME",
                                           "rrdata": "ghs.googlehosted.com."}]}}
    if not name:
        del doc["metadata"]
    return doc


def ok(obj):
    return common.Completed(0, json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


NOT_FOUND = err("(gcloud.beta.run.domain-mappings.describe) NOT_FOUND: Resource '%s' of kind "
                "'DOMAIN_MAPPING' in region '%s' in project '%s' does not exist." % (H1, R, P))
DENIED = err("(gcloud.beta.run.domain-mappings.describe) PERMISSION_DENIED: Permission "
             "'run.domainmappings.get' denied on resource 'namespaces/123456789012/"
             "domainmappings/%s' (or resource may not exist)." % H1)
BETA = err("(gcloud.beta) You do not currently have this command group installed.  Using it "
           "requires the installation of components: [beta]")


class FakeContext(common.Context):
    def __init__(self, args, answers):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill, "plan", args)
        self.answers = dict((golden(h), list(a)) for h, a in answers.items())
        self.ran = []

    def execute(self, argv, timeout=None, bearer=None):
        line = " ".join(argv)
        self.ran.append(line)
        self.test.assertIsNone(common.read_refusal(argv), line)
        answers = self.answers.get(line)
        return answers.pop(0) if answers else common.Completed(1, "", "ERROR: no answer")


class Case(unittest.TestCase):
    def run_skill(self, answers, **over):
        args = dict(ARGS, **over)
        args = {k: v for k, v in args.items() if v is not None}
        ctx = FakeContext(args, answers)
        ctx.test = self
        return skill.run(dict(args), ctx), ctx

    def one(self, answer):
        r, ctx = self.run_skill({H1: [answer]}, addresses="%s=%s" % (H1, S1))
        return r, ctx


def outputs(r):
    return r.block["outputs"]


def states(r):
    return [a["state"] for a in outputs(r)["addresses"]]


class TestGoldenReads(Case):
    def test_one_read_per_host_word_for_word_and_in_order(self):
        r, ctx = self.run_skill({H1: [ok(mapping(H1, S1, True))], H2: [NOT_FOUND]})
        self.assertEqual(ctx.ran, [golden(H1), golden(H2)])
        self.assertEqual(skill.describe_command(P, R, H1), [
            "gcloud", "beta", "run", "domain-mappings", "describe",
            "--domain=demo-dev.example.dev", "--region=us-central1",
            "--project=aleogr-dev-demo-ab12", "--format=json"])
        self.assertEqual(ctx.writes_run, [])
        self.assertEqual(r.status, "unchanged")

    def test_the_block(self):
        r, _ = self.run_skill({H1: [ok(mapping(H1, S1, True))], H2: [NOT_FOUND]})
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("cloud", "gcp", "address-describe", "plan", "unchanged"))
        self.assertEqual(b["outputs"], {
            "addresses": [{"host": H1, "service": S1, "state": "ready"},
                          {"host": H2, "service": S2, "state": "missing"}],
            "missing": [H2], "ready": [H1], "waiting": [], "refused": [], "other": []})
        self.assertEqual(b["resources"], [{"type": "domain-mapping",
                                           "id": "%s/%s/%s" % (P, R, H1), "name": H1,
                                           "labels": {}}])
        self.assertEqual(b["pending"], [])
        self.assertEqual(r.lines, [skill.READY_LINE % (H1, S1), skill.MISSING_LINE % (H2, P)])

    def test_the_module_writes_nothing_and_waits_for_nothing(self):
        self.assertFalse(getattr(skill, "WRITES", False))
        with open(skill.__file__, encoding="utf-8") as f:
            text = f.read()
        for word in ("ctx.write", "ctx.wait", "ctx.run(", "sleep", '"create"', '"delete"',
                     '"update"', "ctx.call"):
            self.assertNotIn(word, text)

    def test_the_read_is_a_read_and_no_skill_s_write(self):
        argv = skill.describe_command(P, R, H1)
        for plugin in (None, PLUGIN, "aleogr", "aleogr-dns-cloudflare"):
            self.assertIsNone(common.read_refusal(argv, plugin))
        for name in common.WRITE_SHAPES:
            self.assertIsNotNone(common.write_refusal(name, argv), name)


class TestStates(Case):
    def test_missing_in_each_wording(self):
        # gcloud's own two wordings (SDK 570: the API's text, which GetDomainMapping does
        # not catch, and describe.py's), each naming the domain mapping.
        for text in ("(gcloud.beta.run.domain-mappings.describe) NOT_FOUND: Resource '%s' "
                     "of kind 'DOMAIN_MAPPING' in region '%s' in project '%s' does not "
                     "exist." % (H1, R, P),
                     "NOT_FOUND: Resource 'x' of kind 'DOMAIN_MAPPING'",
                     "Resource 'x' of kind 'DOMAIN_MAPPING' does not exist.",
                     "(gcloud.beta.run.domain-mappings.describe) Cannot find domain mapping "
                     "for domain name [%s]" % H1):
            r, _ = self.one(err(text))
            self.assertEqual((r.status, states(r)), ("unchanged", ["missing"]), text)
            self.assertEqual(r.block["resources"], [])

    def test_not_found_about_anything_else_is_a_failed_read(self):
        # Finding 4: a bare NOT_FOUND or `does not exist` does not name the mapping.
        for text in ("NOT_FOUND: no such mapping", "The domain mapping could not be found.",
                     "The project %s does not exist or you lack permission." % P,
                     "(gcloud.beta.run.domain-mappings.describe) NOT_FOUND: Requested "
                     "entity was not found.",
                     "Region us-central9 does not exist.",
                     "NOT_FOUND: Resource '%s' of kind 'PROJECT' does not exist." % P,
                     "The service demo-web does not exist."):
            r, ctx = self.one(err(text))
            self.assertEqual((r.status, states(r)), ("failed", []), text)
            self.assertEqual(r.lines, [skill.READ_FAILED % (H1, P)], text)
            self.assertFalse(skill.not_found(text), text)

    def test_ready_needs_the_condition_ready_true(self):
        r, _ = self.one(ok(mapping(H1, S1, True)))
        self.assertEqual(states(r), ["ready"])
        for status in ("Unknown", "true", "TRUE", "false", "", 1, 0, None):
            doc = mapping(H1, S1, True)
            doc["status"]["conditions"][0]["status"] = status
            r, _ = self.one(ok(doc))
            self.assertEqual(states(r), ["waiting"], status)

    def refused_doc(self, reason="MappingAlreadyExists", status="False"):
        doc = mapping(H1, S1)
        doc["status"]["conditions"][0] = {
            "type": "Ready", "status": status, "reason": reason,
            "message": "Domain mapping to [%s] is already in use elsewhere." % H1}
        return doc

    def test_ready_false_is_refused_never_waiting(self):
        # Finding 1: the mapping Google marked as failed (gcloud's poller: `Ready`
        # `False` is failure, distinct from unknown).
        for status in ("False", False):
            r, ctx = self.one(ok(self.refused_doc(status=status)))
            self.assertEqual((r.status, states(r)), ("unchanged", ["refused"]), status)
            self.assertEqual(outputs(r)["refused"], [H1])
            self.assertEqual(outputs(r)["waiting"], [])
            self.assertEqual(r.block["resources"], [], "a refused mapping is not a resource")
            command = ("gcloud beta run domain-mappings delete --domain=%s --region=%s "
                       "--project=%s" % (H1, R, P))
            self.assertEqual(r.lines, [skill.REFUSED_LINE % (H1, S1),
                                       "The owner runs, by hand: " + command])
            self.assertIn("Google refused the mapping", r.lines[0])
            self.assertIn("in use by another project or by another mapping", r.lines[0])
            self.assertEqual(r.block["pending"], [{
                "item": H1, "reason": "refused",
                "how": skill.REFUSED_HOW % (H1, command, skill.AGAIN)}])
            self.assertEqual(ctx.ran, [golden(H1)], "the delete is text: nothing ran it")

    def test_only_ready_decides_and_its_reason_is_never_shown(self):
        # CertificateProvisioned or DomainRoutable `False` alone decide nothing.
        for i in (1, 2):
            for ready, state in ((True, "ready"), (False, "waiting")):
                doc = mapping(H1, S1, ready)
                doc["status"]["conditions"][i] = dict(
                    doc["status"]["conditions"][i], status="False", reason="CertificateFailed")
                r, _ = self.one(ok(doc))
                self.assertEqual(states(r), [state], (i, ready))
        for reason in ("MappingAlreadyExists", "CertificateFailed", "a reason; rm -rf"):
            r, _ = self.one(ok(self.refused_doc(reason=reason)))
            text = common.render_answer(r) + common.render_json(r)
            self.assertNotIn(reason, text)
            self.assertNotIn("already in use elsewhere", text)

    def test_two_ready_conditions_that_disagree_are_refused(self):
        doc = mapping(H1, S1, True)
        doc["status"]["conditions"].append({"type": "Ready", "status": "False"})
        r, _ = self.one(ok(doc))
        self.assertEqual(states(r), ["refused"])

    def test_a_refused_mapping_of_another_service_is_other(self):
        doc = self.refused_doc()
        doc["spec"]["routeName"] = "demo-old"
        r, _ = self.one(ok(doc))
        self.assertEqual(states(r), ["other"])

    def test_another_condition_that_is_true_is_not_ready(self):
        doc = mapping(H1, S1)
        self.assertEqual(doc["status"]["conditions"][2], {"type": "DomainRoutable",
                                                          "status": "True"})
        r, _ = self.one(ok(doc))
        self.assertEqual(states(r), ["waiting"])

    def test_waiting_without_conditions(self):
        for status in ({}, {"conditions": []}, {"conditions": "x"}, None, {"conditions": [7]}):
            doc = mapping(H1, S1)
            doc["status"] = status
            r, _ = self.one(ok(doc))
            self.assertEqual(states(r), ["waiting"], status)
        self.assertEqual(r.lines, [skill.WAITING_LINE % (H1, S1)])
        self.assertEqual(len(r.block["resources"]), 1)

    def test_other_and_its_service_is_not_shown(self):
        r, _ = self.one(ok(mapping(H1, "demo-old", True)))
        self.assertEqual((r.status, states(r)), ("unchanged", ["other"]))
        self.assertEqual(r.block["resources"], [])
        self.assertNotIn("demo-old", common.render_answer(r) + common.render_json(r))

    def test_the_mapped_service_is_spec_route_name(self):
        doc = mapping(H1, "demo-old", True)
        doc["status"]["mappedRouteName"] = S1  # not what is read
        r, _ = self.one(ok(doc))
        self.assertEqual(states(r), ["other"])

    def test_text_without_a_non_zero_exit_is_not_a_refusal(self):
        r, _ = self.one(common.Completed(0, json.dumps(mapping(H1, S1, True)),
                                         "WARNING: NOT_FOUND"))
        self.assertEqual(states(r), ["ready"])


class TestFailedReads(Case):
    def failed(self, answer, sentence=None):
        r, ctx = self.run_skill({H1: [answer], H2: [ok(mapping(H2, S2, True))]})
        self.assertEqual(r.status, "failed")
        self.assertEqual(ctx.ran, [golden(H1)], "the next host is not read")
        self.assertEqual(r.lines, [sentence or skill.READ_FAILED % (H1, P)])
        self.assertEqual(outputs(r)["addresses"], [])
        self.assertEqual(r.block["resources"], [])
        return r

    def test_a_refused_read(self):
        r = self.failed(DENIED)
        self.assertNotIn("betaMissing", outputs(r))

    def test_denied_is_never_missing_whatever_else_the_text_says(self):
        self.failed(err("PERMISSION_DENIED: denied, or the resource does not exist "
                        "(NOT_FOUND)"))

    def test_any_other_error(self):
        for text in ("INTERNAL: try again", "", "API [run.googleapis.com] not enabled",
                     "You do not currently have an active account selected."):
            self.failed(err(text))

    def test_an_answer_that_is_not_a_mapping_of_that_host(self):
        other_name = mapping(H2, S1, True)
        no_route = mapping(H1, S1, True)
        del no_route["spec"]
        route_not_text = mapping(H1, S1, True)
        route_not_text["spec"]["routeName"] = ["demo-web"]
        for answer in (common.Completed(0, "", ""), common.Completed(0, "not json", ""),
                       ok([]), ok({}), ok(other_name), ok(no_route), ok(route_not_text),
                       ok({"spec": {"routeName": ""}})):
            self.failed(answer)

    def test_a_mapping_without_a_name_is_judged_by_its_route(self):
        r, _ = self.one(ok(mapping(H1, S1, True, name=False)))
        self.assertEqual(states(r), ["ready"])

    def test_the_beta_commands_are_not_installed(self):
        for text in (BETA.err,
                     "ERROR: (gcloud) Invalid choice: 'beta'.",
                     "Run the following to install it:\n  $ gcloud components install beta"):
            r = self.failed(common.Completed(1, "", text), skill.BETA_MISSING)
            self.assertIs(outputs(r).get("betaMissing"), True)
        self.assertIn("gcloud components install beta", skill.BETA_MISSING)

    def test_a_failure_on_the_second_host_shows_nothing_of_the_first(self):
        r, ctx = self.run_skill({H1: [ok(mapping(H1, S1, True))], H2: [DENIED]})
        self.assertEqual((r.status, ctx.ran), ("failed", [golden(H1), golden(H2)]))
        self.assertEqual(r.lines, [skill.READ_FAILED % (H2, P)])
        self.assertEqual(outputs(r), {"addresses": [], "missing": [], "ready": [],
                                      "waiting": [], "refused": [], "other": []})


class TestNothingOfTheAnswerIsPrinted(Case):
    WORDS = ("123456789012", "ghs.googlehosted", "CertificatePending", "certificate "
             "provisioning", "PERMISSION_DENIED", "NOT_FOUND", "DOMAIN_MAPPING", "run."
             "domainmappings", "command group", "demo-old", "domains.cloudrun.com")

    def test_in_every_state(self):
        for answer in (ok(mapping(H1, S1, True)), ok(mapping(H1, S1)), NOT_FOUND, DENIED, BETA,
                       ok(mapping(H1, "demo-old")), err("INTERNAL: 123456789012")):
            r, _ = self.one(answer)
            text = common.render_answer(r) + common.render_json(r)
            for word in self.WORDS:
                self.assertNotIn(word, text)

    def test_through_the_real_ending_of_a_run(self):
        ctx = FakeContext(dict(ARGS), {H1: [ok(mapping(H1, S1))], H2: [NOT_FOUND]})
        ctx.test = self
        result, code, why = common.run_skill(skill, dict(ARGS), ctx)
        self.assertEqual((result.status, code, why), ("unchanged", common.EXIT_OK, None))
        doc = json.loads(common.render_json(result))
        self.assertEqual(doc["outputs"]["waiting"], [H1])
        self.assertEqual(doc["outputs"]["missing"], [H2])


class TestArguments(Case):
    def refused(self, sentence, **over):
        r, ctx = self.run_skill({}, **over)
        self.assertEqual((r.status, ctx.ran), ("failed", []), over)
        self.assertIn(sentence, r.lines, over)
        self.assertEqual(outputs(r)["addresses"], [])

    def test_missing_arguments(self):
        for key in ("projectId", "region", "project", "domain", "addresses"):
            self.refused("%s is missing." % key, **{key: None})

    def test_project_and_domain(self):
        for project in ("Demo", "demo-", "1demo", "d" * 15, "demo\n", "demo.x"):
            self.refused(skill.PROJECT_FORM, project=project)
        for domain in ("Example.dev", "example", "example.dev.", ".example.dev",
                       "example.d3v", "ex ample.dev", "a" * 250 + ".dev"):
            self.refused(skill.DOMAIN_FORM, domain=domain)

    def test_a_host_outside_the_domain_or_the_project(self):
        # Finding 2: the rule of cloudflare_record-describe.validate for the same hosts.
        for host in ("demo-dev.example.net", "demo-dev.sub.example.dev", "demo-dev.xexample.dev",
                     "demo-dev.example.dev.org"):
            self.refused(skill.HOST_DOMAIN % (1, "example.dev", "demo", "example.dev"),
                         addresses="%s=%s" % (host, S1))
        for host in ("other-dev.example.dev", "demo.example.dev", "demos-dev.example.dev",
                     "dem-dev.example.dev"):
            self.refused(skill.HOST_PROJECT % (1, "demo"), addresses="%s=%s" % (host, S1))
        self.refused(skill.HOST_DOMAIN % (1, "example.dev", "demo", "example.dev"),
                     addresses="other-dev.example.net=%s" % S1)  # the review's probe
        self.refused(skill.HOST_PROJECT % (2, "demo"),
                     addresses="%s=%s,other-dev.example.dev=%s" % (H1, S1, S2))

    def test_a_service_of_another_project(self):
        for service in ("other-web", "demos-web", "demoweb"):
            self.refused(skill.SERVICE_PROJECT % (1, "demo"),
                         addresses="%s=%s" % (H1, service))

    def test_the_project_a_and_the_project_a_b(self):
        # The names of `a-b` are names of `a` too (a component `b`): the skill holds the
        # other direction, and the names of `a` are never names of `a-b`.
        args = dict(projectId="aleogr-dev-a-b-ab12", project="a-b")
        self.refused(skill.HOST_PROJECT % (1, "a-b"),
                     addresses="a-dev.example.dev=a-b-web", **args)
        self.refused(skill.SERVICE_PROJECT % (1, "a-b"),
                     addresses="a-b-dev.example.dev=a-webby", **args)
        r, ctx = self.run_skill({}, addresses="a-b-dev.example.dev=a-b-web", **args)
        self.assertEqual(len(ctx.ran), 1)

    def test_project_and_region(self):
        self.refused("projectId is not a GCP project id.", projectId="Demo")
        self.refused("projectId is not a GCP project id.", projectId=P + "\n")
        self.refused("region is not a Google Cloud region name (such as us-central1).",
                     region="us central1")
        self.refused("region is not a Google Cloud region name (such as us-central1).",
                     region="--format=yaml")

    def test_the_form_of_addresses(self):
        for raw in (H1, "%s=" % H1, "=%s" % S1, "%s=%s," % (H1, S1), ",%s=%s" % (H1, S1),
                    "%s=%s,,%s=%s" % (H1, S1, H2, S2)):
            self.refused(skill.ADDRESSES_FORM, addresses=raw)

    def test_hosts_outside_the_form(self):
        for host in ("Demo-dev.example.dev", "example.dev", "*.example.dev",
                     "demo-dev.example.dev.", "demo_dev.example.dev", "1demo.example.dev",
                     "demo-dev.example.dev/x", "demo-dev.example.dev --region=x",
                     "-demo.example.dev", "demo-dev.example.d3v", "a." + "b" * 64 + ".dev"):
            self.refused(skill.HOST_FORM % 1, addresses="%s=%s" % (host, S1))
        self.refused(skill.HOST_FORM % 2, addresses="%s=%s,x=%s" % (H1, S1, S2))

    def test_services_outside_the_form(self):
        for service in ("web", "Demo-web", "demo-web-", "demo web", "demo-web=x",
                        "d" * 31, "--async", "demo-web\n"):
            self.refused(skill.SERVICE_FORM % 1, addresses="%s=%s" % (H1, service))

    def test_a_host_twice(self):
        self.refused(skill.HOST_TWICE % H1, addresses="%s=%s,%s=%s" % (H1, S1, H1, S2))
        self.refused(skill.HOST_TWICE % H1, addresses="%s=%s,%s=%s" % (H1, S1, H1, S1))
        r, _ = self.run_skill({}, addresses=",".join(["%s=%s" % (H1, S1)] * 3))
        self.assertEqual(r.lines, [skill.HOST_TWICE % H1])

    def test_two_hosts_of_one_service_are_accepted(self):
        r, ctx = self.run_skill({H1: [NOT_FOUND], H2: [NOT_FOUND]},
                                addresses="%s=%s,%s=%s" % (H1, S1, H2, S1))
        self.assertEqual((r.status, len(ctx.ran)), ("unchanged", 2))

    def test_every_problem_is_said(self):
        r, _ = self.run_skill({}, projectId="X", region="y",
                              addresses="%s=%s,%s=web" % (H1, S1, H2))
        self.assertEqual(len(r.lines), 3)

    def test_the_patterns_are_the_shared_module_s(self):
        self.assertEqual(skill._HOST.pattern, common.HOST_RE)
        self.assertIs(skill._SERVICE, common.SERVICE_ARG.re)

    def test_the_longest_names_pass_the_table_of_reads(self):
        host = "a" * 14 + "-" + "c" * 48 + "." + "b" * 63 + ".dev"
        self.assertEqual(len(host.split(".")[0]), 63)
        r, ctx = self.run_skill({}, addresses="%s=%s" % (host, "a" * 14 + "-" + "d" * 15),
                                project="a" * 14, domain="b" * 63 + ".dev")
        self.assertEqual(len(ctx.ran), 1)
        self.assertEqual(r.status, "failed")  # no answer was given: the read failed


if __name__ == "__main__":
    unittest.main()

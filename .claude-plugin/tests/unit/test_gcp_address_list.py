"""Unit tests of gcp_address-list: its one read, word for word, the list it gives (each
mapping's host and service, sorted by host), that an empty JSON list is an empty list
and anything else that is not a list of mappings is `failed` with `mappings` null, the
beta commands that are not installed, that nothing of gcloud's answer is printed, and
its arguments. The scenarios address-list-* cover the rest, in the direct mode.

The skill's run() is given a context whose reads are the real ctx.read (so the command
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
SKILL = "gcp_address-list"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)
describe = load_skill(PLUGIN, "gcp_address-describe")

P = "aleogr-dev-demo-ab12"
R = "us-central1"
H1, S1 = "demo-dev.example.dev", "demo-web"
H2, S2 = "demo-api-dev.example.dev", "demo-api"
H3 = "acme.demo-dev.example.dev"
ARGS = {"projectId": P, "region": R}
GOLDEN = ("gcloud beta run domain-mappings list --region=us-central1 "
          "--project=aleogr-dev-demo-ab12 --format=json")
RECORD_TEXT = ("Waiting for certificate provisioning. You must configure your DNS records "
               "for certificate issuance to begin.")


def mapping(host, service, ready=True):
    state = {"status": "True"} if ready else {
        "status": "Unknown", "reason": "CertificatePending", "message": RECORD_TEXT}
    return {"apiVersion": "domains.cloudrun.com/v1", "kind": "DomainMapping",
            "metadata": {"name": host, "namespace": "123456789012"},
            "spec": {"routeName": service},
            "status": {"conditions": [dict(state, type="Ready"),
                                      dict(state, type="CertificateProvisioned"),
                                      {"type": "DomainRoutable", "status": "True"}],
                       "resourceRecords": [{"name": host.split(".")[0], "type": "CNAME",
                                            "rrdata": "ghs.googlehosted.com."}]}}


def without(doc, *path):
    """A copy of `doc` with the key at `path` removed."""
    doc = json.loads(json.dumps(doc))
    at = doc
    for key in path[:-1]:
        at = at[key]
    del at[path[-1]]
    return doc


def having(doc, value, *path):
    """A copy of `doc` with `value` at `path`."""
    doc = json.loads(json.dumps(doc))
    at = doc
    for key in path[:-1]:
        at = at[key]
    at[path[-1]] = value
    return doc


def ok(obj):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def err(text, code=1):
    return common.Completed(code, "", "ERROR: " + text)


DENIED = err("(gcloud.beta.run.domain-mappings.list) PERMISSION_DENIED: Permission "
             "'run.domainmappings.list' denied on resource 'namespaces/123456789012/"
             "domainmappings' (or resource may not exist).")
BETA = err("(gcloud.beta) You do not currently have this command group installed.  Using it "
           "requires the installation of components: [beta]")
ONE = mapping(H1, S1)
# Answers with exit 0 that are not a list of mappings this tooling reads.
NOT_LISTS = (
    "", "   ", "\n", "not json", "Listed 0 items.", "null", "{}", "true", "0", '""',
    json.dumps(ONE),                                    # one mapping, not a list
    json.dumps({"items": [ONE]}),                       # the API's own envelope
    json.dumps([ONE])[:-1], json.dumps([ONE]) * 2,
    json.dumps([None]), json.dumps(["x"]), json.dumps([[ONE]]), json.dumps([ONE, H2]),
    json.dumps([{}]),
    json.dumps([without(ONE, "metadata")]), json.dumps([without(ONE, "metadata", "name")]),
    json.dumps([without(ONE, "spec")]), json.dumps([without(ONE, "spec", "routeName")]),
    json.dumps([having(ONE, "x", "metadata")]), json.dumps([having(ONE, [S1], "spec")]),
    json.dumps([having(ONE, None, "metadata", "name")]),
    json.dumps([having(ONE, None, "spec", "routeName")]),
    json.dumps([having(ONE, [H1], "metadata", "name")]),
    json.dumps([having(ONE, 1, "spec", "routeName")]),
    json.dumps([having(ONE, "", "spec", "routeName")]),  # no service at all
    json.dumps([ONE, without(mapping(H2, S2), "spec", "routeName")]),
    json.dumps([ONE, mapping(H1, S1)]), json.dumps([ONE, mapping(H1, S2)]),  # a host twice
)
BAD_HOSTS = ("Demo-dev.example.dev", "demo-dev.example.dev.", "*.example.dev",
             "demo_dev.example.dev", "example.dev", "demo-dev", "demo-dev.example.dev\n",
             " demo-dev.example.dev", "demo-dev.example.dev --project=other",
             "-demo.example.dev", "demo-dev..example.dev", "x" * 64 + ".example.dev",
             "https://demo-dev.example.dev", "demo-dev.example.dev/x", "démo.example.dev")
BAD_SERVICES = ("Demo-web", "demo_web", "demo", "demo-web-", "-demo-web", "1demo-web",
                "demo-web\n", "demo-web --flag", "d" * 31, "demo-web;x",
                "namespaces/1/services/demo-web")


class FakeContext(common.Context):
    def __init__(self, args, answer, mode="plan", read_only=False):
        common.Context.__init__(self, PLUGIN, ROOT, SKILL, skill, mode, args,
                                read_only=read_only)
        self.answer = answer
        self.ran = []

    def execute(self, argv, timeout=None, bearer=None):
        self.ran.append(" ".join(argv))
        assert bearer is None
        assert common.read_refusal(argv) is None, argv
        return self.answer


def run_skill(answer, **over):
    args = dict(ARGS, **over)
    args = {k: v for k, v in args.items() if v is not None}
    ctx = FakeContext(args, answer, mode=args.get("mode", "plan"))
    return skill.run(dict(args), ctx), ctx


def shown(r):
    return common.render_answer(r) + common.render_json(r)


class TestTheRead(unittest.TestCase):
    def test_one_read_word_for_word(self):
        r, ctx = run_skill(ok([ONE, mapping(H2, S2)]))
        self.assertEqual(ctx.ran, [GOLDEN])
        self.assertEqual(skill.list_command(P, R), [
            "gcloud", "beta", "run", "domain-mappings", "list", "--region=us-central1",
            "--project=aleogr-dev-demo-ab12", "--format=json"])
        self.assertEqual((ctx.writes_run, r.status), ([], "unchanged"))

    def test_the_read_is_a_read_and_no_skill_s_write(self):
        argv = skill.list_command(P, R)
        for plugin in (None, PLUGIN, "aleogr", "aleogr-dns-cloudflare"):
            self.assertIsNone(common.read_refusal(argv, plugin))
            self.assertIsNone(common.read_use_refusal(argv, plugin, None))
        for name in common.WRITE_SHAPES:
            self.assertIsNotNone(common.write_refusal(name, argv, root=ROOT, plugin=PLUGIN),
                                 name)
        self.assertNotIn(SKILL, common.WRITE_SHAPES)

    def test_no_other_form_of_the_list_is_a_read(self):
        for more in (["--limit=1"], ["--filter=metadata.name:x"], ["--namespace=other"],
                     ["--format=yaml"], ["--platform=gke"], ["--cluster=x"]):
            self.assertIsNotNone(common.read_refusal(skill.list_command(P, R) + more), more)
        self.assertIsNotNone(common.read_refusal(skill.list_command(P, R)[:-1]))

    def test_the_module_writes_nothing_and_waits_for_nothing(self):
        self.assertFalse(getattr(skill, "WRITES", False))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        for word in ("ctx.write", "ctx.wait", "ctx.run(", "sleep", '"create"', '"delete"',
                     '"update"', '"describe"', "ctx.call", "print(", "open(", "subprocess",
                     "c.err", "curl", "secret"):
            self.assertNotIn(word, code, word)

    def test_mode_apply_and_read_only_change_nothing(self):
        for mode, read_only in (("apply", False), ("plan", True), ("apply", True)):
            args = dict(ARGS, mode=mode)
            ctx = FakeContext(args, ok([ONE]), mode=mode, read_only=read_only)
            r = skill.run(dict(args), ctx)
            self.assertFalse(ctx.writable)
            self.assertEqual((ctx.ran, r.block["mode"], r.block["outputs"]),
                             ([GOLDEN], "plan", {"mappings": [{"host": H1, "service": S1}]}))


class TestTheList(unittest.TestCase):
    def test_each_host_and_service_sorted_by_host(self):
        r, _ = run_skill(ok([ONE, mapping(H3, S1, False), mapping(H2, S2)]))
        b = r.block
        self.assertEqual((b["family"], b["provider"], b["action"], b["mode"], b["status"]),
                         ("cloud", "gcp", "address-list", "plan", "unchanged"))
        self.assertEqual(b["outputs"], {"mappings": [
            {"host": H3, "service": S1}, {"host": H2, "service": S2},
            {"host": H1, "service": S1}]})
        self.assertEqual(b["resources"], [
            {"type": "domain-mapping", "id": "%s/%s/%s" % (P, R, h), "name": h, "labels": {}}
            for h in (H3, H2, H1)])
        self.assertEqual((b["pending"], b["cost"]),
                         ([], {"fixed": False, "notes": "read-only"}))
        self.assertEqual(r.lines, [skill.MAPPING_LINE % (H3, S1), skill.MAPPING_LINE % (H2, S2),
                                   skill.MAPPING_LINE % (H1, S1)])
        self.assertEqual(skill.MAPPING_LINE % (H1, S1),
                         "The address demo-dev.example.dev is mapped to the service demo-web.")

    def test_the_order_of_the_answer_does_not_matter(self):
        items = [mapping(H2, S2), ONE, mapping(H3, S1)]
        want = run_skill(ok(items))[0].block
        for other in (items[::-1], [items[1], items[2], items[0]]):
            self.assertEqual(run_skill(ok(other))[0].block, want)

    def test_an_empty_json_list_is_no_mapping(self):
        for text in ("[]", "[]\n", " [ ] "):
            r, _ = run_skill(ok(text))
            self.assertEqual((r.status, r.block["outputs"], r.block["resources"], r.lines),
                             ("unchanged", {"mappings": []}, [],
                              ["aleogr-dev-demo-ab12 has no domain mapping in us-central1."]))

    def test_no_mapping_is_judged(self):
        """A mapping is listed whatever its conditions say, and with no status at all."""
        for item in (mapping(H1, S1, False), without(ONE, "status"),
                     having(ONE, [{"type": "Ready", "status": "False"}], "status",
                            "conditions"),
                     {"metadata": {"name": H1}, "spec": {"routeName": S1}}):
            r, _ = run_skill(ok([item]))
            self.assertEqual(r.block["outputs"], {"mappings": [{"host": H1, "service": S1}]})

    def test_a_mapping_of_any_project_s_name_is_listed(self):
        """The skill knows no project name and no domain: the caller compares."""
        r, _ = run_skill(ok([mapping("other-dev.example.net", "other-web"),
                             mapping("a.b.c.example.org", "zzzzzz")]))
        self.assertEqual(r.block["outputs"]["mappings"],
                         [{"host": "a.b.c.example.org", "service": "zzzzzz"},
                          {"host": "other-dev.example.net", "service": "other-web"}])

    def test_the_longest_names_pass(self):
        host = "a" * 63 + "." + "b" * 63 + ".example.dev"
        r, _ = run_skill(ok([mapping(host, "d" * 30)]))
        self.assertEqual(r.block["outputs"]["mappings"], [{"host": host, "service": "d" * 30}])

    def test_the_patterns_are_the_shared_module_s(self):
        self.assertEqual(skill.D._HOST.pattern, common.HOST_RE)
        self.assertIs(skill.D._SERVICE, common.SERVICE_ARG.re)
        self.assertEqual(skill.D._HOST.pattern, describe._HOST.pattern)


class TestFailedReads(unittest.TestCase):
    def check(self, answer, line, more=None):
        r, ctx = run_skill(answer)
        want = {"mappings": None}
        want.update(more or {})
        self.assertEqual((r.status, r.block["outputs"], r.block["resources"], r.lines),
                         ("failed", want, [], [line]))
        self.assertEqual(ctx.ran, [GOLDEN])
        return r

    def test_an_answer_that_is_not_a_list_of_mappings(self):
        for text in NOT_LISTS:
            with self.subTest(text=text[:60]):
                self.check(ok(text), skill.ANSWER_FAILED % (P, R))
        self.assertEqual(skill.ANSWER_FAILED % (P, R),
                         "The answer about the domain mappings of aleogr-dev-demo-ab12 in "
                         "us-central1 could not be understood. Nothing of it is shown.")

    def test_a_host_outside_the_pattern_is_never_passed_on(self):
        for host in BAD_HOSTS:
            with self.subTest(host=host):
                r = self.check(ok([ONE, mapping(host, S1)]), skill.ANSWER_FAILED % (P, R))
                self.assertNotIn(json.dumps(host)[1:-1], shown(r).replace(H1, ""))

    def test_a_service_outside_the_pattern_is_listed_with_no_service(self):
        """A mapping made by hand, to a service whose name is not one this tooling gives:
        its host is listed with `service` null, the other mappings are listed as they
        are (one such mapping never fails the whole list), and the name is never passed
        on or shown."""
        for service in BAD_SERVICES + ("hello", "h"):
            with self.subTest(service=service):
                r, c = run_skill(ok([mapping(H2, S2), mapping(H1, service)]))
                self.assertEqual(c.ran, [GOLDEN])
                self.assertEqual(r.block["status"], "unchanged")
                self.assertEqual(r.block["outputs"], {"mappings": [
                    {"host": H2, "service": S2}, {"host": H1, "service": None}]})
                self.assertEqual(r.block["pending"], [])
                self.assertEqual(r.lines, [skill.MAPPING_LINE % (H2, S2),
                                           skill.FOREIGN_LINE % H1])
                self.assertEqual([x["name"] for x in r.block["resources"]], [H2, H1])
                # Nothing shown depends on the name: the answer is the one of any other.
                self.assertEqual(shown(r), shown(run_skill(
                    ok([mapping(H2, S2), mapping(H1, "zz")]))[0]))
        self.assertEqual(skill.FOREIGN_LINE % H1,
                         "The address demo-dev.example.dev is mapped to a service whose name "
                         "is not one this tooling gives a service.")
        self.assertEqual(skill.parse_mappings(json.dumps([mapping(H1, "hello")])),
                         [(H1, None)])
        # The host of such a mapping is still held to its pattern, and a host twice fails.
        for host in BAD_HOSTS:
            self.check(ok([ONE, mapping(host, "hello")]), skill.ANSWER_FAILED % (P, R))
        self.check(ok([ONE, mapping(H1, "hello")]), skill.ANSWER_FAILED % (P, R))

    def test_a_non_zero_exit(self):
        line = skill.READ_FAILED % (P, R)
        self.assertEqual(line, "The domain mappings of aleogr-dev-demo-ab12 could not be read "
                               "in us-central1. Check that the Cloud Run API is enabled there "
                               "and that the active gcloud account is signed in and may read "
                               "its domain mappings.")
        for answer in (DENIED, err("INTERNAL: 123456789012"), err("", 2),
                       common.Completed(1, "[]", ""),
                       common.Completed(1, json.dumps([ONE]), ""),
                       common.Completed(124, "", ""), common.Completed(127, "", ""),
                       err("NOT_FOUND: Resource of kind 'DOMAIN_MAPPING' does not exist."),
                       err("Cannot find domain mapping for domain name [x]")):
            with self.subTest(answer=answer):
                self.check(answer, line)

    def test_the_beta_commands_are_not_installed(self):
        for answer in (BETA, err("Invalid choice: 'beta'.", 2),
                       err("run: gcloud components install beta")):
            r = self.check(answer, describe.BETA_MISSING, {"betaMissing": True})
            self.assertIn("gcloud components install beta", r.lines[0])
        self.assertEqual(skill.BETA_MISSING, describe.BETA_MISSING)

    def test_text_without_a_non_zero_exit_is_not_a_failure(self):
        r, _ = run_skill(common.Completed(0, "[]", "Listed 0 items.\nERROR: beta "
                                                   "gcloud components install beta"))
        self.assertEqual((r.status, r.block["outputs"]), ("unchanged", {"mappings": []}))


class TestNothingOfTheAnswerIsPrinted(unittest.TestCase):
    WORDS = ("123456789012", "ghs.googlehosted", "CertificatePending", "certificate "
             "provisioning", "PERMISSION_DENIED", "NOT_FOUND", "DOMAIN_MAPPING", "run."
             "domainmappings", "command group", "domains.cloudrun.com", "ERROR", "Unknown",
             "DomainRoutable", "rrdata")

    def test_in_every_case(self):
        for answer in (ok([ONE, mapping(H2, S2, False)]), ok("[]"), DENIED, BETA,
                       err("INTERNAL: 123456789012"), ok(ONE), ok("123456789012"),
                       ok([mapping("Bad.123456789012.dev", S1)]),
                       ok([mapping(H1, "123456789012")])):
            r, _ = run_skill(answer)
            for word in self.WORDS:
                self.assertNotIn(word, shown(r))

    def test_through_the_real_ending_of_a_run(self):
        ctx = FakeContext(dict(ARGS), ok([ONE, mapping(H2, S2, False)]))
        result, code, why = common.run_skill(skill, dict(ARGS), ctx)
        self.assertEqual((result.status, code, why), ("unchanged", common.EXIT_OK, None))
        doc = json.loads(common.render_json(result))
        self.assertEqual(doc["outputs"], {"mappings": [{"host": H2, "service": S2},
                                                       {"host": H1, "service": S1}]})
        ctx = FakeContext(dict(ARGS), ok("{}"))
        result, code, why = common.run_skill(skill, dict(ARGS), ctx)
        doc = json.loads(common.render_json(result))
        self.assertEqual((doc["status"], doc["outputs"]), ("failed", {"mappings": None}))


class TestArguments(unittest.TestCase):
    def refused(self, sentence, **over):
        r, ctx = run_skill(ok("[]"), **over)
        self.assertEqual((r.status, ctx.ran, r.block["outputs"]),
                         ("failed", [], {"mappings": None}))
        self.assertIn(sentence, r.lines)
        return r

    def test_missing_arguments(self):
        self.refused("projectId is missing.", projectId=None)
        self.refused("region is missing.", region=None)
        r = self.refused("region is missing.", region="", projectId="")
        self.assertEqual(r.lines, ["projectId is missing.", "region is missing."])

    def test_project_and_region(self):
        for value in ("Demo", "ab", "aleogr-dev-demo-ab12 --format=yaml", "a" * 31,
                      "aleogr-dev-demo-ab12\n", "aleogr-dev-demo-"):
            self.refused("projectId is not a GCP project id.", projectId=value)
        for value in ("us", "US-central1", "us-central1 --project=x", "us-central1\n",
                      "us-central1,europe-west1", "-", "us-central"):
            self.refused("region is not a Google Cloud region name (such as us-central1).",
                         region=value)

    def test_no_other_argument_is_needed(self):
        r, ctx = run_skill(ok("[]"), project="demo", domain="example.dev")
        self.assertEqual((r.status, ctx.ran), ("unchanged", [GOLDEN]))


if __name__ == "__main__":
    unittest.main()

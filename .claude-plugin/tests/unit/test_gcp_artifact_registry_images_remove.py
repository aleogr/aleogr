"""Unit tests of gcp-artifact-registry_images-remove (stage 6.1c-1): its golden write, one
list of the repository's packages, each component `removable` or `absent`, the list read
again that decides, the list of the packages that are not a declared component
(`list=yes`), and that a declared component's package is never removed. The scenarios
images-remove-* cover the rest, in the direct mode.

The skill's run() is given a context whose reads and writes are the real ctx.read and
ctx.write (each command passes the real allowlists); only execute() is replaced. No
provider command runs.
"""

import json
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import aleogr_common as common, load_skill, plugin_root  # noqa: E402

PLUGIN = "aleogr-registry-gcp-artifact-registry"
SKILL = "gcp-artifact-registry_images-remove"
ROOT = plugin_root(PLUGIN)
skill = load_skill(PLUGIN, SKILL)

P = "aleogr-dev-demo-ab12"
R = "us-central1"
ARGS = {"projectId": P, "project": "demo", "region": R, "components": "old", "mode": "apply"}

LIST = ("gcloud artifacts packages list --repository=demo --location=%s --project=%s "
        "--format=json" % (R, P))


def delete(c):
    return ("gcloud artifacts packages delete %s --repository=demo --location=%s --project=%s "
            "--quiet" % (c, R, P))


def ok(obj):
    return common.Completed(0, obj if isinstance(obj, str) else json.dumps(obj), "")


def err(text):
    return common.Completed(1, "", "ERROR: " + text)


def packages(*names):
    # The bare name: what gcloud prints (the real run of 2026-12-05).
    return ok([{"name": n,
                "createTime": "2026-12-01T10:00:00Z", "updateTime": "2026-12-01T10:00:00Z"}
               for n in names])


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


class TestTheGoldenWrite(unittest.TestCase):
    def test_removed_then_listed_again(self):
        r, ctx = run({LIST: [packages("web", "old"), packages("web")],
                      delete("old"): [ok("Deleted package [old].")]})
        self.assertEqual(ctx.writes, [delete("old")])
        self.assertEqual(ctx.ran, [LIST, delete("old"), LIST])
        self.assertEqual(skill.delete_command(P, "demo", R, "old"), delete("old").split(" "))
        self.assertEqual((r.status, out(r)), ("removed", {
            "repository": "present", "components": [{"component": "old", "state": "removed"}],
            "removable": [], "removed": ["old"], "absent": [], "failed": [],
            "undeclaredPackages": None, "otherPackages": None}))
        self.assertEqual(r.lines, [skill.REMOVED_LINE % "old"])

    def test_it_is_this_skill_s_only_write(self):
        argv = delete("old").split(" ")
        self.assertIsNone(common.write_refusal(SKILL, argv, root=ROOT))
        for other in ("gcp-artifact-registry_cleanup-configure", "gcp_deploy-remove",
                      "project-apply"):
            self.assertIsNotNone(common.write_refusal(other, argv, root=ROOT))
        self.assertIsNotNone(common.write_refusal(SKILL, delete("old").replace(
            "--repository=demo", "--repository=other").split(" "), root=ROOT))
        with open(skill.__file__, encoding="utf-8") as f:
            code = f.read().split('"""', 2)[2]
        self.assertEqual(code.count("ctx.write("), 1)
        for word in ("ctx.run(", "subprocess", "os.environ", "print(", "c.err"):
            self.assertNotIn(word, code, word)

    def test_the_plan_writes_nothing(self):
        r, ctx = run({LIST: [packages("web", "old")]}, mode=None)
        self.assertEqual((ctx.ran, ctx.writes), ([LIST], []))
        self.assertEqual((r.status, r.block["mode"]), ("would-remove", "plan"))
        self.assertEqual(out(r)["removable"], ["old"])
        self.assertEqual(r.lines, [skill.WOULD % ("old", "demo")])

    def test_read_only_refuses_the_write(self):
        ctx = FakeContext(dict(ARGS), {LIST: [packages("old")]}, read_only=True)
        with self.assertRaises(common.WriteRefused):
            skill.run(dict(ARGS), ctx)
        self.assertEqual(ctx.writes, [])


class TestTheStates(unittest.TestCase):
    def test_absent_changes_nothing(self):
        for mode in ("plan", "apply"):
            with self.subTest(mode=mode):
                r, ctx = run({LIST: [packages("web")]}, mode=mode)
                self.assertEqual((ctx.ran, r.status), ([LIST], "unchanged"))
                self.assertEqual(out(r)["absent"], ["old"])
                self.assertEqual(r.lines, [skill.ABSENT_LINE % ("old", "demo")])

    def test_the_repository_absent_is_every_image_absent(self):
        missing = err('NOT_FOUND: Requested entity was not found.')
        r, ctx = run({LIST: [missing]}, components="old,api")
        self.assertEqual((r.status, out(r)["repository"], out(r)["absent"]),
                         ("unchanged", "absent", ["old", "api"]))
        self.assertEqual(r.lines, [skill.NO_REPOSITORY % ("demo", R)])

    def test_a_package_named_in_full_is_read_too(self):
        full = "projects/%s/locations/%s/repositories/demo/packages/old" % (P, R)
        r, ctx = run({LIST: [ok([{"name": full}, {"name": "web"}])]}, mode="plan")
        self.assertEqual((r.status, out(r)["removable"]), ("would-remove", ["old"]))

    def test_a_list_that_fails_or_is_not_understood(self):
        for answer in (err("PERMISSION_DENIED"), ok("not json"), ok({"a": 1}), ok([1]),
                       ok([{"x": 1}]), ok([{"name": "repositories/demo/packages/old"}])):
            with self.subTest(answer=answer):
                r, ctx = run({LIST: [answer]})
                self.assertEqual((r.status, ctx.writes), ("failed", []))
                self.assertIsNone(out(r)["repository"])

    def test_gone_though_the_delete_failed(self):
        r, _ctx = run({LIST: [packages("old"), packages()],
                       delete("old"): [err("something")]})
        self.assertEqual((r.status, out(r)["absent"], out(r)["removed"]),
                         ("removed", ["old"], []))
        self.assertEqual(r.lines, [skill.GONE_LINE % "old"])

    def test_still_there_fails(self):
        r, _ctx = run({LIST: [packages("old"), packages("old")],
                       delete("old"): [ok("")]})
        self.assertEqual((r.status, out(r)["failed"]), ("failed", ["old"]))
        self.assertEqual(r.lines, [skill.STILL_LINE % "old"])
        self.assertEqual(r.block["pending"][0]["item"], "old")

    def test_not_read_again_fails(self):
        r, _ctx = run({LIST: [packages("old"), err("boom")], delete("old"): [ok("")]})
        self.assertEqual((r.status, out(r)["failed"]), ("failed", ["old"]))
        self.assertEqual(r.lines, [skill.NOT_CONFIRMED % "old"])

    def test_several_components_in_their_order(self):
        r, ctx = run({LIST: [packages("a", "b"), packages()], delete("a"): [ok("")],
                      delete("b"): [ok("")]}, components="b,c,a")
        self.assertEqual(ctx.writes, [delete("b"), delete("a")])
        self.assertEqual([x["state"] for x in out(r)["components"]],
                         ["removed", "absent", "removed"])


class TestTheUndeclaredList(unittest.TestCase):
    def test_the_packages_not_declared_sorted(self):
        r, ctx = run({LIST: [packages("web", "zeta", "old", "api", "a%2Fb")]},
                     components=None, mode=None, declared="web,api", list="yes")
        self.assertEqual((ctx.ran, ctx.writes, r.status), ([LIST], [], "unchanged"))
        self.assertEqual(out(r)["undeclaredPackages"], ["old", "zeta"])
        self.assertEqual(out(r)["otherPackages"], ["a%2Fb"])
        self.assertEqual(out(r)["components"], [])
        self.assertEqual(r.lines, [skill.UNDECLARED_LINE % ("old", "demo"),
                                   skill.UNDECLARED_LINE % ("zeta", "demo"),
                                   skill.OTHER_LINE % ("a%2Fb", "demo")])

    def test_none_undeclared(self):
        r, _ctx = run({LIST: [packages("web")]}, components=None, mode=None, declared="web",
                      list="yes")
        self.assertEqual(out(r)["undeclaredPackages"], [])
        self.assertEqual(r.lines, [skill.ALL_DECLARED % "demo"])

    def test_declared_empty_is_allowed(self):
        r, _ctx = run({LIST: [packages("web")]}, components="", mode=None, declared="",
                      list="yes")
        self.assertEqual(out(r)["undeclaredPackages"], ["web"])

    def test_the_repository_absent(self):
        r, _ctx = run({LIST: [err('NOT_FOUND: Requested entity was not found.')]},
                      components=None, mode=None, declared="web", list="yes")
        self.assertEqual((r.status, out(r)["undeclaredPackages"]), ("unchanged", []))


class TestTheArguments(unittest.TestCase):
    def test_refused_before_any_command(self):
        for over in ({"components": "web", "declared": "web"},
                     {"components": None}, {"components": "Bad"}, {"components": "a,a"},
                     {"list": "yes"}, {"list": "no"}, {"list": "yes", "components": None,
                                                       "mode": "apply"},
                     {"projectId": "aleogr-dev-other-ab12"}, {"region": "us"},
                     {"other": "x"}, {"mode": "go"}, {"declared": "Bad"}):
            with self.subTest(over=over):
                r, ctx = run({LIST: [packages("old")]}, **over)
                self.assertEqual((r.status, ctx.ran), ("failed", []))


if __name__ == "__main__":
    unittest.main()

"""The fake CLI of the scenarios (tests/bin/fake-cli): its answers by a response file's
name, found with no helper program, and the real wait of a scenario's `wait` file."""
import os
import shutil
import subprocess
import tempfile
import time
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
BIN = os.path.join(os.path.dirname(HERE), "bin")


class FakeCase(unittest.TestCase):
    def setUp(self):
        self.top = tempfile.mkdtemp()
        self.responses = os.path.join(self.top, "responses")
        self.folder = os.path.join(self.top, "cwd")
        self.stubs = os.path.join(self.top, "stubs")
        for d in (self.responses, self.folder, self.stubs):
            os.makedirs(d)
        self.log = os.path.join(self.top, "calls.log")
        # A helper program the fake must not start: it leaves a mark and fails.
        self.mark = os.path.join(self.top, "helper-ran")
        for name in ("basename",):
            path = os.path.join(self.stubs, name)
            with open(path, "w") as f:
                f.write("#!/bin/sh\necho %s >> '%s'\nexit 1\n" % (name, self.mark))
            os.chmod(path, 0o755)

    def tearDown(self):
        shutil.rmtree(self.top)

    def response(self, name, text):
        with open(os.path.join(self.responses, name), "w") as f:
            f.write(text)

    def call(self, tool, *args, **env):
        e = dict(os.environ, FAKE_LOG=self.log, FAKE_RESPONSES=self.responses,
                 PATH=self.stubs + os.pathsep + BIN + os.pathsep + os.environ["PATH"])
        for k in ("FAKE_AFTER", "FAKE_FOLDER", "FAKE_WAIT_KEY", "FAKE_WAIT_SECONDS",
                  "FAKE_STDIN"):
            e.pop(k, None)
        e.update(env)
        p = subprocess.run([os.path.join(BIN, tool)] + list(args), cwd=self.folder,
                           stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                           stderr=subprocess.PIPE, env=e)
        return p.returncode, p.stdout.decode(), p.stderr.decode()

    def logged(self):
        with open(self.log) as f:
            return f.read().splitlines()


class TestAnswers(FakeCase):
    def test_every_kind_of_answer_with_no_helper_program(self):
        self.response("projects_list.txt", "short\n")
        self.response("projects_list_--format=json.txt", "long\n")
        self.response("projects_describe_demo-%_--format=json.txt", "made up\n")
        self.response("gh_api_repos_example-org_demo.1.txt", "first\n")
        self.response("gh_api_repos_example-org_demo.2.txt.exit1", "second\n")
        self.response("run_services_describe.txt", "before\n")
        self.response("run_services_describe+after+run_deploy.txt", "after\n")
        self.response("secrets_versions_access.txt.exit1", "NOT_FOUND\n")
        self.response("gh_--version.txt.exit127", "no gh\n")
        self.response("echo.txt", "last: {{log:^projects [a-z]+}}\n")
        self.response("default.txt", "default\n")
        after = os.path.join(self.top, "after")
        os.makedirs(os.path.join(after, "git_pu%", "notes"))
        with open(os.path.join(after, "git_pu%", "notes", "a.txt"), "w") as f:
            f.write("new\n")
        steps = [
            (("gcloud", "projects", "list"), (0, "short\n", "")),
            (("gcloud", "projects", "list", "--format=json"), (0, "long\n", "")),
            (("gcloud", "projects", "describe", "demo-x7k2", "--format=json"),
             (0, "made up\n", "")),
            (("gcloud", "projects", "describe", "demo-", "--format=json"),
             (0, "default\n", "")),
            (("gh", "api", "repos/example-org/demo"), (0, "first\n", "")),
            (("gh", "api", "repos/example-org/demo"), (1, "second\n", "")),
            (("gh", "api", "repos/example-org/demo"), (1, "second\n", "")),
            (("gcloud", "run", "services", "describe", "web"), (0, "before\n", "")),
            (("gcloud", "run", "deploy", "web"), (0, "default\n", "")),
            (("gcloud", "run", "services", "describe", "web"), (0, "after\n", "")),
            (("gcloud", "secrets", "versions", "access", "latest"), (1, "", "NOT_FOUND\n")),
            (("gh", "--version"), (127, "no gh\n", "")),
            (("gcloud", "echo"), (0, "last: projects describe\n", "")),
            (("git", "pull", "--ff-only"), (0, "default\n", "")),
        ]
        for argv, want in steps:
            with self.subTest(argv=argv):
                self.assertEqual(self.call(*argv, FAKE_AFTER=after,
                                           FAKE_FOLDER=self.folder), want)
        with open(os.path.join(self.folder, "notes", "a.txt")) as f:
            self.assertEqual(f.read(), "new\n")
        self.assertEqual(self.logged()[:2] + self.logged()[-1:], [
            "projects list", "projects list --format=json", "git pull --ff-only"])
        self.assertFalse(os.path.exists(self.mark), "the fake started a helper program")

    def test_a_first_call_with_no_log_yet(self):
        self.response("run_services_describe+after+run_deploy.txt", "after\n")
        self.response("run_services_describe.txt", "before\n")
        self.assertEqual(self.call("gcloud", "run", "services", "describe", "web"),
                         (0, "before\n", ""))


class TestTheRealWait(FakeCase):
    def test_a_matching_call_really_waits_and_no_other_does(self):
        self.response("default.txt", "ok\n")
        began = time.monotonic()
        got = self.call("gh", "--version", FAKE_WAIT_KEY="gh_--ver%", FAKE_WAIT_SECONDS="0.4")
        self.assertGreaterEqual(time.monotonic() - began, 0.4)
        self.assertEqual(got, (0, "ok\n", ""))
        # The wait is the real sleep, never the fake one of tests/bin (which logs).
        self.assertEqual(self.logged(), ["gh --version"])
        # Another call, and a call with only one of the two set, do not wait: a wait
        # of an hour would hold the test.
        for argv, env in ((("gh", "auth", "status"),
                           {"FAKE_WAIT_KEY": "gh_--version", "FAKE_WAIT_SECONDS": "3600"}),
                          (("gh", "--version"), {"FAKE_WAIT_SECONDS": "3600"})):
            with self.subTest(argv=argv):
                self.assertEqual(self.call(*argv, **env), (0, "ok\n", ""))


class TestTheScenarios(unittest.TestCase):
    def test_every_scenario_with_a_step_limit_has_a_wait(self):
        # A step limit is real time: without a real wait on the call that opens every
        # plan, the scenario passes only while the fakes are slow.
        scenarios = os.path.join(os.path.dirname(HERE), "scenarios")
        limited = sorted(n for n in os.listdir(scenarios)
                         if os.path.exists(os.path.join(scenarios, n, "step-limit")))
        self.assertTrue(limited)
        self.assertEqual([n for n in limited
                          if not os.path.exists(os.path.join(scenarios, n, "wait"))], [])


if __name__ == "__main__":
    unittest.main()

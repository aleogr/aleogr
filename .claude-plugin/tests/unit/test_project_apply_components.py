"""Unit tests of project-apply, stage 6.1b: confirmRemove of components, the close at once
of the tooling's services no longer declared and of a public component the folder took
out, the removal of a component (its addresses first), the generated files a proposal
removes, and the faults 1 and 3 of the 6.1a run.

The fakes are test_project_apply's: fake plans (with a real Declaration) and canned
results of the skills invoked. No command and no provider runs.
"""

import contextlib
import copy
import io
import os
import shutil
import sys
import tempfile
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from test_project_apply import (  # noqa: E402
    DECL, PID, PP, ROWS, SHARED, SHARED_OK, FakePlan, Harness, names, res, rows, skill)
from test_project_apply import (  # noqa: E402
    OLD, REMOVAL_VALUES, mappings_removed, records_removed)

PR = res("created", pullRequest={"number": 7, "url": "https://x/pull/7"})
CLOSED_OLD = res("updated", closeOnly=True, closed=["old"], toClose=[], missing=[],
                 services=[{"component": "old", "exists": True, "open": False}])
NOTHING_CLOSED = res("unchanged", closeOnly=True, closed=[], toClose=[], missing=[],
                     services=[{"component": "old", "exists": True, "open": False}])
CI = "demo-ci@%s.iam.gserviceaccount.com" % PID


def undeclared_plan(**outputs):
    """A plan of a merged declaration that finds the tooling's service demo-old, no
    longer declared, open: an action of its own."""
    o = dict(closesUndeclared=["old"])
    o.update(outputs)
    return FakePlan(rows=ROWS + [("services no longer declared", "open: demo-old",
                                  "close")], **o)


def deploy_removed(*entries):
    """gcp_deploy-remove mode=apply: (component, service, account[, state])."""
    comps = []
    for e in entries:
        c, service, account = e[:3]
        state = e[3] if len(e) > 3 else ("removed" if "removed" in (service, account)
                                         else "unchanged")
        x = {"component": c, "service": service, "account": account, "state": state}
        if account == "kept-database":
            x["note"] = PP.KEPT_DATABASE_LINE % c
        comps.append(x)
    words = [x["state"] for x in comps]
    status = ("failed" if "failed" in words else "blocked" if "blocked" in words
              else "removed" if "removed" in words else "unchanged")
    return res(status, components=comps,
               removed=[x["component"] for x in comps if x["state"] == "removed"],
               blocked=[x["component"] for x in comps if x["state"] == "blocked"],
               failed=[x["component"] for x in comps if x["state"] == "failed"],
               removable=[])


def cplan(components=("old",), hosts=(), mapped=None, copy_names=("web",), rows_=None,
          **outputs):
    """A plan that removes `components` and `hosts`: the row, `removes` (components
    first) and each host's entry. `mapped`: {host: service} of the mappings read
    (step 13c); `copy_names`: the components of the repository's copy."""
    removing = sorted(components) + sorted(hosts)
    p = FakePlan(rows=list(rows_ or ROWS) + [("removals", "no longer declared", "remove")],
                 notDeclared=[{"host": h, "mapping": True, "record": "CNAME",
                               "removal": "removable"} for h in sorted(hosts)], **outputs)
    p.outputs["removes"] = removing
    p.reads.values.update(REMOVAL_VALUES)
    if mapped is None:
        mapped = dict((h, "demo-old") for h in hosts)
    p.reads.listed = res(mappings=[{"host": h, "service": s} for h, s in mapped.items()])
    p.reads.repository_components = [{"name": n} for n in copy_names]
    return p


def component_answers(deploy=None, **over):
    a = {"gcp_environment-describe": SHARED_OK,
         "cloudflare_record-remove": records_removed({OLD: "removed"}),
         "gcp_address-remove": mappings_removed({OLD: "removed"}),
         "gcp_deploy-remove": deploy or deploy_removed(("old", "removed", "removed"))}
    a.update(over)
    return a


class TestConfirmRemoveOfComponents(unittest.TestCase):
    def test_it_must_name_the_components_and_the_hosts_exactly(self):
        p = cplan(hosts=(OLD,))
        for given in ("old", OLD, "old,web,%s" % OLD, "web,%s" % OLD):
            h = Harness([p], component_answers(), args={"confirmRemove": given}).run()
            self.assertEqual(h.calls, [], given)  # nothing read, nothing removed
            self.assertEqual(h.block["status"], "failed")
            self.assertIn(skill.CONFIRM_REMOVE_NOT_EXACT % (
                ",".join(skill.remove_argument(given)), "old, %s" % OLD), h.lines)
            self.assertEqual(h.block["pending"][0]["how"],
                             "/aleogr:project-apply confirmRemove=old,%s" % OLD)

    def test_a_wrong_confirmation_fails_after_the_close_at_once(self):
        # The close at once runs before every other stop (it can only close); a
        # confirmRemove that is not the plan's then ends the run before any removal and
        # any other write, and says that nothing else was changed.
        p = cplan(closesUndeclared=["gone"])
        closed = res("updated", closeOnly=True, closed=["gone"], toClose=[], missing=[],
                     services=[{"component": "gone", "exists": True, "open": False}])
        h = Harness([p], component_answers(**{"gcp_deploy-setup": closed}),
                    args={"confirmRemove": "web"}).run()
        self.assertEqual([c[0] for c in h.calls], ["gcp_deploy-setup"])
        self.assertEqual(h.calls[0][1]["closeOnly"], "yes")
        # A run that closed something ends `updated`, as after any close at once.
        self.assertEqual(h.block["status"], "updated")
        self.assertIn((skill.CONFIRM_REMOVE_NOT_EXACT % ("web", "old")).replace(
            ": nothing was changed.", ": nothing else was changed."), h.lines)

    def test_the_command_the_plan_needs_names_components_first(self):
        p = cplan(hosts=(OLD,))
        h = Harness([p], {}, args={}).run()
        self.assertEqual(h.block["pending"], [skill.item(
            "confirm remove old, %s" % OLD, "/aleogr:project-apply confirmRemove=old,%s"
            % OLD)])


class TestCloseOfTheUndeclared(unittest.TestCase):
    def test_any_confirmation_closes_exactly_those_components_without_public(self):
        for args in ({"confirm": "yes"}, {"confirmVisibility": "public"},
                     {"confirmPublic": "web"}):
            h = Harness([undeclared_plan(), FakePlan()],
                        {"gcp_deploy-setup": CLOSED_OLD}, args=args).run()
            self.assertEqual(h.calls[0], ("gcp_deploy-setup", {
                "projectId": PID, "project": "demo", "environment": "dev",
                "region": "us-central1", "components": "old", "closeOnly": "yes",
                "mode": "apply"}, False), args)
            self.assertNotIn("public", h.calls[0][1])
            self.assertIn("The service demo-old was no longer declared and was open: it "
                          "was closed at once.", h.lines)
            self.assertIn("gcp_deploy-setup closeOnly=yes: updated", h.lines)
            self.assertEqual(h.carry["undeclaredClosed"], ["old"])

    def test_without_a_confirmation_nothing_is_closed(self):
        h = Harness([undeclared_plan()], {"gcp_deploy-setup": CLOSED_OLD}, args={}).run()
        self.assertEqual(h.calls, [])
        self.assertEqual(h.block["status"], "pending")

    def test_a_declared_component_is_never_in_the_call(self):
        # Even if a plan named one: web is declared (and public or not, it is not read).
        h = Harness([undeclared_plan(closesUndeclared=["old", "web"]), FakePlan()],
                    {"gcp_deploy-setup": CLOSED_OLD}).run()
        self.assertEqual(h.calls[0][1]["components"], "old")
        h = Harness([undeclared_plan(closesUndeclared=["web"]), FakePlan()],
                    {"gcp_deploy-setup": CLOSED_OLD}).run()
        self.assertEqual(h.called("gcp_deploy-setup"), [])

    def test_a_pass_that_does_not_end_well_stops_the_run(self):
        left = res("failed", answer=["The service demo-old could not be closed: it is "
                                     "still open."], closed=[], toClose=["old"])
        h = Harness([undeclared_plan()], {"gcp_deploy-setup": left}).run()
        self.assertEqual(names(h), ["gcp_deploy-setup"])
        self.assertEqual(h.block["status"], "failed")
        self.assertIn(skill.UNDECLARED_NOT_CLOSED % "demo-old", h.lines)
        self.assertEqual(h.block["pending"], [skill.item("close", skill.CONFIRM_HOW)])

    def test_a_later_command_does_not_close_again_and_still_says_it(self):
        carry = skill.new_carry()
        carry.update(undeclaredDone=True, undeclaredClosed=["old"], changed=True,
                     cloudChanged=True, made=["gcp_deploy-setup closeOnly=yes: updated"])
        h = Harness([undeclared_plan(), FakePlan()], {"gcp_deploy-setup": CLOSED_OLD},
                    carry=carry).run()
        self.assertEqual(h.called("gcp_deploy-setup"), [])
        self.assertIn("The service demo-old was no longer declared and was open: it was "
                      "closed at once.", h.lines)

    def test_the_carry_holds_it(self):
        c = skill.new_carry()
        c.update(undeclaredDone=True, undeclaredClosed=["old"])
        self.assertIsNotNone(skill._valid_carry(c))
        for key, v in (("undeclaredDone", "yes"), ("undeclaredClosed", ["Old"]),
                       ("undeclaredClosed", ["old", "old"])):
            bad = dict(c)
            bad[key] = v
            self.assertIsNone(skill._valid_carry(bad), (key, v))


class TestCloseOfAComponentTakenOut(unittest.TestCase):
    """A component the repository's copy declares public and the folder no longer has
    is in `closes` (task 2): the close at once passes it among the components, never in
    `public`."""

    def test_close_args_add_it_and_never_open_it(self):
        d = PP.Declaration(dict(DECL, components=[
            {"name": "api", "stack": "go", "path": "api", "version": "1.27",
             "public": True}]))
        a = skill.close_args(d, "dev", PID, keep={"api", "web"}, taken_out=["web"])
        self.assertEqual((a["components"], a["public"]), ("api,web", "api"))
        a = skill.close_args(d, "dev", PID, keep=set(), taken_out=["web", "api"])
        self.assertEqual((a["components"], a["public"]), ("api,web", ""))

    def test_the_run_closes_it_before_the_proposal(self):
        d = dict(DECL, components=[{"name": "api", "stack": "go", "path": "api",
                                    "version": "1.27"}])
        p = FakePlan(rows=rows(declaration=("changed here", "propose"),
                               services=("not checked until the change is merged", "none")),
                     decl=d, closes=["web"], repositoryPublic=["web"],
                     changed=[".aleogr/project.json"])
        closed = res("updated", closeOnly=True, closed=["web"], toClose=[], missing=[],
                     services=[{"component": "web", "exists": True, "open": False}])
        h = Harness([p], {"gcp_environment-describe": res(exists=True, projectId=PID),
                          "gcp_deploy-setup": closed,
                          "github_pull-request-open": PR}).run()
        a = h.called("gcp_deploy-setup")[0][1]
        self.assertEqual((a["components"], a["public"]), ("api,web", ""))
        self.assertIn(skill.CLOSED_AT_ONCE % "the service of web", h.lines)
        self.assertEqual(names(h)[-1], "github_pull-request-open")


class TestRemovalOfComponents(unittest.TestCase):
    def run_(self, plan, answers=None, args=None, **kw):
        return Harness([plan, FakePlan()], component_answers() if answers is None
                       else answers, args=args or {"confirmRemove": "old,%s" % OLD},
                       **kw).run()

    def test_its_hosts_first_then_its_service_and_its_account(self):
        h = self.run_(cplan(hosts=(OLD,)))
        self.assertEqual(names(h), ["gcp_environment-describe", "cloudflare_record-remove",
                                    "gcp_address-remove", "gcp_deploy-remove"])
        self.assertEqual(h.calls[3], ("gcp_deploy-remove", {
            "projectId": PID, "project": "demo", "region": "us-central1",
            "components": "old", "ciAccount": CI, "sharedProjectId": SHARED,
            "mode": "apply"}, False))
        self.assertEqual(h.lines[:3], ["cloudflare_record-remove: removed",
                                       "gcp_address-remove: removed",
                                       "gcp_deploy-remove: removed"])
        self.assertIn("The component old was removed: the service demo-old and its "
                      "account.", h.lines)
        self.assertIn("This run removed the address %s." % OLD, h.lines)
        self.assertEqual(h.block["status"], "updated")
        self.assertEqual(h.block["pending"], [])
        self.assertEqual(h.carry["componentsRemoved"], [
            {"component": "old", "service": "removed", "account": "removed"}])
        self.assertNotIn(SHARED, " ".join(h.lines) + str(h.block))

    def test_a_component_with_no_host_goes_alone(self):
        h = self.run_(cplan(), args={"confirmRemove": "old"})
        self.assertEqual(names(h), ["gcp_environment-describe", "gcp_deploy-remove"])

    def test_a_host_not_gone_holds_its_component_and_no_other(self):
        other = "demo-other-dev.aleogr.dev"
        p = cplan(components=("old", "two"), hosts=(OLD, other),
                  mapped={OLD: "demo-old", other: "demo-two"})
        answers = component_answers(
            record=None, deploy=deploy_removed(("two", "removed", "removed")))
        answers["cloudflare_record-remove"] = records_removed({OLD: "failed",
                                                               other: "removed"})
        answers["gcp_address-remove"] = mappings_removed({other: "removed"})
        h = self.run_(p, answers, args={"confirmRemove": "old,two,%s,%s" % (other, OLD)})
        self.assertEqual([c[1]["components"] for c in h.called("gcp_deploy-remove")],
                         ["two"])
        self.assertIn(skill.COMPONENT_HELD % "old", h.lines)
        self.assertIn(skill.item("removal: old", skill.COMPONENT_HOW % "old"),
                      h.block["pending"])
        self.assertEqual(h.block["status"], "updated")

    def test_hosts_not_read_hold_the_component(self):
        p = cplan(hosts=(OLD,))
        p.reads.listed = None
        h = self.run_(p)
        self.assertEqual(h.called("gcp_deploy-remove"), [])
        self.assertIn(skill.COMPONENT_HELD % "old", h.lines)

    def test_a_component_either_declaration_still_has_is_never_removed(self):
        # The plan's rule, kept by the run: in the folder (web) or in the copy (old).
        for p, given in ((cplan(components=("web",)), "web"),
                         (cplan(copy_names=("web", "old")), "old")):
            h = self.run_(p, args={"confirmRemove": given})
            self.assertEqual(h.called("gcp_deploy-remove"), [], given)
        # A copy that was not read holds every component.
        p = cplan()
        p.reads.repository_components = None
        h = self.run_(p, args={"confirmRemove": "old"})
        self.assertEqual(h.called("gcp_deploy-remove"), [])

    def test_the_guard_refuses_what_is_not_to_remove(self):
        from test_project_apply import FakeCtx
        a = skill.Apply({"confirmRemove": "old"}, FakeCtx(), skill.new_carry())
        a.source = cplan()
        with self.assertRaises(AssertionError):
            a.only_removable_components(["old"], ["web"])
        with self.assertRaises(AssertionError):
            a.only_removable_components(["old", "two"], ["two"])
        a.only_removable_components(["old"], ["old"])

    def test_five_components_a_call(self):
        comps = ["c%d" % i for i in range(7)]
        p = cplan(components=comps)
        deploy = [deploy_removed(*[(c, "removed", "removed") for c in comps[:5]]),
                  deploy_removed(*[(c, "removed", "removed") for c in comps[5:]])]
        h = self.run_(p, component_answers(deploy=None, **{"gcp_deploy-remove": deploy}),
                      args={"confirmRemove": ",".join(comps)})
        self.assertEqual([c[1]["components"] for c in h.called("gcp_deploy-remove")],
                         [",".join(comps[:5]), ",".join(comps[5:])])
        self.assertEqual(h.lines.count("gcp_deploy-remove: removed"), 1)

    def test_a_database_components_account_stays_said_once(self):
        h = self.run_(cplan(), component_answers(
            deploy=deploy_removed(("old", "removed", "kept-database"))),
            args={"confirmRemove": "old"})
        self.assertIn("The component old was removed: the service demo-old.", h.lines)
        # Stage 6.1c-1: the account waits for its database user (6.1b's sentence of
        # what stayed for part 6.1c is gone).
        self.assertEqual(h.lines.count(PP.ACCOUNT_WAITS_LINE % "old"), 1)
        self.assertEqual(h.block["status"], "updated")

    def test_a_blocked_or_failed_component_says_why_and_holds_no_other(self):
        blocked = res("blocked", answer=[
            "The service demo-old is not closed: it is removed only once it is behind the "
            "login."], components=[
                {"component": "old", "service": "blocked", "account": None,
                 "state": "blocked", "reason": "not-closed"},
                {"component": "two", "service": "removed", "account": "removed",
                 "state": "removed"}])
        h = self.run_(cplan(components=("old", "two")), component_answers(deploy=blocked),
                      args={"confirmRemove": "old,two"})
        self.assertIn("The service demo-old is not closed: it is removed only once it is "
                      "behind the login.", h.lines)
        self.assertIn("The component two was removed: the service demo-two and its "
                      "account.", h.lines)
        self.assertIn(skill.item("removal: old", skill.COMPONENT_HOW % "old"),
                      h.block["pending"])
        self.assertEqual(h.block["status"], "updated")
        failed = res("failed", answer=["The service demo-old could not be read in x."],
                     components=[{"component": "old", "service": None, "account": None,
                                  "state": "failed"}])
        h = self.run_(cplan(), component_answers(deploy=failed),
                      args={"confirmRemove": "old"})
        self.assertEqual(h.block["status"], "failed")
        self.assertIn("The service demo-old could not be read in x.", h.lines)

    def test_an_account_left_once_its_service_is_gone_needs_attention(self):
        # No plan reads that account again (a plan reaches an account only through its
        # service): the item says so, never "run project-plan".
        left = ("The service of old is gone, so no plan reads its account again: the "
                "account demo-old of %s was not removed and needs attention. Remove it, "
                "or leave it: it costs nothing." % PID)
        deploy = res("failed", answer=["Removed the service demo-old.", "The account of "
                                       "old could not be removed, and it is still there.",
                                       left],
                     components=[{"component": "old", "service": "removed",
                                  "account": "failed", "state": "failed"}])
        h = self.run_(cplan(), component_answers(deploy=deploy),
                      args={"confirmRemove": "old"})
        how = skill.COMPONENT_ACCOUNT_HOW % ("demo-old", PID, PID)
        self.assertEqual(h.block["pending"], [skill.item("removal: old", how)])
        self.assertEqual(how, "the account demo-old of %s was not removed: remove it in "
                         "the Service accounts page of IAM of %s, or leave it (it costs "
                         "nothing)" % (PID, PID))
        self.assertIn(left, h.lines)
        self.assertNotIn("project-plan", str(h.block["pending"]))

    def test_no_shared_project_removes_nothing(self):
        h = self.run_(cplan(), component_answers(**{
            "gcp_environment-describe": res(exists=False)}), args={"confirmRemove": "old"})
        self.assertEqual(names(h), ["gcp_environment-describe"])
        self.assertIn(skill.REMOVE_SHARED_NOT_READY, h.lines)

    def test_a_later_command_says_what_an_earlier_one_removed(self):
        carry = skill.new_carry()
        carry.update(componentsRemoved=[{"component": "old", "service": "removed",
                                         "account": "kept"}], changed=True,
                     made=["gcp_deploy-remove: removed"], removeConfirmed=["old"])
        h = Harness([FakePlan()], {}, args={"confirmRemove": "old"}, carry=carry).run()
        self.assertIn("The component old was removed: the service demo-old.", h.lines)
        self.assertIn(PP.KEPT_LINE % "old", h.lines)

    def test_the_carry_holds_what_was_removed(self):
        c = skill.new_carry()
        c.update(removeConfirmed=["old", OLD], componentsRemoved=[
            {"component": "old", "service": "removed", "account": "kept-database"}])
        self.assertIsNotNone(skill._valid_carry(c))
        for key, v in (("removeConfirmed", [OLD, "old"]),
                       ("removeConfirmed", ["old", "old"]),
                       ("componentsRemoved", [{"component": "old", "service": "removed"}]),
                       ("componentsRemoved", [{"component": "old", "service": "blocked",
                                               "account": None}]),
                       ("componentsRemoved", [{"component": "Old", "service": "removed",
                                               "account": None}])):
            bad = dict(c)
            bad[key] = v
            self.assertIsNone(skill._valid_carry(bad), (key, v))
        self.assertTrue(skill.valid_line("gcp_deploy-remove: removed"))


class TestRemovalWaiting(unittest.TestCase):
    """Fault 1 of the 6.1a run: a confirmed run whose plan removes something and that has
    no confirmRemove removes nothing and ends `pending`, whatever else it made, with the
    sentence and the exact command, after the lines of what it made."""

    WAITING = "Nothing was removed: removing the component old waits for its confirmation."
    ITEM = skill.item("confirm remove old", "/aleogr:project-apply confirmRemove=old")

    def check(self, h, first_line):
        self.assertEqual(h.block["status"], "pending")
        self.assertIn(self.WAITING, h.lines)
        self.assertIn(self.ITEM, h.block["pending"])
        self.assertEqual(h.lines[0], first_line)
        self.assertLess(h.lines.index(first_line), h.lines.index(self.WAITING))
        self.assertEqual(h.called("gcp_deploy-remove"), [])

    def test_after_a_deploy_made(self):
        first = cplan(rows_=rows(ci_secrets=("missing: GCP_IMAGE_PATH", "set")))
        h = Harness([first, cplan()], {"github_variables-set": res("updated")}).run()
        self.check(h, "github_variables-set: updated")

    def test_after_a_close_at_once(self):
        p = cplan(closesUndeclared=["gone"])
        h = Harness([p, cplan()], {"gcp_deploy-setup": res(
            "updated", closeOnly=True, closed=["gone"], toClose=[], missing=[],
            services=[])}).run()
        self.check(h, "gcp_deploy-setup closeOnly=yes: updated")

    def test_after_the_folder_was_updated(self):
        before = cplan(rows_=rows(declaration=("behind", "update")))
        h = Harness([before, cplan(), cplan()],
                    {"github_checkout-setup": res("updated")}).run()
        self.check(h, "github_checkout-setup: updated")

    def test_with_two_things_waiting(self):
        h = Harness([cplan(hosts=(OLD,))], {}).run()
        self.assertEqual(h.block["status"], "pending")
        self.assertIn("Nothing was removed: removing the component old and the address %s "
                      "waits for its confirmation." % OLD, h.lines)
        self.assertEqual(h.calls, [])


# Stage 6.1c-1: the proposal's sentence of the database no component uses any more, said
# after its component's (6.1b's sentence of what stayed for part 6.1c is gone).
DATABASE_LINE = PP.DATABASE_FOLDER_LINE % "demo_dev"


class TestTheFilesOfAComponentTakenOut(unittest.TestCase):
    def proposed(self, go, decl_components=None, **outputs):
        d = dict(DECL, components=decl_components or [
            {"name": "api", "stack": "go", "path": "api", "version": "1.27"}])
        o = dict(changed=[".aleogr/project.json"], componentsRemoved=[
            {"name": "web", "path": "web", "version": "1.27", "database": True}])
        o.update(outputs)
        p = FakePlan(rows=rows(declaration=("changed here", "propose"),
                               services=("not checked until the change is merged", "none")),
                     decl=d, **o)
        original = PP.folder_removes_lines
        PP.folder_removes_lines = lambda r: [
            "Applying this after the merge removes the component web: its service, under "
            "confirmRemove.", DATABASE_LINE]
        try:
            return Harness([p], {"go_setup": go, "github_pull-request-open": PR}).run()
        finally:
            PP.folder_removes_lines = original

    def test_go_setup_removes_them_and_the_pull_request_proposes_the_deletion(self):
        go = res("removed", component="web", path="web", removed=[
            "web/go.mod", "web/main.go", "web/main_test.go"], stays=True, toRemove=[])
        h = self.proposed(go)
        self.assertEqual(h.called("go_setup")[0][1], {
            "component": "web", "path": "web", "version": "1.27", "remove": "yes",
            "mode": "apply"})
        a = h.called("github_pull-request-open")[0][1]
        self.assertTrue(a["paths"].endswith(",web/go.mod,web/main.go,web/main_test.go"))
        self.assertEqual(a["title"], "Remove the component web")
        self.assertEqual(a["note"], "Applying this after the merge removes the component "
                         "web: its service, under confirmRemove. " + DATABASE_LINE)
        self.assertIn("go_setup component=web: removed", h.lines)
        self.assertIn("The folder web stays and is no longer built or deployed: it is the "
                      "owner's to remove.", h.lines)
        self.assertIn(DATABASE_LINE, h.lines)
        self.assertEqual(h.block["status"], "updated")

    def test_a_path_outside_the_folder_is_never_named(self):
        go = res("removed", removed=["web/main.go", "other/main.go", "web"], stays=False)
        h = self.proposed(go)
        a = h.called("github_pull-request-open")[0][1]
        self.assertIn("web/main.go", a["paths"].split(","))
        self.assertNotIn("other/main.go", a["paths"].split(","))
        self.assertNotIn("web", a["paths"].split(","))

    def test_a_removal_that_fails_stops_the_proposal(self):
        go = res("failed", answer=["web/main.go could not be removed; nothing was "
                                   "removed."], removed=[], stays=True)
        h = self.proposed(go)
        self.assertEqual(h.called("github_pull-request-open"), [])
        self.assertEqual(h.block["status"], "failed")
        self.assertIn("web/main.go could not be removed; nothing was removed.", h.lines)

    def test_a_component_the_folder_still_declares_is_not_touched(self):
        go = res("removed", removed=["api/main.go"], stays=False)
        h = self.proposed(go, componentsRemoved=[
            {"name": "api", "path": "api", "version": "1.27", "database": False}])
        self.assertEqual(h.called("go_setup"), [])

    def test_a_component_renamed_in_place_keeps_its_folder(self):
        # old, at the path api, taken out; api, still declared, at the same path (or
        # inside it, or holding it): the folder stays, nothing of it is removed, and
        # the proposal still says what applying it removes.
        go = res("removed", removed=["api/go.mod", "api/Dockerfile"], stays=True)
        for path in ("api", "api/old", "x", "ap"):
            entry = {"name": "old", "path": path if path != "x" else "api",
                     "version": "1.27", "database": False}
            if path == "x":
                entry["files"] = False  # the plan says so
            h = self.proposed(go, componentsRemoved=[entry])
            if path == "ap":
                # Only a prefix of the name, not of the path: removed as any other.
                self.assertEqual(len(h.called("go_setup")), 1)
                continue
            self.assertEqual(h.called("go_setup"), [], path)
            a = h.called("github_pull-request-open")[0][1]
            self.assertNotIn("go_setup component=old: removed", h.lines)
            self.assertFalse(any(l.startswith("The folder ") for l in h.lines))
            self.assertEqual(a["title"], "Remove the component old")
        # A declared component inside the path of the one taken out: kept too.
        h = self.proposed(go, decl_components=[{"name": "api", "stack": "go",
                                                "path": "svc/api", "version": "1.27"}],
                          componentsRemoved=[{"name": "old", "path": "svc",
                                              "version": "1.27", "database": False}])
        self.assertEqual(h.called("go_setup"), [])


class TestSettingsNextSession(unittest.TestCase):
    """Fault 3 of the 6.1a run: the settings file holds from the next session."""

    def setUp(self):
        self.old = os.getcwd()
        self.dir = tempfile.mkdtemp()
        os.chdir(self.dir)

    def tearDown(self):
        os.chdir(self.old)
        shutil.rmtree(self.dir)

    def test_the_run_that_writes_it_says_so(self):
        priv = dict(DECL, components=[], environments={})
        p = FakePlan(rows=ROWS[:3] + [("declaration", "changed here", "propose")]
                     + ROWS[4:7], decl=priv, settingsFile="missing")
        with contextlib.redirect_stderr(io.StringIO()):
            h = Harness([p, FakePlan(rows=ROWS[:7], decl=priv)],
                        {"github_pull-request-open": PR}).run()
        self.assertIn(skill.SETTINGS_WRITTEN, h.lines)
        self.assertIn(skill.SETTINGS_NEXT_SESSION, h.lines)
        self.assertEqual(skill.SETTINGS_NEXT_SESSION, "The prompt suggestions are off from "
                         "the next session of Claude Code in this folder.")

    def test_the_run_that_brings_it_after_the_merge_says_so(self):
        before = FakePlan(rows=rows(declaration=("behind", "update")),
                          settingsFile="missing")
        h = Harness([before, FakePlan(), FakePlan()],
                    {"github_checkout-setup": res("updated")}).run()
        self.assertIn(skill.SETTINGS_NEXT_SESSION, h.lines)
        # Not when the folder already had it, nor when the update did not bring it.
        h = Harness([FakePlan(rows=rows(declaration=("behind", "update"))), FakePlan(),
                     FakePlan()], {"github_checkout-setup": res("updated")}).run()
        self.assertNotIn(skill.SETTINGS_NEXT_SESSION, h.lines)
        h = Harness([before, FakePlan(settingsFile="missing"), FakePlan()],
                    {"github_checkout-setup": res("updated")}).run()
        self.assertNotIn(skill.SETTINGS_NEXT_SESSION, h.lines)


if __name__ == "__main__":
    unittest.main()

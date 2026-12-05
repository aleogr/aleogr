"""Unit tests of project-apply, stage 6.1c-1: confirmRemove of a database, and the removal
of what a component that used the database leaves (its roles, its database user, its
account, its images), of a declared component's database access and of the database, in
the design's order: the services, the roles, the start of a stopped instance (its night
stop read first), the database (its copy read back first), the users, the accounts whose
user this run read gone, the images. Every gated call is shown not made, and each hold.

The fakes are test_project_apply's: fake plans (with a real Declaration) and canned
results of the skills invoked. No command and no provider runs.
"""

import copy
import os
import sys
import unittest

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from helpers import load_skill  # noqa: E402
from test_project_apply import (  # noqa: E402
    DECL, PID, PP, ROWS, SHARED, SHARED_OK, FakeCtx, FakePlan, Harness, names, res, skill)
from test_project_apply import OLD, REMOVAL_VALUES, mappings_removed, records_removed  # noqa: E402

DB = "demo_dev"
COPY = "demo_dev/20261204T120000Z.sql.gz"
UNTIL = "2027-01-03"
CI = "demo-ci@%s.iam.gserviceaccount.com" % PID
# The declaration after the merge: web no longer declares the database (and no component
# does), old was taken out.
NODB = dict(DECL, components=[{"name": "web", "stack": "go", "path": "web",
                               "version": "1.27"}])
WHOLE = ["service", "roles", "user", "account", "images"]


def dplan(pieces=None, database=DB, start=False, hosts=(), copy_db=(), decl=None,
          mapped=None):
    """A plan of the merged declaration NODB that removes `pieces` ({component:
    [pieces]}), the database and `hosts`: the row, `removes` and `removal`. `copy_db`:
    the components the repository's copy declares with the database."""
    pieces = {"old": list(WHOLE)} if pieces is None else pieces
    names_ = list(pieces) + ([database] if database else []) + list(hosts)
    p = FakePlan(rows=list(ROWS) + [("removals", "no longer declared", "remove")],
                 decl=decl or NODB,
                 notDeclared=[{"host": h, "mapping": True, "record": "CNAME",
                               "removal": "removable"} for h in sorted(hosts)],
                 repositoryDatabaseComponents=list(copy_db),
                 database=None)
    p.outputs["removes"] = skill.removal_order(names_)
    p.outputs["removal"] = {"pieces": copy.deepcopy(pieces), "database": database,
                            "start": start}
    p.reads.values.update(REMOVAL_VALUES)
    if mapped is None:
        mapped = dict((h, "demo-old") for h in hosts)
    p.reads.listed = res(mappings=[{"host": h, "service": s} for h, s in mapped.items()])
    p.reads.repository_components = [{"name": "web", "database": "web" in copy_db}]
    return p


def deploy(*entries):
    """gcp_deploy-remove mode=apply: (component, service, account[, state])."""
    comps = []
    for e in entries:
        c, service, account = e[:3]
        state = e[3] if len(e) > 3 else ("removed" if "removed" in (service, account)
                                         else "unchanged")
        comps.append({"component": c, "service": service, "account": account,
                      "state": state})
    words = [x["state"] for x in comps]
    status = ("failed" if "failed" in words else "blocked" if "blocked" in words
              else "removed" if "removed" in words else "unchanged")
    return res(status, components=comps)


def access(part, states, status=None, answer=(), instance="running"):
    """gcp-cloud-sql_access-remove: {component: state}."""
    words = list(states.values())
    if status is None:
        status = ("failed" if "failed" in words else "blocked" if set(words) & {
            "needs attention", "kept", "not-read"} else "removed" if "removed" in words
            else "would-remove" if "removable" in words else "unchanged")
    return res(status, answer=answer, part=part,
               instanceState=instance if part == "users" else None,
               read=instance == "running",
               components=[{"component": c, "state": s} for c, s in states.items()])


def database(status="removed", state="removed", copy_=COPY, until=UNTIL, answer=(),
             instance="running"):
    """gcp-cloud-sql_database-remove."""
    return res(status, answer=answer, database=DB, instanceState=instance, state=state,
               copies="as declared", copy=copy_, keptUntil=until)


WAIT_RUNNING = database("would-remove", state="removable", copy_=None, until=None)
WAIT_STARTING = database("unchanged", state="not-read", copy_=None, until=None,
                         instance="starting")


def images(states, status=None):
    words = list(states.values())
    if status is None:
        status = ("failed" if "failed" in words else "removed" if "removed" in words
                  else "unchanged")
    return res(status, components=[{"component": c, "state": s}
                                   for c, s in states.items()])


def answers(**over):
    a = {"gcp_environment-describe": SHARED_OK,
         "cloudflare_record-remove": records_removed({OLD: "removed"}),
         "gcp_address-remove": mappings_removed({OLD: "removed"}),
         "gcp_deploy-remove": [deploy(("old", "removed", "kept-database")),
                               deploy(("old", "absent", "removed"))],
         "gcp-cloud-sql_access-remove": [access("roles", {"old": "removed"}),
                                         access("users", {"old": "removed"})],
         "gcp-cloud-sql_database-remove": [database()],
         "gcp-artifact-registry_images-remove": images({"old": "removed"}),
         "gcp-cloud-sql_instance-switch-setup": res(ready=True),
         "gcp-cloud-sql_instance-start": res("updated", state="starting")}
    a.update(over)
    return a


def run(plan, a=None, args=None, last=None, **kw):
    return Harness([plan, last or FakePlan(decl=NODB, database=None)],
                   answers() if a is None else a,
                   args={"confirmRemove": "old,%s" % DB} if args is None else args,
                   **kw).run()


def called_with(h, name):
    return [c[1] for c in h.calls if c[0] == name]


class TestConfirmRemoveOfADatabase(unittest.TestCase):
    def test_a_name_with_an_underscore_is_a_database(self):
        self.assertEqual(skill.remove_argument("demo_dev,old"), ["old", DB])
        self.assertEqual(skill.remove_argument("%s,demo_dev,old" % OLD), ["old", DB, OLD])
        self.assertEqual(skill.remove_argument("my_app_prd"), ["my_app_prd"])
        for bad in ("demo_", "_dev", "demo_test", "Demo_dev", "demo_dev,demo_dev",
                    "demo-x_dev_", "a" * 15 + "_dev"):
            self.assertIsNone(skill.remove_argument(bad), bad)
        self.assertTrue(skill.is_removal_name(DB))
        # `postgres` has no `_`: it is read as a component's name, never a database's.
        self.assertFalse(skill.is_database_name("postgres"))

    def test_the_rule_is_the_shared_modules(self):
        from helpers import aleogr_common as common
        self.assertEqual(skill.DATABASE_RE.pattern, common._DATABASE)

    def test_it_must_name_the_database_exactly(self):
        for given in ("old", DB, "old,web_dev", "old,demo_hom"):
            h = run(dplan(), args={"confirmRemove": given})
            self.assertEqual(h.calls, [], given)
            self.assertEqual(h.block["status"], "failed")
            self.assertEqual(h.block["pending"][0]["how"],
                             "/aleogr:project-apply confirmRemove=old,%s" % DB)

    def test_without_it_nothing_is_removed_and_the_command_names_the_database(self):
        for args in ({}, {"confirm": "yes"}):
            h = run(dplan(start=True), args=args)
            self.assertEqual(h.calls, [], args)
            self.assertEqual(h.block["status"], "pending")
            self.assertIn(skill.item("confirm remove old, %s" % DB,
                                     "/aleogr:project-apply confirmRemove=old,%s" % DB),
                          h.block["pending"])
        self.assertIn("Nothing was removed: removing the component old and the database "
                      "demo_dev waits for its confirmation.", h.lines)

    def test_the_waiting_sentence_names_a_declared_components_access(self):
        h = run(dplan({"web": ["roles", "user"]}), args={"confirm": "yes"})
        self.assertIn("Nothing was removed: removing the database access of web and the "
                      "database demo_dev waits for its confirmation.", h.lines)
        self.assertEqual(h.block["pending"][-1]["how"],
                         "/aleogr:project-apply confirmRemove=web,%s" % DB)


class TestTheOrder(unittest.TestCase):
    def test_a_whole_database_component_and_the_database_with_the_start(self):
        h = run(dplan(hosts=(OLD,), start=True),
                answers(**{"gcp-cloud-sql_database-remove": [WAIT_STARTING, WAIT_RUNNING,
                                                             database()]}),
                args={"confirmRemove": "old,%s,%s" % (DB, OLD)})
        self.assertEqual(names(h), [
            "gcp_environment-describe", "cloudflare_record-remove", "gcp_address-remove",
            "gcp_deploy-remove", "gcp-cloud-sql_access-remove",
            "gcp-cloud-sql_instance-switch-setup", "gcp-cloud-sql_instance-start",
            "gcp-cloud-sql_database-remove", "gcp-cloud-sql_database-remove",
            "gcp-cloud-sql_database-remove", "gcp-cloud-sql_access-remove",
            "gcp_deploy-remove", "gcp-artifact-registry_images-remove"])
        service, account = called_with(h, "gcp_deploy-remove")
        # The service goes first, without the shared project: its account then always
        # stays until its user is gone.
        self.assertNotIn("sharedProjectId", service)
        self.assertNotIn("usersGone", service)
        self.assertEqual((account["sharedProjectId"], account["usersGone"],
                          account["components"]), (SHARED, "old", "old"))
        roles, users = called_with(h, "gcp-cloud-sql_access-remove")
        self.assertEqual((roles["part"], roles["mode"], users["part"], users["mode"]),
                         ("roles", "apply", "users", "apply"))
        self.assertEqual(roles["projectId"], PID)
        waits = [c for c in h.calls if c[0] == "gcp-cloud-sql_database-remove"]
        self.assertEqual([(c[1]["mode"], c[2]) for c in waits],
                         [("plan", True), ("plan", True), ("apply", False)])
        self.assertEqual(h.ctx.slept, 1)
        self.assertEqual(h.called("gcp-artifact-registry_images-remove")[0][1], {
            "projectId": PID, "project": "demo", "region": "us-central1",
            "components": "old", "declared": "web", "mode": "apply"})
        for line in ("gcp_deploy-remove: removed", "gcp-cloud-sql_access-remove: removed",
                     "gcp-cloud-sql_instance-start: updated",
                     "gcp-cloud-sql_database-remove: removed",
                     "gcp-artifact-registry_images-remove: removed"):
            self.assertIn(line, h.lines)
        self.assertIn("The component old was removed: the service demo-old, its roles, its "
                      "database user, its account, and its images.", h.lines)
        self.assertIn(skill.START_SENTENCE, h.lines)
        self.assertEqual(h.block["cost"], skill.STARTED_COST)
        i = h.lines.index("Removed the database demo_dev.")
        self.assertEqual(h.lines[i:i + 5], [
            "Removed the database demo_dev.",
            "The copy of the database demo_dev is %s in the copies bucket of the shared "
            "project, kept until %s." % (COPY, UNTIL),
            "To bring it back, for the owner, in a terminal: make the database again, then "
            "import the copy:",
            "gcloud sql databases create demo_dev --instance=aleogr-shared "
            "--project=<shared project id>",
            "gcloud sql import sql aleogr-shared gs://<shared project id>-aleogr-copies/%s "
            "--database=demo_dev --project=<shared project id>" % COPY])
        self.assertEqual(h.block["status"], "updated")
        self.assertEqual(h.block["pending"], [])
        self.assertNotIn(SHARED, " ".join(h.lines) + str(h.block))
        self.assertNotIn("@", " ".join(h.lines) + str(h.block))

    def test_the_sentences_are_the_database_skills(self):
        m = load_skill("aleogr-db-gcp-cloud-sql", "gcp-cloud-sql_database-remove")
        for mine, theirs in ((skill.DATABASE_REMOVED_LINE, m.REMOVED_LINE),
                             (skill.DATABASE_GONE_LINE, m.GONE_LINE),
                             (skill.DATABASE_ABSENT_LINE, m.ABSENT_LINE),
                             (skill.COPY_LINE, m.COPY_LINE),
                             (skill.RESTORE_LINE, m.RESTORE),
                             (skill.RESTORE_CREATE, m.CREATE_LINE)):
            self.assertEqual(mine, theirs)
        self.assertEqual(skill.RESTORE_IMPORT % ("i", "c", "d"),
                         m.IMPORT_LINE % ("i", "-aleogr-copies", "c", "d"))

    def test_the_instance_running_starts_nothing(self):
        h = run(dplan())
        self.assertEqual(h.called("gcp-cloud-sql_instance-start"), [])
        self.assertEqual(h.called("gcp-cloud-sql_instance-switch-setup"), [])
        self.assertEqual([c[1]["mode"] for c in h.calls
                          if c[0] == "gcp-cloud-sql_database-remove"], ["apply"])
        self.assertEqual(h.block["cost"], skill.NO_COST)
        self.assertNotIn(skill.START_SENTENCE, h.lines)

    def test_a_declared_component_loses_its_access_only(self):
        h = run(dplan({"web": ["roles", "user"]}, start=True),
                answers(**{"gcp-cloud-sql_access-remove": [
                    access("roles", {"web": "removed"}), access("users", {"web": "removed"})],
                    "gcp-cloud-sql_database-remove": [WAIT_RUNNING, database()]}),
                args={"confirmRemove": "web,%s" % DB})
        self.assertEqual(h.called("gcp_deploy-remove"), [])
        self.assertEqual(h.called("gcp-artifact-registry_images-remove"), [])
        self.assertEqual([c[1]["components"] for c in
                          h.called("gcp-cloud-sql_access-remove")], ["web", "web"])
        self.assertIn("The database access of web was removed: its roles and its database "
                      "user.", h.lines)
        self.assertEqual(len(h.called("gcp-cloud-sql_instance-start")), 1)
        self.assertEqual(h.block["status"], "updated")

    def test_the_start_for_a_user_alone(self):
        # No database to remove (another component still uses it): a user to remove on a
        # stopped instance is reason enough, and the wait reads the users.
        h = run(dplan({"web": ["roles", "user"]}, database=None, start=True,
                      copy_db=()), answers(**{"gcp-cloud-sql_access-remove": [
                          access("roles", {"web": "removed"}),
                          access("users", {"web": "removable"}, instance="running"),
                          access("users", {"web": "removed"})]}),
                args={"confirmRemove": "web"})
        self.assertEqual(len(h.called("gcp-cloud-sql_instance-start")), 1)
        modes = [(c[1]["part"], c[1]["mode"]) for c in h.called("gcp-cloud-sql_access-remove")]
        self.assertEqual(modes, [("roles", "apply"), ("users", "plan"), ("users", "apply")])
        self.assertEqual(h.called("gcp-cloud-sql_database-remove"), [])

    def test_no_start_when_nothing_that_needs_it_is_left(self):
        # The plan said start, but the component that needed it is held by its address.
        p = dplan({"old": ["service", "roles", "user", "account"]}, database=None,
                  start=True, hosts=(OLD,))
        h = run(p, answers(**{"cloudflare_record-remove": records_removed({OLD: "failed"})}),
                args={"confirmRemove": "old,%s" % OLD})
        self.assertEqual(h.called("gcp-cloud-sql_instance-start"), [])
        self.assertEqual(h.called("gcp-cloud-sql_instance-switch-setup"), [])
        self.assertEqual(h.called("gcp-cloud-sql_access-remove"), [])
        self.assertEqual(h.called("gcp_deploy-remove"), [])
        self.assertIn(skill.COMPONENT_HELD % "old", h.lines)

    def test_no_start_without_the_plans_start(self):
        # The instance found stopped by the run although the plan read it running: the
        # skills read it, nothing is started, nothing that needs it is removed.
        h = run(dplan(start=False), answers(**{
            "gcp-cloud-sql_database-remove": [database(
                "blocked", state="not-read", copy_=None, until=None, instance="stopped",
                answer=["The database demo_dev was not read: the shared instance is "
                        "stopped."])]}))
        self.assertEqual(h.called("gcp-cloud-sql_instance-start"), [])
        self.assertEqual(h.called("gcp-cloud-sql_instance-switch-setup"), [])
        self.assertEqual([c[1]["part"] for c in h.called("gcp-cloud-sql_access-remove")],
                         ["roles"])
        self.assertEqual(len(h.called("gcp_deploy-remove")), 1)  # the service only
        self.assertIn(skill.item("removal: %s" % DB, skill.DATABASE_REMOVE_HOW % DB),
                      h.block["pending"])


class TestTheNightStopAndTheStart(unittest.TestCase):
    def test_the_night_stop_not_ready_never_starts(self):
        for ending in (res(ready=False), res("failed"), res()):
            h = run(dplan(start=True), answers(**{
                "gcp-cloud-sql_instance-switch-setup": ending}))
            self.assertEqual(h.called("gcp-cloud-sql_instance-start"), [], ending)
            self.assertEqual([c[1]["mode"] for c in h.calls
                              if c[0] == "gcp-cloud-sql_database-remove"], [])
            self.assertEqual([c[1]["part"] for c in
                              h.called("gcp-cloud-sql_access-remove")], ["roles"])
            self.assertEqual(len(h.called("gcp_deploy-remove")), 1)
            self.assertEqual(h.called("gcp-artifact-registry_images-remove"), [])
            self.assertIn(skill.NIGHT_STOP_NOT_CONFIRMED, h.lines)
            self.assertIn(skill.NEEDS_INSTANCE, h.lines)
            self.assertEqual(h.block["pending"][0],
                             skill.item("instance", skill.REMOVAL_NIGHT_STOP_HOW))
            self.assertIn(skill.item("removal: old", skill.COMPONENT_HOW % "old"),
                          h.block["pending"])
            self.assertIn(skill.item("removal: %s" % DB, skill.DATABASE_REMOVE_HOW % DB),
                          h.block["pending"])

    def test_the_night_stop_is_read_right_before_the_start(self):
        h = run(dplan(start=True), answers(**{
            "gcp-cloud-sql_database-remove": [WAIT_RUNNING, database()]}))
        order = names(h)
        i = order.index("gcp-cloud-sql_instance-switch-setup")
        self.assertEqual(order[i + 1], "gcp-cloud-sql_instance-start")
        switch = h.called("gcp-cloud-sql_instance-switch-setup")[0]
        self.assertTrue(switch[2])
        self.assertEqual((switch[1]["mode"], switch[1]["projectId"]), ("plan", SHARED))
        self.assertEqual(h.called("gcp-cloud-sql_instance-start")[0][1],
                         {"projectId": SHARED, "instance": "aleogr-shared"})

    def test_a_failed_start_removes_nothing_that_needs_it(self):
        failed = res("failed", answer=[skill.START_FAILURES[0]], state="stopped")
        h = run(dplan(start=True), answers(**{"gcp-cloud-sql_instance-start": failed}))
        self.assertEqual([c[1]["mode"] for c in h.calls
                          if c[0] == "gcp-cloud-sql_database-remove"], [])
        self.assertIn(skill.START_FAILURES[0], h.lines)
        self.assertEqual(h.block["pending"][0],
                         skill.item("instance", skill.REMOVAL_START_FAILED_HOW))
        self.assertEqual(h.called("gcp-artifact-registry_images-remove"), [])

    def test_an_instance_already_running_is_not_started_again(self):
        h = run(dplan(start=True), answers(**{
            "gcp-cloud-sql_instance-start": res("unchanged", state="running"),
            "gcp-cloud-sql_database-remove": [WAIT_RUNNING, database()]}))
        self.assertNotIn(skill.START_SENTENCE, h.lines)
        self.assertEqual(h.block["cost"], skill.NO_COST)
        self.assertIn("Removed the database demo_dev.", h.lines)

    def test_the_wait_limit(self):
        h = run(dplan(start=True), answers(**{
            "gcp-cloud-sql_database-remove": [WAIT_STARTING]}))
        self.assertEqual(len([c for c in h.calls
                              if c[0] == "gcp-cloud-sql_database-remove"]), 30)
        self.assertIn(skill.INSTANCE_LIMIT_STARTED, h.lines)
        self.assertEqual(h.block["pending"][0], skill.item("instance", skill.REMOVAL_WAIT_HOW))
        self.assertEqual(h.called("gcp-artifact-registry_images-remove"), [])


class TestTheHolds(unittest.TestCase):
    def test_a_copy_that_fails_deletes_nothing_and_holds_every_user_and_account(self):
        said = ("The copy of the database demo_dev could not be made, so the database was "
                "not removed. Check that the instance may write to the copies bucket of the "
                "shared project (/aleogr:platform-plan).")
        h = run(dplan(), answers(**{"gcp-cloud-sql_database-remove": [database(
            "failed", state="removable", copy_=None, until=None, answer=[said])]}))
        self.assertEqual([c[1]["part"] for c in h.called("gcp-cloud-sql_access-remove")],
                         ["roles"])
        self.assertEqual(len(h.called("gcp_deploy-remove")), 1)
        self.assertEqual(h.called("gcp-artifact-registry_images-remove"), [])
        self.assertIn(said, h.lines)
        self.assertIn(skill.DATABASE_STOPS, h.lines)
        self.assertNotIn("Removed the database demo_dev.", h.lines)
        self.assertIn(skill.item("removal: %s" % DB, skill.DATABASE_REMOVE_HOW % DB),
                      h.block["pending"])

    def test_the_database_alone_whose_copy_fails_ends_failed(self):
        said = "The copy of the database demo_dev could not be made, so ..."
        h = run(dplan({}), answers(**{"gcp-cloud-sql_database-remove": [database(
            "failed", state="removable", copy_=None, until=None, answer=[said])]}),
                args={"confirmRemove": DB})
        self.assertEqual(names(h), ["gcp_environment-describe",
                                    "gcp-cloud-sql_database-remove"])
        self.assertEqual(h.block["status"], "failed")
        self.assertEqual(h.block["pending"], [skill.item(
            "removal: %s" % DB, skill.DATABASE_REMOVE_HOW % DB)])

    def test_a_database_absent_once_the_instance_runs(self):
        h = run(dplan(start=True), answers(**{"gcp-cloud-sql_database-remove": [
            WAIT_RUNNING, database("unchanged", state="absent", copy_=None, until=None)]}))
        self.assertIn("The database demo_dev does not exist.", h.lines)
        self.assertEqual(len(h.called("gcp_deploy-remove")), 2)
        self.assertEqual(h.block["pending"], [])
        self.assertNotIn("To bring it back", " ".join(h.lines))

    def test_a_user_kept_keeps_its_account_and_its_images_go(self):
        kept = ("The database user of old could not be removed and needs attention: role "
                "\"<user>\" cannot be dropped because some objects depend on it.")
        h = run(dplan(), answers(**{"gcp-cloud-sql_access-remove": [
            access("roles", {"old": "removed"}),
            access("users", {"old": "kept"}, answer=[kept])]}))
        self.assertEqual(len(h.called("gcp_deploy-remove")), 1)  # no account call
        self.assertEqual(len(h.called("gcp-artifact-registry_images-remove")), 1)
        self.assertIn(kept, h.lines)
        self.assertIn(skill.item("removal: old", skill.COMPONENT_HOW % "old"),
                      h.block["pending"])
        self.assertIn(PP.ACCOUNT_WAITS_LINE % "old", h.lines)

    def test_users_gone_names_exactly_the_users_read_gone(self):
        p = dplan({"old": list(WHOLE), "two": list(WHOLE), "six": ["account"]}, database=None)
        h = run(p, answers(**{
            "gcp_deploy-remove": [deploy(("old", "removed", "kept-database"),
                                         ("two", "removed", "kept-database")),
                                  deploy(("old", "absent", "removed"),
                                         ("six", "absent", "removed"))],
            "gcp-cloud-sql_access-remove": [
                access("roles", {"old": "removed", "two": "removed"}),
                access("users", {"old": "removed", "two": "kept"}),
                access("users", {"six": "absent"}, status="unchanged")],
            "gcp-artifact-registry_images-remove": images({"old": "removed",
                                                           "two": "removed"})}),
            args={"confirmRemove": "old,six,two"})
        last = called_with(h, "gcp_deploy-remove")[-1]
        self.assertEqual((last["components"], last["usersGone"]), ("old,six", "old,six"))
        reads = [c for c in h.calls if c[0] == "gcp-cloud-sql_access-remove"
                 and c[1]["mode"] == "plan"]
        self.assertEqual([(c[1]["components"], c[1]["part"], c[2]) for c in reads],
                         [("six", "users", True)])

    def test_an_account_whose_user_is_not_read_gone_is_never_given(self):
        p = dplan({"six": ["account"]}, database=None)
        for answer in (access("users", {"six": "removable"}),
                       access("users", {"six": "not-read"}, instance="stopped"),
                       access("users", {}, status="failed")):
            h = run(p, answers(**{"gcp-cloud-sql_access-remove": [answer]}),
                    args={"confirmRemove": "six"})
            self.assertEqual(h.called("gcp_deploy-remove"), [], answer)
            self.assertIn(skill.item("removal: six", skill.COMPONENT_HOW % "six"),
                          h.block["pending"])

    def test_a_roles_failure_holds_that_component_only(self):
        p = dplan({"old": ["roles", "user", "account"], "two": ["roles", "user", "account"]},
                  database=None)
        h = run(p, answers(**{
            "gcp-cloud-sql_access-remove": [
                access("roles", {"old": "failed", "two": "removed"}),
                access("users", {"two": "removed"})],
            "gcp_deploy-remove": [deploy(("two", "absent", "removed"))]}),
            args={"confirmRemove": "old,two"})
        users = [c[1] for c in h.calls if c[0] == "gcp-cloud-sql_access-remove"][1]
        self.assertEqual(users["components"], "two")
        self.assertEqual(called_with(h, "gcp_deploy-remove")[0]["components"], "two")
        self.assertIn(skill.item("removal: old", skill.COMPONENT_HOW % "old"),
                      h.block["pending"])

    def test_a_service_blocked_holds_its_component(self):
        blocked = res("blocked", answer=["The service demo-old is not closed: it is "
                                         "removed only once it is behind the login."],
                      components=[{"component": "old", "service": "blocked",
                                   "account": None, "state": "blocked"}])
        h = run(dplan(database=None), answers(**{"gcp_deploy-remove": [blocked]}),
                args={"confirmRemove": "old"})
        self.assertEqual(h.called("gcp-cloud-sql_access-remove"), [])
        self.assertEqual(h.called("gcp-artifact-registry_images-remove"), [])
        self.assertIn("The service demo-old is not closed: it is removed only once it is "
                      "behind the login.", h.lines)

    def test_an_account_still_there_after_its_user_needs_attention(self):
        h = run(dplan(database=None), answers(**{"gcp_deploy-remove": [
            deploy(("old", "removed", "kept-database")),
            deploy(("old", "absent", "kept"))]}), args={"confirmRemove": "old"})
        self.assertIn(PP.KEPT_LINE % "old", h.lines)
        self.assertIn(skill.item("removal: old", skill.COMPONENT_HOW % "old"),
                      h.block["pending"])
        self.assertEqual(len(h.called("gcp-artifact-registry_images-remove")), 0)

    def test_a_component_of_stage_6_1b_goes_as_before(self):
        # Nothing of the database: its service, then its account, in one call with the
        # shared project, and no other skill of stage 6.1c-1.
        h = run(dplan({"old": ["service", "account"]}, database=None),
                answers(**{"gcp_deploy-remove": [deploy(("old", "removed", "removed"))]}),
                args={"confirmRemove": "old"})
        self.assertEqual(names(h), ["gcp_environment-describe", "gcp_deploy-remove"])
        self.assertEqual(called_with(h, "gcp_deploy-remove")[0]["sharedProjectId"], SHARED)
        self.assertIn("The component old was removed: the service demo-old and its "
                      "account.", h.lines)


class TestTheGuards(unittest.TestCase):
    def apply(self, plan, args):
        a = skill.Apply(args, FakeCtx(), skill.new_carry())
        a.source = a.first = plan
        a.carry["removal"] = skill.new_removal(
            copy.deepcopy(plan.outputs["removal"]["pieces"]),
            plan.outputs["removal"]["database"], False)
        return a

    def test_a_declared_database_component_is_never_given(self):
        decl = dict(DECL)  # web declares the database
        p = dplan({"web": ["roles", "user"]}, decl=decl)
        a = self.apply(p, {"confirmRemove": "web,%s" % DB})
        with self.assertRaises(AssertionError):
            a.only_access(["web"], "roles")
        with self.assertRaises(AssertionError):
            a.only_database(DB)
        # The copy still declares it with the database: never either.
        p = dplan({"web": ["roles", "user"]}, copy_db=("web",))
        a = self.apply(p, {"confirmRemove": "web,%s" % DB})
        with self.assertRaises(AssertionError):
            a.only_access(["web"], "user")
        p = dplan({"web": ["roles", "user"]})
        a = self.apply(p, {"confirmRemove": "web,%s" % DB})
        a.only_access(["web"], "roles")
        with self.assertRaises(AssertionError):
            a.only_access(["web"], "account")
        a.only_database(DB)
        with self.assertRaises(AssertionError):
            a.only_database("other_dev")

    def test_the_database_guard_reads_the_repository_s_copy_too(self):
        # This folder's declaration has no database component, but the repository's
        # copy has one, or was not read: the database is never given.
        a = self.apply(dplan({"web": ["roles", "user"]}, copy_db=("web",)),
                       {"confirmRemove": "web,%s" % DB})
        with self.assertRaises(AssertionError):
            a.only_database(DB)
        p = dplan({"web": ["roles", "user"]})
        p.reads.repository_components = None
        a = self.apply(p, {"confirmRemove": "web,%s" % DB})
        with self.assertRaises(AssertionError):
            a.only_database(DB)

    def test_the_run_never_removes_what_the_plan_rules_out(self):
        # A declared component with more than its access, a database another declaration
        # still uses, a component confirmRemove does not name.
        p = dplan({"web": ["roles", "user", "account", "images"]})
        h = run(p, args={"confirmRemove": "web,%s" % DB})
        self.assertEqual(h.called("gcp-cloud-sql_access-remove"), [])
        self.assertEqual(h.called("gcp_deploy-remove"), [])
        p = dplan(copy_db=("web",))
        h = run(p)
        self.assertEqual([c for c in h.calls if c[0] == "gcp-cloud-sql_database-remove"],
                         [])

    def test_images_never_of_a_declared_component(self):
        a = self.apply(dplan(), {"confirmRemove": "old,%s" % DB})
        with self.assertRaises(AssertionError):
            a.only_removable_components(["old", "web"], ["web"], limit=None)


class TestTheCarry(unittest.TestCase):
    def test_it_holds_the_removal(self):
        c = skill.new_carry()
        c["removal"] = skill.new_removal({"old": list(WHOLE), "web": ["roles", "user"]},
                                         DB, True)
        c["removal"].update(done=["service", "roles", "start"], held=["web"],
                            usersGone=["old"], gone={"old": ["roles", "user"]},
                            copy=[COPY, UNTIL], databaseGone="removed")
        self.assertIsNotNone(skill._valid_carry(c))
        bad_values = (("pieces", {"old": ["user", "roles"]}), ("pieces", {"Old": ["roles"]}),
                      ("pieces", {"old": []}), ("database", "postgres"),
                      ("done", ["roles", "service"]), ("held", ["two"]),
                      ("gone", {"old": ["account"]}), ("copy", ["other_dev/x.sql.gz", UNTIL]),
                      ("copy", [COPY, "soon"]), ("databaseGone", "maybe"),
                      ("start", "yes"))
        for key, v in bad_values:
            bad = copy.deepcopy(c)
            bad["removal"][key] = v
            self.assertIsNone(skill._valid_carry(bad), (key, v))
        for line in ("gcp-cloud-sql_access-remove: removed",
                     "gcp-cloud-sql_database-remove: removed",
                     "gcp-artifact-registry_images-remove: removed"):
            self.assertTrue(skill.valid_line(line))


class TestMoreThanOneCommand(unittest.TestCase):
    def test_the_wait_goes_on_in_the_next_command_and_never_starts_again(self):
        ctx = FakeCtx(waits=[False])
        h = run(dplan(start=True), answers(**{
            "gcp-cloud-sql_database-remove": [WAIT_STARTING]}), ctx=ctx)
        self.assertEqual(h.block["status"], "continue")
        line, carry = ctx.continued
        self.assertEqual(line, skill.INSTANCE_CONTINUE % (1, 30))
        self.assertEqual(carry["removal"]["done"], ["service", "roles"])
        self.assertTrue(carry["startedInstance"])
        self.assertIsNotNone(skill._valid_carry(carry))
        # The next command: its plan no longer lists what is gone (the roles, here
        # everything: the instance is starting), the removal goes on from the carry.
        later = FakePlan(decl=NODB, database=None)
        later.reads.values.update(REMOVAL_VALUES)
        later.reads.repository_components = [{"name": "web", "database": False}]
        h2 = Harness([later, FakePlan(decl=NODB, database=None)], answers(**{
            "gcp_deploy-remove": [deploy(("old", "absent", "removed"))],
            "gcp-cloud-sql_access-remove": [access("users", {"old": "removed"})],
            "gcp-cloud-sql_database-remove": [WAIT_RUNNING, database()]}),
            args={"confirmRemove": "old,%s" % DB}, carry=copy.deepcopy(carry)).run()
        self.assertEqual(h2.called("gcp-cloud-sql_instance-start"), [])
        self.assertEqual(h2.called("gcp-cloud-sql_instance-switch-setup"), [])
        self.assertEqual(names(h2), [
            "gcp_environment-describe", "gcp-cloud-sql_database-remove",
            "gcp-cloud-sql_database-remove", "gcp-cloud-sql_access-remove",
            "gcp_deploy-remove", "gcp-artifact-registry_images-remove"])
        self.assertEqual(h2.carry["instanceTries"], 2)
        self.assertIn(skill.START_SENTENCE, h2.lines)
        self.assertIn("gcp-cloud-sql_access-remove: removed", h2.lines)
        self.assertIn("The component old was removed: the service demo-old, its roles, its "
                      "database user, its account, and its images.", h2.lines)
        self.assertIn("Removed the database demo_dev.", h2.lines)
        self.assertEqual(h2.block["status"], "updated")

    def test_a_step_limit_between_two_phases(self):
        ctx = FakeCtx(step=[True, True, False])
        h = run(dplan(), ctx=ctx)
        self.assertEqual(h.block["status"], "continue")
        carry = ctx.continued[1]
        self.assertEqual(ctx.continued[0], skill.CONTINUE_LINE % "the removal of the database")
        self.assertEqual(carry["removal"]["done"], ["service", "roles", "start"])
        later = FakePlan(decl=NODB, database=None)
        later.reads.values.update(REMOVAL_VALUES)
        later.reads.repository_components = [{"name": "web", "database": False}]
        h2 = Harness([later], answers(**{
            "gcp_deploy-remove": [deploy(("old", "absent", "removed"))],
            "gcp-cloud-sql_access-remove": [access("users", {"old": "removed"})]}),
            args={"confirmRemove": "old,%s" % DB}, carry=copy.deepcopy(carry)).run()
        # Nothing done is made again: the database comes next.
        self.assertEqual(names(h2), [
            "gcp_environment-describe", "gcp-cloud-sql_database-remove",
            "gcp-cloud-sql_access-remove", "gcp_deploy-remove",
            "gcp-artifact-registry_images-remove"])
        self.assertEqual(h2.carry["removal"]["done"], list(skill.PHASES))
        self.assertEqual(h2.block["status"], "updated")
        self.assertIn("Removed the database demo_dev.", h2.lines)

    def later(self, copy_):
        """The plan of the next command, whose read of the repository's copy is
        `copy_` (None: not read)."""
        p = FakePlan(decl=NODB, database=None)
        p.reads.values.update(REMOVAL_VALUES)
        p.reads.repository_components = copy_
        return p

    def test_the_copy_unread_or_using_the_database_in_a_later_command_holds_it(self):
        # The first command stops before the database; in the next one the repository's
        # copy is not read, or declares web with the database (merged in between): the
        # database is not removed, with a sentence, and nothing after it runs.
        for copy_ in (None, [{"name": "web", "database": True}]):
            with self.subTest(copy_=copy_):
                ctx = FakeCtx(step=[True, True, False])
                h = run(dplan(), ctx=ctx)
                carry = ctx.continued[1]
                self.assertEqual(carry["removal"]["done"], ["service", "roles", "start"])
                h2 = Harness([self.later(copy_)], answers(),
                             args={"confirmRemove": "old,%s" % DB},
                             carry=copy.deepcopy(carry)).run()
                self.assertEqual(names(h2), ["gcp_environment-describe"])
                self.assertIn(skill.DATABASE_COPY_HELD % DB, h2.lines)
                self.assertIn(skill.DATABASE_STOPS, h2.lines)
                self.assertIn(skill.item("removal: %s" % DB, skill.DATABASE_REMOVE_HOW % DB),
                              h2.block["pending"])

    def test_a_declared_component_s_access_with_the_copy_unread_is_held(self):
        # web loses its access; the first command removes its roles and stops before its
        # user; in the next one the repository's copy is not read, or declares web with
        # the database: its user is not removed, with a sentence, and nothing raises.
        for copy_ in (None, [{"name": "web", "database": True}]):
            with self.subTest(copy_=copy_):
                ctx = FakeCtx(step=[True, False])
                h = run(dplan({"web": ["roles", "user"]}, database=None), answers(**{
                    "gcp-cloud-sql_access-remove": [access("roles", {"web": "removed"})]}),
                    args={"confirmRemove": "web"}, ctx=ctx)
                self.assertEqual(h.block["status"], "continue")
                carry = ctx.continued[1]
                self.assertNotIn("users", carry["removal"]["done"])
                h2 = Harness([self.later(copy_)], answers(),
                             args={"confirmRemove": "web"},
                             carry=copy.deepcopy(carry)).run()
                self.assertEqual(h2.called("gcp-cloud-sql_access-remove"), [])
                self.assertIn(skill.ACCESS_COPY_HELD % "web", h2.lines)
                self.assertIn(skill.item("removal: web", skill.ACCESS_HOW % "web"),
                              h2.block["pending"])


if __name__ == "__main__":
    unittest.main()

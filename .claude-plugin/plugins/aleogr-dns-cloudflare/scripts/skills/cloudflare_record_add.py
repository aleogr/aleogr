"""cloudflare_record-add: create the DNS record of each host of a project that has none
(mode=apply), or say what a run would create (mode=plan, the default). It never changes
or removes a record.

The rules are this module's, pinned by its unit tests
(tests/unit/test_cloudflare_record_add.py) and its scenarios (record-add-*). The key,
the zone and every host are read first, with the reads of cloudflare_record-describe:
a read that fails ends the run before anything is written. The one write, a `POST` of
the one record (common.record_body), runs only with mode=apply, only for a host whose
name has no record of any type, through ctx.write, after the command passed this
skill's allowlist of writes (checked in both modes, so a plan never announces a write
the apply refuses). After each `POST`, whatever Cloudflare answered, that host is read
again and the read decides: nothing read before the `POST` is kept. A host with a
record that is not the tooling's is never touched: it is `other`, with an item in
`pending` that says to fix it by hand. A host whose `POST` ran and whose name is read
back as anything but the tooling's record is `failed`, never `other` or unchanged: the
run wrote, or tried to, and its sentence says so and what to look at. `posted` names
every host whose `POST` ran in this run, whatever came of it.

This module builds one command that writes, that `POST`: no other method exists here.
The key and the zone's id are in no output, and nothing of Cloudflare's answers is
printed."""

import importlib.util
import json
import os
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "dns"
PROVIDER = "cloudflare"
ACTION = "record-add"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply creates the missing records, through ctx.write only

SKILL = "cloudflare_record-add"
COST = {"fixed": False, "notes": "a DNS record costs nothing"}


def _describe():
    """The module of cloudflare_record-describe, loaded from its file under a name of
    its own (it works under the plugin's command and under the unit tests alike)."""
    name = "aleogr_dns_cloudflare_record_describe"
    if name not in sys.modules:
        path = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                            "cloudflare_record_describe.py")
        spec = importlib.util.spec_from_file_location(name, path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[name] = module
        spec.loader.exec_module(module)
    return sys.modules[name]


D = _describe()

# The states of a host in this skill's result.
READY, WOULD_CREATE, CREATED, OTHER, FAILED = ("ready", "would-create", "created", "other",
                                               "failed")

WOULD_CREATE_LINE = ("A run with mode=apply would create the record of %s: a CNAME to "
                     "ghs.googlehosted.com, not proxied, marked %s.")
CREATED_LINE = ("Created the record of %s: a CNAME to ghs.googlehosted.com, not proxied, "
                "marked %s.")
APPEARED_LINE = ("%s has the record the tooling makes: it was created by another run "
                 "between the check and the create.")
CREATE_CURL_FAILED = ("The record of %s could not be created: Cloudflare could not be "
                      "reached, or the request failed before an answer came. Nothing of "
                      "the key was shown; a plan shows whether the record exists.")
CREATE_REFUSED = ("The record of %s could not be created: Cloudflare did not create it, "
                  "and the name still has no record. Check that the token stored in the "
                  "secret %s may edit the DNS records of the zone %s.")
CREATE_NOT_CONFIRMED = ("The create of the record of %s was answered, but the record "
                        "could not be confirmed by reading the name again. A plan shows "
                        "whether it exists.")
POSTED_OTHER = ("A record was written for %s in this run: Cloudflare accepted the create, "
                "but the name is read back with a record that is not the one the tooling "
                "makes (%s). Look at the records of the name %s in the DNS zone %s, in "
                "Cloudflare's dashboard; the tooling never changes or removes a record.")
POSTED_OTHER_REFUSED = ("A create of the record of %s ran in this run and Cloudflare did not "
                        "accept it; the name is read back with a record that is not the "
                        "one the tooling makes (%s). Look at the records of the name %s in "
                        "the DNS zone %s, in Cloudflare's dashboard; the tooling never "
                        "changes or removes a record.")
# One fixed sentence for a create that this skill's allowlist of writes would refuse.
UNUSABLE = ("The record of %s cannot be created with these arguments: the create command "
            "is not one this skill may run; nothing was changed.")
NOTHING_CHANGED = "This run changed nothing."


def validate(args):
    """None, or the one sentence of the first argument missing or wrong."""
    problem = D.validate(args)
    if problem:
        return problem
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        return "mode must be plan or apply."
    return None


def create_command(zone_id, host, project):
    """The one write: the `POST` of the one record, its URL hidden (the zone's id is in
    no `+ ` line)."""
    return ["curl"] + list(common.CURL_POST) + [
        common.record_body(host, project),
        common.Hidden(D.RECORDS_URL % zone_id, D.RECORDS_SHOWN)]


def _answered_success(text):
    """Whether the body of the `POST`'s answer says `"success": true`."""
    try:
        data = json.loads(text)
    except ValueError:
        return False
    return isinstance(data, dict) and data.get("success") is True


def outputs(key, hosts=(), posted=()):
    """`posted`: the hosts whose `POST` ran in this run, whatever came of it."""
    o = D.outputs(key, hosts)
    o["created"] = [h["host"] for h in hosts if h["record"] == CREATED]
    o["posted"] = list(posted)
    return o


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE

    posted_hosts = []  # the hosts whose POST ran in this run

    def result(status, key, entries=(), pending=(), lines=()):
        return ctx.result(status, outputs(key, entries, posted_hosts), pending=pending,
                          cost=dict(COST), lines=lines, mode=shown_mode)

    problem = validate(args)
    if problem:
        return result("failed", None, lines=[problem])
    project, domain, secret = args["project"], args["domain"], args["secret"]
    hosts = D.split_hosts(args["hosts"])
    comment = common.record_comment(project)

    # Step 1: the key and the zone, once.
    zone = D.Z.read_zone(ctx, args["projectId"], secret, domain)
    if zone.state is None:
        return result("failed", None, lines=[zone.line])
    if zone.state != "ready":
        return result("unchanged", zone.state, lines=[zone.line])
    if zone.zone_id is None:
        return result("failed", None, lines=[D.ZONE_ID_FAILED % domain])

    # Step 2: every host, before anything is written.
    found = []
    for host in hosts:
        state, differs, failure = D.read_record(ctx, zone, host, args)
        if failure:
            return result("failed", "ready", lines=[failure, NOTHING_CHANGED])
        found.append((host, state, differs))

    # Step 3: the creates, checked against the allowlist in both modes.
    for host, state, _ in found:
        if state == D.MISSING and common.write_refusal(
                SKILL, create_command(zone.zone_id, host, project), root=ctx.root,
                plugin=ctx.plugin, bearer=zone.key):
            return result("failed", "ready", lines=[UNUSABLE % host])

    entries, pending, lines = [], [], []
    posted = False

    def other(host, differs):
        entries.append(D.host_entry(host, OTHER, differs))
        pending.append(D.other_item(host, domain, project, differs))
        lines.append(D.state_line(host, D.OTHER, differs, args))

    for host, state, differs in found:
        if state == D.READY:
            entries.append(D.host_entry(host, READY))
            lines.append(D.state_line(host, D.READY, differs, args))
            continue
        if state == D.OTHER:
            other(host, differs)
            continue
        # The name has no record.
        if mode != "apply":
            entries.append(D.host_entry(host, WOULD_CREATE))
            lines.append(WOULD_CREATE_LINE % (host, comment))
            continue
        # Step 4: create it, then read the name again; the read decides.
        posted = True
        posted_hosts.append(host)
        c = ctx.write(create_command(zone.zone_id, host, project), bearer=zone.key)
        if not c.ok:
            entries.append(D.host_entry(host, FAILED))
            lines.append(CREATE_CURL_FAILED % host)
            continue
        accepted = _answered_success(c.out)
        after, differs, failure = D.read_record(ctx, zone, host, args)
        if failure or (after == D.MISSING and accepted):
            entries.append(D.host_entry(host, FAILED))
            lines.append(CREATE_NOT_CONFIRMED % host)
        elif after == D.MISSING:
            entries.append(D.host_entry(host, FAILED))
            lines.append(CREATE_REFUSED % (host, secret, domain))
        elif after == D.OTHER:
            # The POST ran and the name is not the tooling's record: failed, with what
            # differs and the item of a record to look at by hand.
            entry = D.host_entry(host, FAILED)
            entry["differs"] = list(differs)
            entries.append(entry)
            pending.append(D.other_item(host, domain, project, differs))
            lines.append((POSTED_OTHER if accepted else POSTED_OTHER_REFUSED)
                         % (host, D.difference_words(differs), host, domain))
        elif accepted:
            entries.append(D.host_entry(host, CREATED))
            lines.append(CREATED_LINE % (host, comment))
        else:
            entries.append(D.host_entry(host, READY))
            lines.append(APPEARED_LINE % host)

    states = [e["record"] for e in entries]
    if FAILED in states:
        status = "failed"
    elif CREATED in states:
        status = "created"
    elif WOULD_CREATE in states:
        status = "would-create"
    else:
        status = "unchanged"
    if not posted and WOULD_CREATE not in states:
        lines.append(NOTHING_CHANGED)
    return result(status, "ready", entries, pending, lines)

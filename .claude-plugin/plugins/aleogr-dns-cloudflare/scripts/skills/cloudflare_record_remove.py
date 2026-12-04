"""cloudflare_record-remove: remove the DNS record of each host of a project whose record
is exactly the one the tooling makes for that project (mode=apply), or say what a run
would remove (mode=plan, the default). It never changes a record, and never removes one
that is not exactly the tooling's.

The rules are this module's, pinned by its unit tests
(tests/unit/test_cloudflare_record_remove.py) and its scenarios (record-remove-*).

1. The key and the zone are read once, by the one function of cloudflare_zone-describe
   (read_zone), with its states and its sentences: a key that is `not stored` or
   `refused` ends the run as cloudflare_record-add ends, nothing read or removed.
2. Every host is read first, with the read of cloudflare_record-describe (the records
   at that name, of any type), in the argument's order. A read that fails, or whose
   answer is not what Cloudflare gives, ends the run `failed` before anything is
   removed.
3. Per host: `absent` (the name has no record of any type); `removable` (one record at
   the name, and it is the one the tooling makes: a `CNAME` to `ghs.googlehosted.com`,
   not proxied, TTL automatic, its comment exactly `aleogr:<project>`); `blocked` with
   what differs, in the words of cloudflare_record-describe and `ttl`, for anything
   else. A `blocked` host is never touched and holds no other host.
4. The one write, a `DELETE` of the record by the id that the read of step 2 gave, in
   this same command, runs only with mode=apply, only for a `removable` host, through
   ctx.write, after the command passed this skill's allowlist of writes (checked in
   both modes). After each `DELETE`, whatever Cloudflare answered, that host is read
   again and the read decides: `removed` when the name has no record and Cloudflare
   answered the delete as done; `failed` when a record is still there or the name could
   not be read. `deleted` names every host whose `DELETE` ran in this run.

At most five hosts a call. The key, the zone's id and a record's id are in no output:
the URL of every command is a hidden argument, and nothing of Cloudflare's answers is
printed."""

import importlib.util
import json
import os
import re
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "dns"
PROVIDER = "cloudflare"
ACTION = "record-remove"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply removes the tooling's records, through ctx.write only

SKILL = "cloudflare_record-remove"
COST = {"fixed": False, "notes": "removing a DNS record costs nothing"}
MAX_HOSTS = 5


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
ABSENT, REMOVABLE, REMOVED, BLOCKED, FAILED = ("absent", "removable", "removed", "blocked",
                                               "failed")
# What differs in a record that is `blocked`: the words of cloudflare_record-describe,
# and `ttl` (a record of the tooling's shape whose TTL is not the automatic one).
TTL = "ttl"
_DIFFERENCE_WORDS = dict(D._DIFFERENCE_WORDS, ttl="another TTL")
_RECORD_ID = re.compile(common.RECORD_ID_RE)

RECORD_URL = D.RECORDS_URL + "/%s"
RECORD_SHOWN = D.RECORDS_SHOWN + "/<record>"  # what a `+ ` line shows of the URL

TOO_MANY = "hosts is not valid: at most %d hosts in one call." % MAX_HOSTS
ABSENT_LINE = D.MISSING_LINE
WOULD_REMOVE_LINE = ("A run with mode=apply would remove the record of %s: a CNAME to "
                     "ghs.googlehosted.com, not proxied, marked %s.")
REMOVED_LINE = ("Removed the record of %s: a CNAME to ghs.googlehosted.com, not proxied, "
                "marked %s.")
BLOCKED_LINE = ("%s has a DNS record that is not the one the tooling makes (%s). It is not "
                "removed: look at the record of that name in the DNS zone %s and remove it "
                "by hand if it is not wanted.")
HOW_BLOCKED = ("look at the record of the name %s in the DNS zone %s, in Cloudflare's "
               "dashboard, and remove it by hand if it is not wanted: the tooling removes "
               "only a CNAME to ghs.googlehosted.com, not proxied, with the comment %s")
OWNER_LINE = ("%s has the DNS record of another project: the comment of the record names "
              "the project it belongs to, and the name is that project's. It is not "
              "removed.")
HOW_OWNER = ("the name %s belongs to another project: the comment of its record in the DNS "
             "zone %s names that project. Do not remove or change that record for the "
             "project %s")
GONE_LINE = ("%s has no DNS record any more, though Cloudflare did not answer the delete "
             "of this run as done: the name was read again and has none.")
REMOVE_CURL_FAILED = ("The record of %s could not be removed: Cloudflare could not be "
                      "reached, or the request failed before an answer came, and the name "
                      "still has its record. Nothing of the key was shown.")
REMOVE_REFUSED = ("The record of %s could not be removed: Cloudflare did not remove it, and "
                  "the name still has its record. Check that the token stored in the secret "
                  "%s may edit the DNS records of the zone %s.")
REMOVE_NOT_CONFIRMED = ("The delete of the record of %s ran, but the name could not be read "
                        "again. A plan shows whether the record is still there.")
REMOVE_STILL_THERE = ("The delete of the record of %s was answered as done, but the name is "
                      "read back with a record. A plan shows what is there.")
# One fixed sentence for a delete that this skill's allowlist of writes would refuse.
UNUSABLE = ("The record of %s cannot be removed with these arguments: the delete command "
            "is not one this skill may run; nothing was changed.")
NOTHING_CHANGED = "This run changed nothing."


def validate(args):
    """None, or the one sentence of the first argument missing or wrong."""
    problem = D.validate(args)
    if problem:
        return problem
    if len(D.split_hosts(args["hosts"])) > MAX_HOSTS:
        return TOO_MANY
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        return "mode must be plan or apply."
    return None


def remove_command(zone_id, record_id):
    """The one write: the `DELETE` of one record by its id, its URL hidden (neither the
    zone's id nor the record's is in a `+ ` line)."""
    return ["curl"] + list(common.CURL_DELETE) + [
        common.Hidden(RECORD_URL % (zone_id, record_id), RECORD_SHOWN)]


def record_state(text, host, project):
    """(state, differs, id) from the body of the records' read of `host`: ABSENT;
    REMOVABLE with the record's id; BLOCKED with what differs. (None, why, None) for an
    answer that is not what Cloudflare gives, in the words of cloudflare_record-describe
    (`refused`, `answer`); a record that is the tooling's and whose id is not one is
    such an answer."""
    state, more = D.record_state(text, host, project)
    if state is None:
        return None, more, None
    if state == D.MISSING:
        return ABSENT, [], None
    if state == D.OTHER:
        return BLOCKED, list(more), None
    record = json.loads(text)["result"][0]
    ttl = record.get("ttl")
    if isinstance(ttl, bool) or not isinstance(ttl, int) or ttl != common.RECORD_TTL:
        return BLOCKED, [TTL], None
    record_id = record.get("id")
    if not isinstance(record_id, str) or not _RECORD_ID.fullmatch(record_id):
        return None, "answer", None
    return REMOVABLE, [], record_id


def read_record(ctx, zone, host, args):
    """(state, differs, id, None) of `host`, or (None, [], None, the sentence of a read
    that failed)."""
    c = ctx.read(D.records_read(zone.zone_id, host), bearer=zone.key)
    if not c.ok:
        return None, [], None, D.RECORDS_CURL_FAILED % host
    state, more, record_id = record_state(c.out, host, args["project"])
    if state is None:
        if more == "refused":
            return None, [], None, D.RECORDS_REFUSED % (host, args["secret"], args["domain"])
        return None, [], None, D.RECORDS_ANSWER_FAILED % host
    return state, more, record_id, None


def _answered_success(text):
    """Whether the body of the `DELETE`'s answer says `"success": true`."""
    try:
        data = json.loads(text)
    except ValueError:
        return False
    return isinstance(data, dict) and data.get("success") is True


def difference_words(differs):
    return ", ".join(_DIFFERENCE_WORDS[d] for d in differs)


def host_entry(host, state, differs=()):
    entry = {"host": host, "record": state}
    if state == BLOCKED:
        entry["differs"] = list(differs)
    return entry


def blocked_item(host, domain, project, differs=()):
    if "owner" in differs:
        return {"item": "record: %s" % host, "reason": "manual",
                "how": HOW_OWNER % (host, domain, project)}
    return {"item": "record: %s" % host, "reason": "manual",
            "how": HOW_BLOCKED % (host, domain, common.record_comment(project))}


def blocked_line(host, differs, args):
    if "owner" in differs:
        return OWNER_LINE % host
    return BLOCKED_LINE % (host, difference_words(differs), args["domain"])


def outputs(key, hosts=(), deleted=()):
    """`deleted`: the hosts whose `DELETE` ran in this run, whatever came of it."""
    return {"key": key, "hosts": list(hosts),
            "removed": [h["host"] for h in hosts if h["record"] == REMOVED],
            "deleted": list(deleted)}


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE

    deleted_hosts = []  # the hosts whose DELETE ran in this run

    def result(status, key, entries=(), pending=(), lines=()):
        return ctx.result(status, outputs(key, entries, deleted_hosts), pending=pending,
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

    # Step 2: every host, before anything is removed.
    found = []
    for host in hosts:
        state, differs, record_id, failure = read_record(ctx, zone, host, args)
        if failure:
            return result("failed", "ready", lines=[failure, NOTHING_CHANGED])
        found.append((host, state, differs, record_id))

    # Step 3: the deletes, checked against the allowlist in both modes.
    for host, state, _, record_id in found:
        if state == REMOVABLE and common.write_refusal(
                SKILL, remove_command(zone.zone_id, record_id), root=ctx.root,
                plugin=ctx.plugin, bearer=zone.key):
            return result("failed", "ready", lines=[UNUSABLE % host])

    entries, pending, lines = [], [], []
    for host, state, differs, record_id in found:
        if state == ABSENT:
            entries.append(host_entry(host, ABSENT))
            lines.append(ABSENT_LINE % host)
            continue
        if state == BLOCKED:
            entries.append(host_entry(host, BLOCKED, differs))
            pending.append(blocked_item(host, domain, project, differs))
            lines.append(blocked_line(host, differs, args))
            continue
        # The record is exactly the tooling's for this project.
        if mode != "apply":
            entries.append(host_entry(host, REMOVABLE))
            lines.append(WOULD_REMOVE_LINE % (host, comment))
            continue
        # Step 4: remove it by the id just read, then read the name again; the read
        # decides.
        deleted_hosts.append(host)
        c = ctx.write(remove_command(zone.zone_id, record_id), bearer=zone.key)
        accepted = c.ok and _answered_success(c.out)
        after, _differs, _id, failure = read_record(ctx, zone, host, args)
        if failure:
            entries.append(host_entry(host, FAILED))
            lines.append(REMOVE_NOT_CONFIRMED % host)
        elif after == ABSENT and accepted:
            entries.append(host_entry(host, REMOVED))
            lines.append(REMOVED_LINE % (host, comment))
        elif after == ABSENT:
            entries.append(host_entry(host, ABSENT))
            lines.append(GONE_LINE % host)
        else:
            entries.append(host_entry(host, FAILED))
            if not c.ok:
                lines.append(REMOVE_CURL_FAILED % host)
            elif accepted:
                lines.append(REMOVE_STILL_THERE % host)
            else:
                lines.append(REMOVE_REFUSED % (host, secret, domain))

    states = [e["record"] for e in entries]
    if FAILED in states:
        status = "failed"
    elif BLOCKED in states:
        status = "blocked"
    elif REMOVED in states:
        status = "removed"
    elif REMOVABLE in states:
        status = "would-remove"
    else:
        status = "unchanged"
    if not deleted_hosts and REMOVABLE not in states:
        lines.append(NOTHING_CHANGED)
    return result(status, "ready", entries, pending, lines)

"""cloudflare_record-describe: the DNS record of each host of a project: missing, as the
tooling makes it, or something else. Read-only.

The rules are this module's, pinned by its unit tests
(tests/unit/test_cloudflare_record_describe.py) and its scenarios (record-describe-*).

The key and the zone are read once, by the one function of cloudflare_zone-describe
(read_zone), with its states and its sentences; then one read per host, the records at
that name, of any type. The key is never read here (no `.value` of it), never printed
and never in a result. The zone's id is needed for the records' URL and for nothing
else: the URL is a hidden argument, so the `+ ` line shows `<zone>` in its place, and
it is in no result. Nothing of Cloudflare's answer is printed: every sentence is fixed
text with the arguments in it, and what differs in a record is said in a fixed
vocabulary. A record whose comment is `aleogr:<another project's name>` is the record
of that project: the word is `owner` (in place of `comment`), the other project's name
is never printed, and the sentence says the name belongs to that project and that this
project's declaration must change, never that the record be removed."""

import importlib.util
import json
import os
import re
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "dns"
PROVIDER = "cloudflare"
ACTION = "record-describe"
RESULT_MODE = "plan"  # the skill has no mode: its block always says plan


def _zone_module():
    """The module of cloudflare_zone-describe, loaded from its file under a name of its
    own (it works under the plugin's command and under the unit tests alike)."""
    name = "aleogr_dns_cloudflare_zone_describe"
    if name not in sys.modules:
        path = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                            "cloudflare_zone_describe.py")
        spec = importlib.util.spec_from_file_location(name, path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[name] = module
        spec.loader.exec_module(module)
    return sys.modules[name]


Z = _zone_module()

# A project's name, by the rule of project names. Matched in full.
_PROJECT = re.compile(r"[a-z](?:[a-z0-9-]{0,12}[a-z0-9])?")
_HOST = re.compile(common.HOST_RE)

RECORDS_URL = "https://api.cloudflare.com/client/v4/zones/%s/dns_records"
RECORDS_SHOWN = RECORDS_URL % "<zone>"  # what a `+ ` line shows of the URL

# The states of a host.
MISSING, READY, OTHER = "missing", "ready", "other"
# What differs in a record that is `other`, in this order. `several` stands alone.
DIFFERENCES = ("several", "name", "type", "content", "proxied", "comment", "owner")
_DIFFERENCE_WORDS = {
    "several": "more than one record",
    "name": "another name",
    "type": "another type",
    "content": "another target",
    "proxied": "proxied",
    "comment": "another or no comment",
    "owner": "the comment of another project",
}

READY_LINE = ("%s has the record the tooling makes: a CNAME to ghs.googlehosted.com, not "
              "proxied, marked %s.")
MISSING_LINE = "%s has no DNS record."
OTHER_LINE = ("%s has a DNS record that is not the one the tooling makes (%s). It is left "
              "as it is: look at the record of that name in the DNS zone %s and remove or "
              "change it by hand.")
HOW_OTHER = ("look at the record of the name %s in the DNS zone %s, in Cloudflare's "
             "dashboard, and remove or change it by hand: the tooling makes there a CNAME "
             "to ghs.googlehosted.com, not proxied, with the comment %s, and never changes "
             "a record it finds")
OWNER_LINE = ("%s has the DNS record of another project: the comment of the record names "
              "the project it belongs to, and the name is that project's. It is left as it "
              "is and must not be removed: change the declaration of %s so that it no "
              "longer asks for this name.")
HOW_OWNER = ("the name %s belongs to another project: the comment of its record in the DNS "
             "zone %s names that project. Do not remove or change that record: change the "
             "declaration of %s (the component's name or its address) so that it no longer "
             "asks for this name")
ZONE_ID_FAILED = ("Cloudflare's answer about the zone %s could not be understood. Nothing "
                  "of it is shown.")
RECORDS_REFUSED = ("Cloudflare refused the read of the DNS records of %s with the key "
                   "stored in the secret %s: the token may not read the DNS records of the "
                   "zone %s.")
RECORDS_CURL_FAILED = ("Cloudflare could not be reached: the read of the DNS records of %s "
                       "failed before an answer came. Nothing of the key was shown.")
RECORDS_ANSWER_FAILED = ("Cloudflare's answer about the DNS records of %s could not be "
                         "understood. Nothing of it is shown.")


def split_hosts(text):
    return text.split(",")


def validate(args):
    """None, or the one sentence of the first argument missing or wrong."""
    for key in ("projectId", "secret", "domain", "project", "hosts"):
        if not args.get(key):
            return "%s is missing." % key
    problem = Z._validate(args)
    if problem:
        return problem
    project, domain = args["project"], args["domain"]
    if not _PROJECT.fullmatch(project):
        return ("project is not valid: it must be a project's name, 1 to 14 characters of "
                "a-z, 0-9 and -, starting with a letter and not ending with -.")
    hosts = split_hosts(args["hosts"])
    for host in hosts:
        if not _HOST.fullmatch(host):
            return ("hosts is not valid: each host must be a name in lower case, such as "
                    "%s-dev.%s, and the hosts are separated by one comma." % (project, domain))
        # One label under the domain that begins with `<project>-`, or two, the first a
        # tenant's name and the second exactly the project's own address.
        wrong = common.address_problem(host, project, domain)
        if wrong == "domain":
            return ("hosts is not valid: each host must be one label under %s, such as "
                    "%s-dev.%s." % (domain, project, domain))
        if wrong == "project":
            return ("hosts is not valid: each host must begin with %s-, the name of the "
                    "project." % project)
        if wrong == "tenant":
            return ("hosts is not valid: a host of two labels under %s must have the "
                    "project's own address as its second label, %s."
                    % (domain, common.own_addresses_text(project)))
    if len(set(hosts)) != len(hosts):
        return "hosts is not valid: a host is given twice."
    return None


def outputs(key, hosts=()):
    return {"key": key, "hosts": list(hosts)}


def host_entry(host, state, differs=()):
    entry = {"host": host, "record": state}
    if state == OTHER:
        entry["differs"] = list(differs)
    return entry


def difference_words(differs):
    return ", ".join(_DIFFERENCE_WORDS[d] for d in differs)


def other_item(host, domain, project, differs=()):
    if "owner" in differs:
        return {"item": "record: %s" % host, "reason": "manual",
                "how": HOW_OWNER % (host, domain, project)}
    return {"item": "record: %s" % host, "reason": "manual",
            "how": HOW_OTHER % (host, domain, common.record_comment(project))}


def other_project(comment, project):
    """Whether `comment` is the mark of another project: `aleogr:` and a name by the
    rule of project names (matched in full) that is not `project`."""
    prefix = common.RECORD_COMMENT_PREFIX
    if not isinstance(comment, str) or not comment.startswith(prefix):
        return False
    name = comment[len(prefix):]
    return bool(_PROJECT.fullmatch(name)) and name != project


def record_state(text, host, project):
    """(state, differs) from the body of the records' read of `host`: MISSING, READY or
    OTHER with what differs (words of DIFFERENCES); (None, "refused") when Cloudflare
    answered `"success": false`; (None, "answer") for anything that is not what
    Cloudflare gives."""
    try:
        data = json.loads(text)
    except ValueError:
        return None, "answer"
    if not isinstance(data, dict):
        return None, "answer"
    success = data.get("success")
    if success is False:
        return None, "refused"
    result = data.get("result")
    if success is not True or not isinstance(result, list):
        return None, "answer"
    if not all(isinstance(r, dict) for r in result):
        return None, "answer"
    if not result:
        return MISSING, []
    if len(result) > 1:
        return OTHER, ["several"]
    record = result[0]
    differs = []
    if record.get("name") != host:
        differs.append("name")
    if record.get("type") != common.RECORD_TYPE:
        differs.append("type")
    if record.get("content") not in (common.RECORD_CONTENT, common.RECORD_CONTENT + "."):
        differs.append("content")
    if record.get("proxied") is not False:
        differs.append("proxied")
    if record.get("comment") != common.record_comment(project):
        differs.append("owner" if other_project(record.get("comment"), project)
                       else "comment")
    return (OTHER, differs) if differs else (READY, [])


def records_read(zone_id, host):
    """The read of the records at `host`, its URL hidden (the zone's id is in no `+ `
    line)."""
    url = RECORDS_URL % zone_id + "?name=" + host
    return ["curl"] + list(common.CURL_GET) + [
        common.Hidden(url, RECORDS_SHOWN + "?name=" + host)]


def read_record(ctx, zone, host, args):
    """(state, differs, None) of `host`, or (None, [], the sentence of a read that
    failed)."""
    c = ctx.read(records_read(zone.zone_id, host), bearer=zone.key)
    if not c.ok:
        return None, [], RECORDS_CURL_FAILED % host
    state, more = record_state(c.out, host, args["project"])
    if state is None:
        if more == "refused":
            return None, [], RECORDS_REFUSED % (host, args["secret"], args["domain"])
        return None, [], RECORDS_ANSWER_FAILED % host
    return state, more, None


def read_zone(ctx, args):
    """(zone, None) when the key is accepted for the zone and its id was given, or
    (None, the Result that ends the run): the states and sentences of
    cloudflare_zone-describe, no host read."""
    zone = Z.read_zone(ctx, args["projectId"], args["secret"], args["domain"])
    if zone.state is None:
        return None, ctx.failed(zone.line, outputs(None))
    if zone.state != "ready":
        return None, ctx.result("unchanged", outputs(zone.state), lines=[zone.line])
    if zone.zone_id is None:
        return None, ctx.failed(ZONE_ID_FAILED % args["domain"], outputs(None))
    return zone, None


def state_line(host, state, differs, args):
    if state == READY:
        return READY_LINE % (host, common.record_comment(args["project"]))
    if state == MISSING:
        return MISSING_LINE % host
    if "owner" in differs:
        return OWNER_LINE % (host, args["project"])
    return OTHER_LINE % (host, difference_words(differs), args["domain"])


def run(args, ctx):
    problem = validate(args)
    if problem:
        return ctx.failed(problem, outputs(None))
    zone, ended = read_zone(ctx, args)
    if ended is not None:
        return ended
    entries, lines = [], []
    for host in split_hosts(args["hosts"]):
        state, differs, failure = read_record(ctx, zone, host, args)
        if failure:
            return ctx.failed(failure, outputs("ready"))
        entries.append(host_entry(host, state, differs))
        lines.append(state_line(host, state, differs, args))
    return ctx.result("unchanged", outputs("ready", entries), lines=lines)

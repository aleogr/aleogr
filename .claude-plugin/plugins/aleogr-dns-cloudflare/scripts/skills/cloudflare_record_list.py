"""cloudflare_record-list: the DNS records of the zone that carry a project's mark, the
comment `aleogr:<project>`, each with its name and its type. Read-only.

The rules are this module's, pinned by its unit tests
(tests/unit/test_cloudflare_record_list.py) and its scenarios (record-list-*).

The key and the zone are read once, by the one function of cloudflare_zone-describe
(read_zone), with its states and its sentences; then one read, the zone's records
filtered by that comment, one page of 100 (common.records_of_url). The filter is asked
of Cloudflare and never trusted: only the records whose comment is exactly
`aleogr:<project>` are kept, of any type, so a filter that Cloudflare ignores gives the
same list. The read is `failed`, with `records` null and never a shorter list, when the
answer says or may hide that the zone has more records than the page holds, and when a
kept record's name is not a host name under the domain or its type is not a record
type's word.

Whether Cloudflare filters by `comment.exact`, and what it says of its pages, was not
seen when this was written: a different real answer is a failed read, never a list this
tooling made up.

The key is never read here (no `.value` of it), never printed and never in a result.
The zone's id is needed for the records' URL and for nothing else: the URL is a hidden
argument, so the `+ ` line shows `<zone>` in its place, and it is in no result. Nothing
of Cloudflare's answer is printed but the names and the types that passed the patterns:
every sentence is fixed text with the arguments in it."""

import importlib.util
import json
import os
import re
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "dns"
PROVIDER = "cloudflare"
ACTION = "record-list"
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
# A record type's word, as Cloudflare writes it (CNAME, A, AAAA, TXT, ...). Matched in full.
_TYPE = re.compile(r"[A-Z][A-Z0-9]{0,15}")

RECORDS_SHOWN = "https://api.cloudflare.com/client/v4/zones/<zone>/dns_records"

# Why the records' read gave no list.
WHY_CURL, WHY_REFUSED, WHY_ANSWER, WHY_MORE, WHY_NAME = ("curl", "refused", "answer", "more",
                                                         "name")

PROJECT_FORM = ("project is not valid: it must be a project's name, 1 to 14 characters of "
                "a-z, 0-9 and -, starting with a letter and not ending with -.")
RECORD_LINE = "%s has a DNS record of type %s marked %s."
NONE_LINE = "No DNS record of the zone %s is marked %s."
ZONE_ID_FAILED = ("Cloudflare's answer about the zone %s could not be understood. Nothing "
                  "of it is shown.")
RECORDS_REFUSED = ("Cloudflare refused the read of the DNS records marked %s with the key "
                   "stored in the secret %s: the token may not read the DNS records of the "
                   "zone %s.")
RECORDS_CURL_FAILED = ("Cloudflare could not be reached: the read of the DNS records "
                       "marked %s failed before an answer came. Nothing of the key was "
                       "shown.")
RECORDS_ANSWER_FAILED = ("Cloudflare's answer about the DNS records marked %s could not be "
                         "understood. Nothing of it is shown.")
RECORDS_MORE = ("The zone %s has, or may have, more DNS records than one read of %d "
                "shows: the records marked %s cannot all be seen, so none is listed.")
RECORDS_NAME = ("A DNS record marked %s has a name that is not a host name under %s, or a "
                "type this tooling does not know: the records are not listed. Look at the "
                "records with that comment in the DNS zone %s.")


def validate(args):
    """None, or the one sentence of the first argument missing or wrong."""
    for key in ("projectId", "secret", "domain", "project"):
        if not args.get(key):
            return "%s is missing." % key
    problem = Z._validate(args)
    if problem:
        return problem
    if not _PROJECT.fullmatch(args["project"]):
        return PROJECT_FORM
    return None


def outputs(key, records=()):
    """`records` is a list (empty when the key is not ready: none was read), or None for
    a read that failed: nothing is known of the records."""
    return {"key": key,
            "records": None if records is None else [{"name": n, "type": t}
                                                     for n, t in records]}


def _count(value):
    """`value` as a count: a whole number that is not negative (never a boolean)."""
    return isinstance(value, int) and not isinstance(value, bool) and value >= 0


def more_than_the_page(data, result):
    """Whether the answer says, or may hide, that there are more records than `result`
    holds. With `result_info`: `total_count` over the page's size (its own `per_page`,
    and never over the 100 asked for) or over the records given, or `total_pages` over
    one; a count that is not a count. Without `result_info`, or with none of its two
    counts: a page that is full (100 records or more) may be one of several."""
    info = data.get("result_info")
    if info is not None and not isinstance(info, dict):
        return True
    info = info or {}
    total, pages, per_page = info.get("total_count"), info.get("total_pages"), info.get(
        "per_page")
    if total is None and pages is None:
        return len(result) >= common.RECORDS_PER_PAGE
    for value in (total, pages, per_page):
        if value is not None and not _count(value):
            return True
    if pages is not None and pages > 1:
        return True
    if total is not None:
        page = common.RECORDS_PER_PAGE
        if per_page is not None:
            page = min(page, per_page)
        if total > page or total > len(result):
            return True
    return False


def records_of(text, project, domain):
    """(records, None) from the body of the read: [(name, type), ...] of the records
    whose comment is exactly the project's mark, sorted by name then type; or (None,
    why): WHY_REFUSED (`"success": false`), WHY_ANSWER (not what Cloudflare gives),
    WHY_MORE (more records than the page holds) or WHY_NAME (a kept record whose name
    is not a host name under the domain, or whose type is no type's word)."""
    try:
        data = json.loads(text)
    except ValueError:
        return None, WHY_ANSWER
    if not isinstance(data, dict):
        return None, WHY_ANSWER
    success = data.get("success")
    if success is False:
        return None, WHY_REFUSED
    result = data.get("result")
    if success is not True or not isinstance(result, list):
        return None, WHY_ANSWER
    if not all(isinstance(r, dict) for r in result):
        return None, WHY_ANSWER
    if more_than_the_page(data, result):
        return None, WHY_MORE
    mark = common.record_comment(project)
    kept = []
    for record in result:
        comment = record.get("comment")
        if not isinstance(comment, str) or comment != mark:
            continue
        name, kind = record.get("name"), record.get("type")
        if (not isinstance(name, str) or not _HOST.fullmatch(name)
                or not name.endswith("." + domain)):
            return None, WHY_NAME
        if not isinstance(kind, str) or not _TYPE.fullmatch(kind):
            return None, WHY_NAME
        kept.append((name, kind))
    return sorted(kept), None


def records_read(zone_id, project):
    """The one read of the records marked for `project`, its URL hidden (the zone's id
    is in no `+ ` line)."""
    url = common.records_of_url(zone_id, project)
    return ["curl"] + list(common.CURL_GET) + [
        common.Hidden(url, RECORDS_SHOWN + url.partition("/dns_records")[2])]


def failure_line(why, args):
    mark = common.record_comment(args["project"])
    if why == WHY_CURL:
        return RECORDS_CURL_FAILED % mark
    if why == WHY_REFUSED:
        return RECORDS_REFUSED % (mark, args["secret"], args["domain"])
    if why == WHY_MORE:
        return RECORDS_MORE % (args["domain"], common.RECORDS_PER_PAGE, mark)
    if why == WHY_NAME:
        return RECORDS_NAME % (mark, args["domain"], args["domain"])
    return RECORDS_ANSWER_FAILED % mark


def read_records(ctx, zone, args):
    """(records, None), or (None, the sentence of a read that failed)."""
    c = ctx.read(records_read(zone.zone_id, args["project"]), bearer=zone.key)
    if not c.ok:
        return None, failure_line(WHY_CURL, args)
    records, why = records_of(c.out, args["project"], args["domain"])
    if records is None:
        return None, failure_line(why, args)
    return records, None


def run(args, ctx):
    problem = validate(args)
    if problem:
        return ctx.failed(problem, outputs(None, None))
    zone = Z.read_zone(ctx, args["projectId"], args["secret"], args["domain"])
    if zone.state is None:
        return ctx.failed(zone.line, outputs(None, None))
    if zone.state != "ready":
        return ctx.result("unchanged", outputs(zone.state), lines=[zone.line])
    if zone.zone_id is None:
        return ctx.failed(ZONE_ID_FAILED % args["domain"], outputs(None, None))
    records, failure = read_records(ctx, zone, args)
    if failure:
        return ctx.failed(failure, outputs("ready", None))
    mark = common.record_comment(args["project"])
    lines = [RECORD_LINE % (name, kind, mark) for name, kind in records] or [
        NONE_LINE % (args["domain"], mark)]
    return ctx.result("unchanged", outputs("ready", records), lines=lines)

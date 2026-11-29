"""cloudflare_zone-describe: whether the DNS key is stored, is accepted by Cloudflare and
reaches the zone of the domain. Read-only.

The rules are this module's, pinned by its unit tests
(tests/unit/test_cloudflare_zone_describe.py) and its scenarios (zone-describe-*).

Two reads, in this order: the key, from Secret Manager, held as a hidden value
(ctx.read_secret), then the zones of the domain's name, at Cloudflare, with the key on
curl's standard input (bearer=). The key is never read here (no `.value`), never printed
and never in a result. Nothing of Cloudflare's answer is printed either: not the zone's
id, not an error's message. Every sentence is fixed text with the arguments in it."""

import json
import re

import aleogr_common as common

FAMILY = "dns"
PROVIDER = "cloudflare"
ACTION = "zone-describe"
RESULT_MODE = "plan"  # the skill has no mode: its block always says plan

# Each is matched in full (fullmatch): `$` would let a final newline through.
_PROJECT_ID = re.compile(r"[a-z][a-z0-9-]{4,28}[a-z0-9]")
_SECRET = re.compile(r"[a-z][a-z0-9-]{0,62}")
# A DNS name, lower case: labels of a-z, 0-9 and -, not starting or ending with -, and a
# last label of letters only. Stricter than the shape the allowlist accepts for the URL.
_DOMAIN = re.compile(r"(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}")
_DOMAIN_MAX = 253

ZONES_URL = "https://api.cloudflare.com/client/v4/zones?name=%s"

READY = "The DNS key is stored and Cloudflare accepts it for the zone %s."
NOT_STORED = ("The DNS key is not stored: the secret %s of the project %s is missing or "
              "has no enabled version.")
NOT_A_TOKEN = ("The value stored in the secret %s is not a Cloudflare token: a token is "
               "20 to 200 letters, digits, _ and -, with nothing else. Store the token "
               "again, as a new version of the secret.")
KEY_REFUSED = ("Cloudflare refused the read of the zone %s with the key stored in the "
               "secret %s: the token is not valid, or it may not read zones.")
NO_ZONE = ("Cloudflare accepts the key stored in the secret %s but shows it no zone named "
           "%s: the token does not reach that zone, or the zone is not in the account.")
SECRET_FAILED = ("The secret %s of the project %s could not be read. Check that the "
                 "active gcloud account is signed in and may read the secret's value.")
CURL_FAILED = ("Cloudflare could not be reached: the read of the zone %s failed before an "
               "answer came. Nothing of the key was shown.")
ANSWER_FAILED = ("Cloudflare's answer about the zone %s could not be understood. Nothing "
                 "of it is shown.")


def _outputs(key):
    return {"key": key}


def _validate(args):
    for key in ("projectId", "secret", "domain"):
        if not args.get(key):
            return "%s is missing." % key
    if not _PROJECT_ID.fullmatch(args["projectId"]):
        return ("projectId is not valid: it must have 6 to 30 characters of a-z, 0-9 and -, "
                "start with a letter and not end with -.")
    if not _SECRET.fullmatch(args["secret"]):
        return ("secret is not valid: it must be lowercase letters, digits and -, start "
                "with a letter, at most 63 characters.")
    if len(args["domain"]) > _DOMAIN_MAX or not _DOMAIN.fullmatch(args["domain"]):
        return ("domain is not valid: it must be a domain name in lower case, such as "
                "example.dev.")
    return None


def _not_stored(text):
    """Whether gcloud's error text says there is no value to read: the secret or its
    latest version is missing, the latest version is disabled or destroyed, or the
    Secret Manager API is off in the project (then no secret was ever made there)."""
    if "NOT_FOUND" in text or "has no versions" in text:
        return True
    if "FAILED_PRECONDITION" in text and re.search(r"(?i)\b(disabled|destroyed)\b", text):
        return True
    return "SERVICE_DISABLED" in text or "has not been used" in text


def _zone(text, domain):
    """(state, id) from the body of the zones read: the state is `ready`, `refused-key`,
    `refused-zone` or None (an answer that is not what Cloudflare gives); the id is the
    zone's, only for `ready` and only when it has the form of one (otherwise None). The
    id is for the modules that read the zone's records: it is in no output."""
    try:
        data = json.loads(text)
    except ValueError:
        return None, None
    if not isinstance(data, dict):
        return None, None
    success = data.get("success")
    if success is False:
        return "refused-key", None
    result = data.get("result")
    if success is not True or not isinstance(result, list):
        return None, None
    if not result:
        return "refused-zone", None
    if len(result) == 1 and isinstance(result[0], dict) and result[0].get("name") == domain:
        zone_id = result[0].get("id")
        if not isinstance(zone_id, str) or not re.fullmatch(common.ZONE_ID_RE, zone_id):
            zone_id = None
        return "ready", zone_id
    return None, None


def _zone_state(text, domain):
    """`ready`, `refused-key`, `refused-zone` or None (an answer that is not what
    Cloudflare gives) from the body of the zones read."""
    return _zone(text, domain)[0]


class Zone(object):
    """What the two reads gave: `state` is `ready`, `not stored`, `refused` or None (the
    run failed); `line` the one sentence of that state; `key` (the hidden key) and
    `zone_id` (plain text, never to be printed: None when Cloudflare gave none of the
    form) only for `ready`."""

    def __init__(self, state, line, key=None, zone_id=None):
        self.state, self.line, self.key, self.zone_id = state, line, key, zone_id


def read_zone(ctx, project_id, secret, domain):
    """The key, then the zone of `domain` with it: a Zone. The record skills of this
    plugin read the key and the zone through this one function."""
    # Step 1: the key, hidden.
    c, key = ctx.read_secret(["gcloud", "secrets", "versions", "access", "latest",
                              "--secret=%s" % secret, "--project=%s" % project_id])
    if not c.ok or key is None:
        if _not_stored(c.text):
            return Zone("not stored", NOT_STORED % (secret, project_id))
        return Zone(None, SECRET_FAILED % (secret, project_id))
    if common.key_refusal(key):
        return Zone("refused", NOT_A_TOKEN % secret)

    # Step 2: the zones of that name, with the key.
    c = ctx.read(["curl"] + list(common.CURL_GET) + [ZONES_URL % domain], bearer=key)
    if not c.ok:
        return Zone(None, CURL_FAILED % domain)
    state, zone_id = _zone(c.out, domain)
    if state == "ready":
        return Zone("ready", READY % domain, key, zone_id)
    if state == "refused-key":
        return Zone("refused", KEY_REFUSED % (domain, secret))
    if state == "refused-zone":
        return Zone("refused", NO_ZONE % (secret, domain))
    return Zone(None, ANSWER_FAILED % domain)


def run(args, ctx):
    problem = _validate(args)
    if problem:
        return ctx.failed(problem, _outputs(None))
    zone = read_zone(ctx, args["projectId"], args["secret"], args["domain"])
    if zone.state is None:
        return ctx.failed(zone.line, _outputs(None))
    return ctx.result("unchanged", _outputs(zone.state), lines=[zone.line])

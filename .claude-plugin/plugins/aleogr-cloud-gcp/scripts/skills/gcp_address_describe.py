"""gcp_address-describe: whether each address of a project is mapped to its Cloud Run
service (a domain mapping), and whether that mapping is ready. Read-only.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_address_describe.py) and its scenarios (address-describe-*). One
read per host, in the argument's order: `gcloud beta run domain-mappings describe`. Per
host: `missing` (no mapping of that name in the region), `ready` (mapped to the service
given, the condition `Ready` `True`), `refused` (mapped to it, the condition `Ready`
`False`: Google marked the mapping as failed, as it does for a name in use elsewhere;
never `waiting`), `waiting` (mapped to it, `Ready` `Unknown` or absent: the DNS record
or the certificate is not there yet) or `other` (mapped to another service). Only the
condition `Ready` decides: `CertificateProvisioned` and `DomainRoutable` are not read,
and no condition's reason or message is kept. A read that fails for any other reason
ends the whole result `failed`; `missing` is only gcloud's own wordings of a domain
mapping that is not there (not_found).

Every host is an address of the project given: one label under `domain`, beginning with
`<project>-`, or a tenant's name before the project's own address
(`<tenant>.<project>-<environment>.<domain>`, the environment `dev`, `hom` or `prd`, and
the one of `projectId` when that is the GCP project of an environment of the project),
and its service begins with `<project>-` too (the rule of cloudflare_record-describe for
the same hosts).

Nothing of what gcloud answers is printed: not its error text, not the name of another
service, not a condition's message, not the record Google asks for. The answer and the
block hold the hosts and the services of the arguments, and nothing else.

gcp_address-setup uses validate(), parse_addresses(), read_state() and the sentences of
this module."""

import json
import re

import aleogr_common as common

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "address-describe"
RESULT_MODE = "plan"  # the skill has no mode: its block always says plan

REQUIRED = ("projectId", "region", "project", "domain", "addresses")

# Matched in full (fullmatch): a `$` would let a final newline through.
_PROJECT_ID = re.compile(r"[a-z][a-z0-9-]{4,28}[a-z0-9]")
_REGION = re.compile(r"[a-z]+(?:-[a-z]+)+[0-9]+")
# The patterns of the shared module: the ones its allowlists hold the commands to.
_HOST = re.compile(common.HOST_RE)
_SERVICE = common.SERVICE_ARG.re
# A project's name, by the rule of project names, and the owner's domain, by the rule of
# cloudflare_zone-describe. Matched in full.
_PROJECT = re.compile(r"[a-z](?:[a-z0-9-]{0,12}[a-z0-9])?")
_DOMAIN = re.compile(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}"
                     r"[a-z0-9])?)*\.[a-z]{2,63}")
_DOMAIN_MAX = 253

MISSING = "missing"
READY = "ready"
WAITING = "waiting"
REFUSED = "refused"
OTHER = "other"
STATES = (MISSING, READY, WAITING, REFUSED, OTHER)
# The states of a host whose mapping is the one wanted and needs nothing done by hand.
MAPPED = (READY, WAITING)

# Why a read gave no state.
WHY_READ = "read"
WHY_BETA = "beta"

ADDRESSES_FORM = ("addresses must be <host>=<service> pairs separated by , with no empty "
                  "pair.")
HOST_FORM = ("address %d has a host that is not an address this tooling maps: lowercase "
             "letters, digits and hyphens, at least three labels, starting with a letter.")
SERVICE_FORM = ("address %d has a service whose name does not have 6 to 30 lowercase "
                "letters, digits and hyphens, starting with a letter and not ending with a "
                "hyphen.")
HOST_TWICE = "the host %s is given twice."
PROJECT_FORM = ("project is not valid: it must be a project's name, 1 to 14 characters of "
                "a-z, 0-9 and -, starting with a letter and not ending with -.")
DOMAIN_FORM = ("domain is not valid: it must be a domain name in lower case, such as "
               "example.dev.")
HOST_DOMAIN = "address %d has a host that is not one label under %s, such as %s-dev.%s."
HOST_PROJECT = "address %d has a host that does not begin with %s-, the name of the project."
HOST_TENANT = ("address %d has a host of two labels under %s whose second label is not the "
               "project's own address, %s.")
SERVICE_PROJECT = ("address %d has a service that does not begin with %s-, the name of the "
                   "project.")
UNUSABLE = "address %d cannot be read by this tooling: its read is not one it may run."

MISSING_LINE = "The address %s has no mapping in %s."
READY_LINE = "The address %s is mapped to the service %s and is ready."
WAITING_LINE = ("The address %s is mapped to the service %s and is not ready yet: it waits "
                "for its DNS record or for its certificate.")
OTHER_LINE = "The address %s is mapped to another service, not to %s."
REFUSED_LINE = ("Google refused the mapping of the address %s to the service %s: the name "
                "may be in use by another project or by another mapping. The mapping stays "
                "there, serves nothing, and is removed by hand.")
# The command the owner runs by hand: printed as text, never built as a command and
# never run by this tooling.
DELETE_BY_HAND = "gcloud beta run domain-mappings delete --domain=%s --region=%s --project=%s"
REFUSED_COMMAND = "The owner runs, by hand: %s"
REFUSED_HOW = ("Google refused the mapping of %s (the name may be in use by another project "
               "or by another mapping): find where the name is mapped, remove this mapping "
               "by hand (%s), %s")
AGAIN = "then run gcp_address-describe again with the same arguments"
READ_FAILED = ("The mapping of the address %s could not be read in %s. Check that the "
               "Cloud Run API is enabled there and that the active gcloud account is signed "
               "in and may read its domain mappings.")
BETA_MISSING = ("The beta commands of gcloud are not installed on this machine, and the "
                "domain mappings are read with them. Run gcloud components install beta, "
                "then run this again.")


def describe_command(project_id, region, host):
    return ["gcloud", "beta", "run", "domain-mappings", "describe", "--domain=%s" % host,
            "--region=%s" % region, "--project=%s" % project_id, "--format=json"]


def parse_addresses(raw):
    """(pairs, problems): pairs is [(host, service), ...] in the argument's order."""
    pairs, problems = [], []
    entries = raw.split(",")
    if any(entry == "" for entry in entries):
        return [], [ADDRESSES_FORM]
    seen = set()
    for n, entry in enumerate(entries, 1):
        host, eq, service = entry.partition("=")
        if not eq or not host or not service:
            problems.append(ADDRESSES_FORM)
            return [], problems
        if not _HOST.fullmatch(host):
            problems.append(HOST_FORM % n)
            continue
        if not _SERVICE.fullmatch(service):
            problems.append(SERVICE_FORM % n)
            continue
        if host in seen:
            sentence = HOST_TWICE % host
            if sentence not in problems:
                problems.append(sentence)
            continue
        seen.add(host)
        pairs.append((host, service))
    return pairs, problems


def delete_by_hand(project_id, region, host):
    """The text of the command that removes the mapping of `host`, for the owner."""
    return DELETE_BY_HAND % (host, region, project_id)


def project_problems(pairs, project, domain, project_id=None):
    """The sentences of the pairs that are not an address of `project` under `domain`:
    the host is one label under the domain that begins with `<project>-`, or two, the
    first a tenant's name and the second exactly the project's own address,
    `<project>-<environment>` (common.address_problem; the environment is the one of
    `project_id` when that is the GCP project of an environment of the project, as the
    create's guard requires), and the service begins with `<project>-`."""
    problems = []
    environment = common.environment_of(project_id, project)
    for n, (host, service) in enumerate(pairs, 1):
        wrong = common.address_problem(host, project, domain, environment)
        if wrong == "domain":
            problems.append(HOST_DOMAIN % (n, domain, project, domain))
        elif wrong == "project":
            problems.append(HOST_PROJECT % (n, project))
        elif wrong == "tenant":
            problems.append(HOST_TENANT % (
                n, domain, common.own_addresses_text(project, environment)))
        elif not service.startswith(project + "-"):
            problems.append(SERVICE_PROJECT % (n, project))
    return problems


def validate(args):
    """(problems, pairs): the sentences of every rule broken, one per line."""
    problems = []
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    project_id = args.get("projectId") or ""
    region = args.get("region") or ""
    project = args.get("project") or ""
    domain = args.get("domain") or ""
    ids_ok = True
    names_ok = bool(project and domain)
    if project and not _PROJECT.fullmatch(project):
        problems.append(PROJECT_FORM)
        names_ok = False
    if domain and (len(domain) > _DOMAIN_MAX or not _DOMAIN.fullmatch(domain)):
        problems.append(DOMAIN_FORM)
        names_ok = False
    if project_id and not _PROJECT_ID.fullmatch(project_id):
        problems.append("projectId is not a GCP project id.")
        ids_ok = False
    if region and not _REGION.fullmatch(region):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
        ids_ok = False
    pairs = []
    if args.get("addresses"):
        pairs, found = parse_addresses(args["addresses"])
        problems.extend(found)
        if not found and names_ok:
            problems.extend(project_problems(pairs, project, domain, project_id))
    if not problems and ids_ok:
        for n, (host, _service) in enumerate(pairs, 1):
            if common.read_refusal(describe_command(project_id, region, host)):
                problems.append(UNUSABLE % n)
    return problems, pairs


def beta_missing(text):
    """True when gcloud's text says its beta command group is not installed."""
    return ("command group installed" in text
            or "installation of components: [beta]" in text
            or "gcloud components install beta" in text
            or "Invalid choice: 'beta'" in text)


def not_found(text):
    """True when gcloud's error text says there is no domain mapping of that name: its
    own two wordings, each of which names the domain mapping. The API's (`NOT_FOUND:
    Resource '<host>' of kind 'DOMAIN_MAPPING' ... does not exist.`) and the command's
    (`Cannot find domain mapping for domain name [<host>]`). A bare `NOT_FOUND` or
    `does not exist` about anything else (a project, a region, an API) is not this."""
    if "Cannot find domain mapping" in text:
        return True
    return "DOMAIN_MAPPING" in text and ("NOT_FOUND" in text or "does not exist" in text)


def _json(text):
    try:
        return json.loads(text)
    except ValueError:
        return None


def _ready_state(data):
    """READY, REFUSED or WAITING by the condition `Ready` alone: `True` is ready,
    `False` is refused (Google marked the mapping as failed; when two `Ready`
    conditions disagree, `False` wins), and `Unknown`, no status, no such condition or
    no conditions at all is waiting. No other condition is read, and no reason."""
    status = data.get("status")
    conditions = status.get("conditions") if isinstance(status, dict) else None
    found = [c.get("status") for c in (conditions if isinstance(conditions, list) else [])
             if isinstance(c, dict) and c.get("type") == "Ready"]
    if any(s == "False" or s is False for s in found):
        return REFUSED
    if any(s == "True" or s is True for s in found):
        return READY
    return WAITING


def read_state(ctx, project_id, region, host, service):
    """(state, why) of the mapping of `host`: state is MISSING, READY, WAITING, REFUSED
    or OTHER, with why None; or None, with why WHY_BETA (gcloud has no beta commands) or WHY_READ
    (the read failed, or its answer is not a mapping of that host)."""
    c = ctx.read(describe_command(project_id, region, host))
    if not c.ok:
        text = c.text
        if beta_missing(text):
            return None, WHY_BETA
        if "PERMISSION_DENIED" in text:
            return None, WHY_READ
        if not_found(text):
            return MISSING, None
        return None, WHY_READ
    data = _json(c.out)
    if not isinstance(data, dict):
        return None, WHY_READ
    metadata = data.get("metadata")
    name = metadata.get("name") if isinstance(metadata, dict) else None
    if name is not None and name != host:
        return None, WHY_READ
    spec = data.get("spec")
    route = spec.get("routeName") if isinstance(spec, dict) else None
    if not isinstance(route, str) or not route:
        return None, WHY_READ
    if route != service:
        return OTHER, None
    return _ready_state(data), None


def state_line(state, project_id, host, service):
    """The sentence of a state that was read."""
    if state == REFUSED:
        return REFUSED_LINE % (host, service)
    if state == MISSING:
        return MISSING_LINE % (host, project_id)
    if state == READY:
        return READY_LINE % (host, service)
    if state == WAITING:
        return WAITING_LINE % (host, service)
    return OTHER_LINE % (host, service)


def failure_line(why, project_id, host):
    """The sentence of a read that gave no state."""
    return BETA_MISSING if why == WHY_BETA else READ_FAILED % (host, project_id)


def resource(project_id, region, host):
    return {"type": "domain-mapping", "id": "%s/%s/%s" % (project_id, region, host),
            "name": host, "labels": {}}


def outputs(items=()):
    """The outputs of a list of (host, service, state)."""
    o = {"addresses": [{"host": h, "service": s, "state": state} for h, s, state in items]}
    for word in STATES:
        o[word] = [h for h, _s, state in items if state == word]
    return o


def failed_outputs(why=None):
    o = outputs()
    if why == WHY_BETA:
        o["betaMissing"] = True  # only when gcloud has no beta commands
    return o


def refused_item(project_id, region, host, again):
    """The item of a mapping Google refused: what the owner does by hand."""
    return {"item": host, "reason": REFUSED,
            "how": REFUSED_HOW % (host, delete_by_hand(project_id, region, host), again)}


def run(args, ctx):
    problems, pairs = validate(args)
    if problems:
        return ctx.failed(problems, failed_outputs())
    project_id, region = args["projectId"], args["region"]
    items, resources, lines, pending = [], [], [], []
    for host, service in pairs:
        state, why = read_state(ctx, project_id, region, host, service)
        if state is None:
            return ctx.failed(failure_line(why, project_id, host), failed_outputs(why))
        items.append((host, service, state))
        if state in MAPPED:
            resources.append(resource(project_id, region, host))
        lines.append(state_line(state, project_id, host, service))
        if state == REFUSED:
            lines.append(REFUSED_COMMAND % delete_by_hand(project_id, region, host))
            pending.append(refused_item(project_id, region, host, AGAIN))
    return ctx.result("unchanged", outputs(items), resources=resources, pending=pending,
                      lines=lines)

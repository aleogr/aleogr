"""gcp_address-list: every domain mapping of a GCP project in a region, each with the
Cloud Run service it reaches. Read-only.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_address_list.py) and its scenarios (address-list-*). One read:
`gcloud beta run domain-mappings list`. Its answer must be a JSON list of objects, each
with `metadata.name` (the host, by the strict pattern of the shared module) and
`spec.routeName` (the service, a text that is not empty); an empty list is a project with no mapping. A
mapping whose service is not a name this tooling gives a service (one made by hand, to
a service of another name) is still listed, with its host and `service` null: the name
is not kept, and one such mapping does not hide the others. Anything else ends the
result `failed`, with `mappings` null and never an empty list: an answer that is not
JSON or not a list, an object without those two fields, a host outside the pattern, a
service that is not a text or is empty, a host twice, a read that exits with an error, the beta
commands of gcloud not installed.

What gcloud really answers to this read was not seen when this was written: the shape
above is the one `describe` gives for one mapping. A different real answer is a failed
read, never a list this tooling made up.

Nothing of what gcloud answers is printed but the hosts and the services that passed
the patterns (a service outside its pattern is never printed): not its error text, not a condition, not the record Google asks for. No
mapping is judged here (ready, waiting, refused): gcp_address-describe does that, per
host."""

import importlib.util
import json
import os
import sys

import aleogr_common as common

sys.dont_write_bytecode = True

FAMILY = "cloud"
PROVIDER = "gcp"
ACTION = "address-list"
RESULT_MODE = "plan"  # the skill has no mode: its block always says plan

REQUIRED = ("projectId", "region")


def _sibling(name):
    """The module `name` of this plugin, loaded from its file under a name of its own
    (it works under the plugin's command and under the unit tests alike)."""
    key = "aleogr_cloud_%s" % name
    if key not in sys.modules:
        path = os.path.join(os.path.dirname(os.path.abspath(__file__)), name + ".py")
        spec = importlib.util.spec_from_file_location(key, path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[key] = module
        spec.loader.exec_module(module)
    return sys.modules[key]


# The patterns, the sentence of the beta commands and its test are gcp_address-describe's.
D = _sibling("gcp_address_describe")

# Why the read gave no list.
WHY_READ = D.WHY_READ
WHY_BETA = D.WHY_BETA
WHY_ANSWER = "answer"

UNUSABLE = "the mappings cannot be read by this tooling: the read is not one it may run."
NONE_LINE = "%s has no domain mapping in %s."
MAPPING_LINE = "The address %s is mapped to the service %s."
# A service whose name is outside the pattern: the name is not shown.
FOREIGN_LINE = ("The address %s is mapped to a service whose name is not one this tooling "
                "gives a service.")
READ_FAILED = ("The domain mappings of %s could not be read in %s. Check that the Cloud "
               "Run API is enabled there and that the active gcloud account is signed in "
               "and may read its domain mappings.")
ANSWER_FAILED = ("The answer about the domain mappings of %s in %s could not be "
                 "understood. Nothing of it is shown.")
BETA_MISSING = D.BETA_MISSING


def list_command(project_id, region):
    return ["gcloud", "beta", "run", "domain-mappings", "list", "--region=%s" % region,
            "--project=%s" % project_id, "--format=json"]


def validate(args):
    """The sentences of every rule broken, one per line."""
    problems = []
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    project_id = args.get("projectId") or ""
    region = args.get("region") or ""
    if project_id and not D._PROJECT_ID.fullmatch(project_id):
        problems.append("projectId is not a GCP project id.")
    if region and not D._REGION.fullmatch(region):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
    if not problems and common.read_refusal(list_command(project_id, region)):
        problems.append(UNUSABLE)
    return problems


def parse_mappings(text):
    """[(host, service), ...] sorted by host, from the read's standard output; None for
    anything that is not a JSON list of mappings, each with a host by the pattern of the
    shared module and a service that is a text, no host twice. The service is None when
    its name is outside the pattern of a service's name (a mapping made by hand)."""
    try:
        data = json.loads(text)
    except ValueError:
        return None
    if not isinstance(data, list):
        return None
    found = {}
    for item in data:
        if not isinstance(item, dict):
            return None
        metadata, spec = item.get("metadata"), item.get("spec")
        host = metadata.get("name") if isinstance(metadata, dict) else None
        service = spec.get("routeName") if isinstance(spec, dict) else None
        if not isinstance(host, str) or not D._HOST.fullmatch(host):
            return None
        if not isinstance(service, str) or not service:
            return None
        if host in found:
            return None
        found[host] = service if D._SERVICE.fullmatch(service) else None
    return sorted(found.items())


def read_mappings(ctx, project_id, region):
    """(mappings, None): [(host, service), ...] sorted by host, the service None when
    its name is not one of this tooling's; or (None, why): WHY_BETA
    (gcloud has no beta commands), WHY_READ (the read failed) or WHY_ANSWER (its answer
    is not a list of mappings)."""
    c = ctx.read(list_command(project_id, region))
    if not c.ok:
        return None, (WHY_BETA if D.beta_missing(c.text) else WHY_READ)
    mappings = parse_mappings(c.out)
    if mappings is None:
        return None, WHY_ANSWER
    return mappings, None


def failure_line(why, project_id, region):
    """The sentence of a read that gave no list."""
    if why == WHY_BETA:
        return BETA_MISSING
    if why == WHY_ANSWER:
        return ANSWER_FAILED % (project_id, region)
    return READ_FAILED % (project_id, region)


def outputs(mappings):
    return {"mappings": [{"host": h, "service": s} for h, s in mappings]}


def failed_outputs(why=None):
    """`mappings` is null, never an empty list: nothing is known of the mappings."""
    o = {"mappings": None}
    if why == WHY_BETA:
        o["betaMissing"] = True  # only when gcloud has no beta commands
    return o


def run(args, ctx):
    problems = validate(args)
    if problems:
        return ctx.failed(problems, failed_outputs())
    project_id, region = args["projectId"], args["region"]
    mappings, why = read_mappings(ctx, project_id, region)
    if mappings is None:
        return ctx.failed(failure_line(why, project_id, region), failed_outputs(why))
    lines = [MAPPING_LINE % (host, service) if service is not None else FOREIGN_LINE % host
             for host, service in mappings] or [NONE_LINE % (project_id, region)]
    resources = [D.resource(project_id, region, host) for host, _service in mappings]
    return ctx.result("unchanged", outputs(mappings), resources=resources, lines=lines)

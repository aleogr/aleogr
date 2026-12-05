"""gcp-artifact-registry_images-remove: the images of components taken out of an aleogr
project, removed from the project's repository with every version and tag (mode=apply),
or said (mode=plan, the default); or, with `list=yes`, the images of the repository that
are not a declared component's. Never the image of a declared component.

The rules are this module's, pinned by its unit tests
(tests/unit/test_gcp_artifact_registry_images_remove.py) and its scenarios
(images-remove-*).

1. `projectId` the GCP project of an environment of `project`
   (`aleogr-<environment>-<project>-<random>`), `region` a region's name, `components`
   component names separated by commas (no name twice), `declared` the declared
   components (optional, may be empty). A component named in `declared` is refused:
   a declared component's image is never removed. With `list=yes`, `components` is
   absent or empty and `mode=apply` is refused. Anything else is refused before any
   command runs.
2. One read: `gcloud artifacts packages list --repository=<project> --location=<region>
   --project=<projectId> --format=json`, a JSON list of packages, each named by its bare
   name (what gcloud prints: seen in the real run of 2026-12-05) or by its full
   `projects/.../packages/<package>`. A repository that does not exist (`NOT_FOUND` and
   `Requested entity was not found`) holds no image. Any other failure or an answer not
   understood ends `failed`, and nothing is removed.
3. Per component, `removable` (its package is listed) or `absent`. mode=apply, through
   ctx.write only, the command checked against this skill's allowlist of writes in both
   modes first: `gcloud artifacts packages delete <component> --repository=<project>
   --location=<region> --project=<projectId> --quiet` for each `removable`, in the order
   given, then the list read again, which decides: `removed`, `absent` (gone though its
   delete failed) or `failed` (still listed, or the list not read again).
4. `list=yes`: `undeclaredPackages`, sorted, the packages named as a component and not in
   `declared`; `otherPackages`, sorted, the packages whose name is not a component's
   (never removed by this tooling).
5. The status: `failed` when anything failed; `removed` when an image went; `would-remove`
   in a plan with a `removable`; otherwise `unchanged`."""

import json
import re

import aleogr_common as common

FAMILY = "registry"
PROVIDER = "gcp-artifact-registry"
ACTION = "images-remove"
DEFAULT_MODE = "plan"
WRITES = True  # mode=apply deletes packages, through ctx.write only

SKILL = "gcp-artifact-registry_images-remove"
PLUGIN = "aleogr-registry-gcp-artifact-registry"
COST = {"fixed": False, "notes": "no cost; a removed image no longer takes storage"}

REQUIRED = ("projectId", "project", "region")
ARGUMENTS = REQUIRED + ("components", "declared", "list", "mode")

_PROJECT_ID = re.compile(r"[a-z][a-z0-9-]{4,28}[a-z0-9]")
_PROJECT = re.compile(r"[a-z](?:[a-z0-9-]{0,12}[a-z0-9])?")
_REGION = re.compile(r"[a-z]+(?:-[a-z]+)+[0-9]+")
_PACKAGE = re.compile(
    r"(?:projects/[^/]+/locations/[^/]+/repositories/[^/]+/packages/)?([^/]+)")

REMOVABLE, ABSENT, REMOVED, FAILED = "removable", "absent", "removed", "failed"

READ_FAILED = ("The images of the repository %s could not be read in %s; nothing was changed. "
               "Check that the active gcloud account may read the repository.")
ANSWER_FAILED = ("The answer about the images of the repository %s could not be understood; "
                 "nothing was changed.")
NO_REPOSITORY = "The repository %s does not exist in %s: it holds no image."
ABSENT_LINE = "The image %s is not in the repository %s."
WOULD = ("A run with mode=apply would remove the image %s from the repository %s, with every "
         "version and tag.")
REMOVED_LINE = "Removed the image %s, with every version and tag."
GONE_LINE = ("The image %s is gone, though its delete in this run did not end well: the "
             "repository was read again.")
STILL_LINE = "The image %s is still in the repository after its delete."
NOT_CONFIRMED = ("The delete of the image %s ran, but the repository could not be read again: "
                 "a plan shows the state.")
UNDECLARED_LINE = "The image %s is in the repository %s, and no declared component has it."
OTHER_LINE = ("The image %s is in the repository %s; its name is not a component's, so it is "
              "never removed by this tooling.")
ALL_DECLARED = "Every image of the repository %s is a declared component's."
UNUSABLE = ("The image %s cannot be removed by this command with these values, so nothing was "
            "changed.")
HOW_FAILED = ("read the state (gcp-artifact-registry_images-remove with the same arguments and "
              "mode=plan), then run it again with the same arguments")


def _names(value):
    return [x for x in (value or "").split(",") if x] if value else []


def validate(args):
    problems = []
    for key in args:
        if key not in ARGUMENTS:
            problems.append("%s is not an argument of %s." % (key, SKILL))
    for key in REQUIRED:
        if not args.get(key):
            problems.append("%s is missing." % key)
    project_id, project = args.get("projectId") or "", args.get("project") or ""
    if project_id and not _PROJECT_ID.fullmatch(project_id):
        problems.append("projectId is not a GCP project id.")
    elif project and not _PROJECT.fullmatch(project):
        problems.append("project must have 1 to 14 lowercase letters, digits and hyphens, "
                        "starting with a letter and not ending with a hyphen.")
    elif project_id and project and common.environment_of(project_id, project) is None:
        problems.append("projectId is not the GCP project of an environment of the project "
                        "%s (aleogr-<environment>-%s-<random>)." % (project, project))
    region = args.get("region")
    if region and not _REGION.fullmatch(region):
        problems.append("region is not a Google Cloud region name (such as us-central1).")
    for key in ("components", "declared"):
        names = (args.get(key) or "").split(",") if args.get(key) else []
        if any(not common.component_name_ok(n) for n in names):
            problems.append("%s must be component names separated by commas." % key)
        elif len(set(names)) != len(names):
            problems.append("%s names a component twice." % key)
    listing = "list" in args
    if listing and args["list"] != "yes":
        problems.append("list must be yes.")
    if "mode" in args and args["mode"] not in ("plan", "apply"):
        problems.append("mode must be plan or apply.")
    if listing:
        if args.get("components"):
            problems.append("list=yes goes without components.")
        if args.get("mode") == "apply":
            problems.append("list=yes is a read: it goes without mode=apply.")
    elif not args.get("components"):
        problems.append("components is missing.")
    both = set(_names(args.get("components"))) & set(_names(args.get("declared")))
    for c in sorted(both):
        problems.append("%s is a declared component: its image is never removed." % c)
    return problems


def list_command(project_id, project, region):
    return ["gcloud", "artifacts", "packages", "list", "--repository=%s" % project,
            "--location=%s" % region, "--project=%s" % project_id, "--format=json"]


def delete_command(project_id, project, region, component):
    """The only write."""
    return ["gcloud", "artifacts", "packages", "delete", component,
            "--repository=%s" % project, "--location=%s" % region,
            "--project=%s" % project_id, "--quiet"]


def read_packages(ctx, project_id, project, region):
    """(packages, sentence): the set of package names; an empty set for a repository that
    does not exist (with its sentence); None and why for a read that failed."""
    c = ctx.read(list_command(project_id, project, region))
    if not c.ok:
        if "NOT_FOUND" in c.text and "Requested entity was not found" in c.text:
            return set(), NO_REPOSITORY % (project, region)
        return None, READ_FAILED % (project, region)
    text = c.out.strip()
    if not text:
        return set(), None
    try:
        data = json.loads(text)
    except ValueError:
        return None, ANSWER_FAILED % project
    if not isinstance(data, list):
        return None, ANSWER_FAILED % project
    found = set()
    for item in data:
        name = item.get("name") if isinstance(item, dict) else None
        m = _PACKAGE.fullmatch(name) if isinstance(name, str) else None
        if m is None:
            return None, ANSWER_FAILED % project
        found.add(m.group(1))
    return found, None


def run(args, ctx):
    mode = args.get("mode") or DEFAULT_MODE
    shown_mode = mode if mode in ("plan", "apply") else DEFAULT_MODE
    o = {"repository": None, "components": [], "removable": [], "removed": [], "absent": [],
         "failed": [], "undeclaredPackages": None, "otherPackages": None}
    problems = validate(args)
    if problems:
        return ctx.result("failed", o, cost=dict(COST), lines=problems, mode=shown_mode)
    project_id, project, region = args["projectId"], args["project"], args["region"]
    components = _names(args.get("components"))

    def result(status, lines, pending=()):
        return ctx.result(status, dict(o), cost=dict(COST), lines=lines,
                          pending=list(pending), mode=shown_mode)

    for c in components:
        if common.write_refusal(SKILL, delete_command(project_id, project, region, c),
                                root=ctx.root):
            return result("failed", [UNUSABLE % c])

    found, why = read_packages(ctx, project_id, project, region)
    if found is None:
        return result("failed", [why], [{"item": "repository", "reason": FAILED,
                                         "how": HOW_FAILED}])
    o["repository"] = "absent" if why else "present"
    lines = [why] if why else []

    if args.get("list") == "yes":
        declared = set(_names(args.get("declared")))
        named = sorted(p for p in found if common.component_name_ok(p))
        o["undeclaredPackages"] = [p for p in named if p not in declared]
        o["otherPackages"] = sorted(p for p in found if not common.component_name_ok(p))
        lines += [UNDECLARED_LINE % (p, project) for p in o["undeclaredPackages"]]
        lines += [OTHER_LINE % (p, project) for p in o["otherPackages"]]
        if found and not o["undeclaredPackages"]:
            lines.append(ALL_DECLARED % project)
        return result("unchanged", lines)

    states = dict((c, REMOVABLE if c in found else ABSENT) for c in components)
    removable = [c for c in components if states[c] == REMOVABLE]
    if mode == "apply" and removable:
        deleted = dict((c, ctx.write(delete_command(project_id, project, region, c)).ok)
                       for c in removable)
        after, _why = read_packages(ctx, project_id, project, region)
        for c in removable:
            if after is None:
                states[c] = FAILED
                lines.append(NOT_CONFIRMED % c)
            elif c in after:
                states[c] = FAILED
                lines.append(STILL_LINE % c)
            elif deleted[c]:
                states[c] = REMOVED
                lines.append(REMOVED_LINE % c)
            else:
                states[c] = "gone"
                lines.append(GONE_LINE % c)
    for c in components:
        if states[c] == ABSENT and not why:
            lines.append(ABSENT_LINE % (c, project))
        elif states[c] == REMOVABLE:
            lines.append(WOULD % (c, project))
    gone = [c for c in components if states[c] == "gone"]
    for c in gone:
        states[c] = ABSENT
    o["components"] = [{"component": c, "state": states[c]} for c in components]
    for key in (REMOVABLE, REMOVED, ABSENT, FAILED):
        o[key] = [c for c in components if states[c] == key]
    if o["failed"]:
        return result("failed", lines, [{"item": c, "reason": FAILED, "how": HOW_FAILED}
                                        for c in o["failed"]])
    if o["removed"] or gone:
        return result("removed", lines)
    if o["removable"]:
        return result("would-remove", lines)
    return result("unchanged", lines)

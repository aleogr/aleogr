# The automation of a project

What makes the repository of a project build and test itself on a pull
request (roadmap step 2.8, decision 61). Publishing an image and putting it
in the cloud are not here: they come with "Initialize environment" (step 2.7)
and promotion (step 2.10).

All example values (`loja`, `example-org`) are fictitious.

## The pieces, in this repository

| Piece | File | What it does |
|---|---|---|
| Component in Go | `.github/workflows/project-go.yml` | For a service or a job, in the folder of the component: format, vet, test, build; then builds the image, refuses one that runs as root, and starts it. A service must answer at `/healthz`; a job must end well |
| Static site | `.github/workflows/project-static.yml` | Checks that `public/index.html` exists, builds the image, refuses one that runs as root, and asks the site for its first page |
| The examples | `.github/testdata/service`, `job`, `static` | The files a new component starts with, for a fictitious project. The tests of this repository run the two pieces on them at every pull request |

Both pieces are reusable workflows: the repository of a project calls them and
holds no step of its own. They only read the repository, publish nothing and
hold no secret.

There is no composite action yet. A reusable workflow cannot point to an
action of its own repository at the same exact point of history, so the steps
live in the workflow itself; an action is made when two workflows share steps
worth sharing.

## What a project holds

| File | What it is |
|---|---|
| `.github/workflows/tests.yml` | One job per component, each calling a piece above, and a last job, `tests`, that says whether all passed. Written by the console from the project file; changed only by the console, by a pull request |
| `<folder>/` of a service or job | `go.mod`, `main.go`, `main_test.go`, `Dockerfile` |
| `<folder>/` of a static site | `public/index.html`, `Dockerfile` |
| `.devcontainer/devcontainer.json` | The development container, from the official Go image; no feature of ours yet (decision 61) |

The files of a component are a start: the console writes them once and never
again, and the project changes them as it likes. What the pieces ask of a
component is small: a `go.mod` and a `Dockerfile` in its folder, a service
that answers at `/healthz` on the port of `PORT`, an image that does not run
as root.

A job of the tests in a project:

```yaml
jobs:
  api:
    uses: aleogr/aleogr/.github/workflows/project-go.yml@<full commit>
    with:
      path: api
```

## The exact point of history

A project points to the pieces by the full identifier of a commit of this
repository, never by a branch or a tag: the vendor calls it "the safest option
for stability and security", and a tag can be moved. So a change to a piece
reaches no project by itself.

Moving a project to a newer point is the same task that wrote the tests: it
writes the file again and proposes a pull request, which the operator merges.
Nothing else moves it.

## How it reaches a project

- **A new project**: the task of the wizard writes these files with the first
  files, on the main line.
- **A project that exists**: a task proposes a pull request with what is
  missing or out of date. That pull request is the first to run the tests.

## Rules for the pieces

- An input never goes straight into a command: it goes through an environment
  variable.
- Every action of another author is pinned by its full commit, with the
  version in a comment.
- The image is built from the folder of the component, never from the root of
  the repository.
- No `secrets: inherit`, and no secret at all while nothing is published.
- No `pull_request_target` and no `workflow_run`.
- The tests are one workflow with one job per component and a last job that
  gathers them; never one workflow per component filtered by path, which
  leaves a check waiting forever.

## Limits

- On the free plan a private repository cannot require a check before a merge:
  the tests run and show, and do not block.
- The tests of a private repository use the included amount of the account
  (see [facts.md](facts.md)); when it ends, with no payment method, they stop
  until the next month and nothing is charged.

# The automation of a project

What makes the repository of a project build and test itself on a pull
request (roadmap step 2.8, decision 61), and publish itself when one is merged
(step 2.7, decision 64). Promotion to another environment is not here: it is a
button of the console (step 2.10).

All example values (`loja`, `example-org`) are fictitious.

## The pieces, in this repository

| Piece | File | What it does |
|---|---|---|
| Component in Go | `.github/workflows/project-go.yml` | For a service or a job, in the folder of the component: format, vet, test, build; then builds the image, refuses one that runs as root, and starts it. A service must answer at `/healthz`; a job must end well |
| Static site | `.github/workflows/project-static.yml` | Checks that `public/index.html` exists, builds the image, refuses one that runs as root, and asks the site for its first page |
| Publication | `.github/workflows/project-publish.yml` | For one service, static site or job of an environment that always takes the newest version: tests the component, builds the image, refuses one that runs as root, keeps it in the registry of the environment under the commit, and puts it to run, changing nothing else. A static site is a service (decision 57). For a service it waits until the vendor says the version is running; a job gets the version and is not started: it runs when its schedule or someone asks |
| The examples | `.github/testdata/service`, `job`, `static`, `service-database`, `job-database` | The files a new component starts with, for a fictitious project. The tests of this repository run the two pieces on them at every pull request |

The pieces are reusable workflows: the repository of a project calls them and
holds no step of its own. The first two only read the repository, publish
nothing and hold no secret.

Publication holds no secret either, and no key exists. The job asks GitHub
for a token that says which repository and which line it runs for; the box of
the environment accepts that token only from the repository of the project
and only from its main line, and lets the job act as one account,
`aleogr-publisher`, which may only write to that registry and put a version
to run in those services ([naming.md](naming.md), [facts.md](facts.md)).
"Initialize" creates the trust and the account. The piece checks what it is
asked before it uses it: the box is one of the console's, the account is the
publisher of that box, and the service carries the mark.

There is no composite action yet. A reusable workflow cannot point to an
action of its own repository at the same exact point of history, so the steps
live in the workflow itself; an action is made when two workflows share steps
worth sharing.

## What a project holds

| File | What it is |
|---|---|
| `.github/workflows/tests.yml` | One job per component, each calling a piece above, and a last job, `tests`, that says whether all passed. Written by the console from the project file; changed only by the console, by a pull request |
| `.github/workflows/publish-<environment>.yml` | One per environment that always takes the newest version and is in the cloud: one entry per service, per static site and per job, each calling the publication piece with where the version goes (the box, the region, the registry, the trust, the publisher). It runs when a pull request is merged. Written and changed only by the console, by a pull request. It holds no secret: the names in it let nobody in |
| `<folder>/` of a service or job | `go.mod`, `main.go`, `main_test.go`, `Dockerfile` |
| The same, when the component uses the database | Also `database.go`, `database_test.go` and `go.sum`; `go.mod` names the library that talks to the database, at an exact version |
| `<folder>/` of a static site | `public/index.html`, `Dockerfile` |
| `.devcontainer/devcontainer.json` | The development container: the official base image and, with a component in Go, the official Go feature at the newest version the components ask for; no feature of ours yet (decision 61) |

The files of a component are a start: the console writes them once and never
again, and the project changes them as it likes. What the pieces ask of a
component is small: a `go.mod` and a `Dockerfile` in its folder, a service
that answers at `/healthz` on the port of `PORT`, an image that does not run
as root.

A component that uses the database of its environment (decision 67) starts
with a program that enters it: it reads where the database is from
`DATABASE_HOST`, `DATABASE_NAME` and `DATABASE_USER`, asks the cloud for the
pass of the identity it runs as, and signs in with it over an encrypted
connection. No password is in the repository or anywhere else. The service
says on its first page whether the database answered, and `/healthz` does
not depend on it; the job says the same and ends well either way, since the
shared instance is stopped most of the day. The reason of a failure goes to
the log, not to the page. The library is a third party's (`pgx`), in the
example only: the console itself depends on nothing. A component on a Go
older than the library builds with (1.24) starts with the plain files.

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

The point the console writes is one line of the service
(`api/internal/automation`, `Commit`). A commit cannot name itself, so a
change to a piece reaches the projects in two moves: the piece is merged here,
then that line is moved to the merged point, in a pull request of its own.
Until the second move every project stays on the old piece and the Project
screen says "Up to date".

## How it reaches a project

- **A new project**: the task of the wizard writes these files after the
  project file and the README, on the main line, in one point of history.
  Nothing runs then: the tests run on a pull request.
- **A project that exists**: the task "Propose the automation", started from
  the Automation part of the Project screen, proposes a pull request with
  what is missing or behind. That pull request is the first to run the tests.

## How the console tells what is missing

It reads the project file and the list of files of the main line, and lays
one against the other:

| Piece | In the repository | What a proposal does |
|---|---|---|
| The tests | "Up to date" when the file is, byte by byte, what the console writes today; "Behind" when it is anything else; "Missing" | Writes the file again, whole |
| The publication of an environment | The same three states as the tests, byte by byte. The row exists only when the environment takes the newest version, has a service and is in the cloud, which the console reads from the cloud; with the cloud not connected the rows are left out and the screen says so | Writes the file again, whole |
| The development container | "Present" when the file is there, whatever it holds | Writes it only when missing |
| The first files of a component | "Present" when the folder of the component has a `Dockerfile` | Writes, of the files a component starts with, only the ones that are not there; never over a file of the project |

The task writes the files that were shown before it started and no other: if
the repository changed meanwhile and the list is no longer the same, it stops
before writing and says so. It needs the access to write only for the branch,
the files and the pull request; it reads with the access that reads.

A proposal that brings a file that publishes reads the cloud too, only to
know which environments are there; it changes nothing in it. Merging that
proposal is what publishes, and both the lines shown before the task starts
and the pull request say so.

The path to the first version of an environment: "Initialize" (which creates
the trust and the publisher), then "Propose the automation", then the merge.
An environment initialized before the trust existed runs "Initialize" again
first; without the trust the publication fails at its first step and changes
nothing.

A proposal that waits is told by its branch (`aleogr/automation-<task>`) still
being there with every file that is missing; the pull request and its address
come from the task in the notebook. The app that reads has no access to pull
requests, and needs none.

A component in a language that has no piece yet (today only Go has one, and a
static site) leaves the whole project without automation, and the screen says
which component.

## Rules for the pieces

- An input never goes straight into a command: it goes through an environment
  variable.
- Every action of another author is pinned by its full commit, with the
  version in a comment.
- The image is built from the folder of the component, never from the root of
  the repository.
- No `secrets: inherit`, and no secret at all: publication proves who it is
  with a token of the vendor, never with a stored key.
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

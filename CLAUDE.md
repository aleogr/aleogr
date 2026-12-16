# Working agreements

This repository holds the **console**: a web system at `aleogr.dev`, used by a
single operator, that shows every project and environment and creates, changes
and removes them. The design lives in [`docs/`](docs/README.md); read it before
proposing anything.

## How we work

One person operates and an AI model builds. Automated tests catch technical
errors; the `dev` environment shows what only appears in the cloud; guests in
`uat` find process errors.

## Talking to the operator

- Speak **Portuguese**, with simple words, tables and lists.
- Everything that is versioned (code, docs, commits, pull requests) is in **English**.
- The operator does not write code. Start with the result, say what was checked
  and what was not, and name your own mistakes.
- One question at a time. One command or step at a time.

## Hard rules

- **Cost**: nothing that costs money happens before the operator sees the
  amount and says yes.
- **Pull requests**: the operator merges. The model never merges.
- **Public repository**: no organization, folder, billing account or project
  identifier, no e-mail address, token, key or secret in any versioned file.
  Examples use fictitious values (`loja`, `acme`, `example-org`, `loja.com.br`).
- **Root `README.md`**: do not change it. It is the GitHub profile page.
- **`aleogr-backup`**: the previous, closed project. It is memory only (rules
  and lessons from real runs). Search it, never copy from it, never write to it.
- **Resources made outside the console**: anything without the `aleogr-*`
  labels is shown but never touched. See [`docs/naming.md`](docs/naming.md).
- **Removals**: stop and confirm before each one.

## Design discipline

- The decisions in [`docs/decisions.md`](docs/decisions.md) are the source. A
  change to a decision is made with the operator first, then recorded there.
- Facts stated from memory are listed under "To verify during construction".
  Check them against the vendor's documentation or a free test before building
  on them.
- Before closing a family contract, check on paper how AWS would fit it.

## Roadmap

[`docs/roadmap.md`](docs/roadmap.md) says what is done, what is being done now
and what is left. Change the status of a step in the same pull request that
starts or finishes it. A step is done only after it was checked. Add a new step
there before working on it.

## Repository layout

```
README.md        GitHub profile (do not change)
CLAUDE.md        these agreements
docs/            the design: decisions, naming, project file schema
web/             the screen: public presentation + the console (TypeScript, React)
api/             the service behind it, organized by families (Go)
edge/            the door at the domain: a Worker in front of the service (JavaScript)
.github/         composite actions and reusable workflows
.devcontainer/   devcontainer features distributed to projects
```

`web/`, `api/`, `.github/` and `.devcontainer/` arrive with the deliveries.

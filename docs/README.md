# The console: design

The **console** is a web system at `aleogr.dev`, used by a single operator. It
shows every project and environment and replaces terminal plugins for creating,
changing and removing them.

| Document | What it holds |
|---|---|
| [decisions.md](decisions.md) | The design decisions, the deliveries, what must still be verified and what is open |
| [roadmap.md](roadmap.md) | What is done, what is being done now and what is left |
| [layout.md](layout.md) | The layout of the screens: the map and each approved screen |
| [facts.md](facts.md) | Facts checked against the vendors' documentation, each with its source |
| [families.md](families.md) | The contract of each family: what the console asks of a vendor |
| [hosting.md](hosting.md) | Where the console itself runs, and how a version is published |
| [automation.md](automation.md) | What makes the repository of a project build and test itself |
| [naming.md](naming.md) | Name patterns, addresses and labels |
| [project-config.md](project-config.md) | The project file `.aleogr/project.json`, field by field |
| [project.schema.json](project.schema.json) | JSON Schema of the project file |
| [project.example.json](project.example.json) | A complete, fictitious example |

All example values (`loja`, `acme`, `example-org`, `loja.com.br`, the suffix
`a4d2`) are fictitious.

## How the pieces fit

```
operator's browser ──► aleogr.dev (one Cloud Run service)
                         ├─ the screen (one SPA)
                         │    /          public presentation
                         │    /console   the console, after login
                         └─ the service behind it (Go)
                              ├─► repository vendor   (GitHub)
                              ├─► cloud vendor        (Google Cloud)
                              ├─► DNS vendor          (Cloudflare)
                              └─► login provider      (OpenID Connect)
```

Only the service talks to vendors, and only with access the operator lent when
connecting. Each vendor is a connection, separate from the login.

## Where each piece of information lives

| Information | Where | Notes |
|---|---|---|
| A project's configuration | In the project's repository, `.aleogr/project.json` | Written by the wizard, changed by pull request |
| The real state of environments | In the vendors' services | Read live each time; changes made outside always show |
| What the console did | In an erasable notebook (from delivery 2) | Task progress and history; no secrets, no configuration |

The console has no database of its own. If it disappears, it is deployed again
and sees everything.

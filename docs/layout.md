# Layout of the screens

What each screen shows, in what order, and its rules. The scope is delivery 1
(public presentation, login and the read-only dashboard); the navigation keeps
room for deliveries 2 and 3.

Only what the operator approved is recorded here, screen by screen. A sketch is
a proposal, never a record. The operator may revisit anything below after
seeing how the screens turn out; a change is agreed first and then recorded.

## The map

Approved by the operator. A "screen" here is a place with a question to answer;
whether it becomes a full page, a tab or a side panel is decided screen by
screen.

### Outside the console (no login)

| # | Screen | What it answers |
|---|---|---|
| 1 | Presentation (`/`) | What is this? Where do I sign in? |
| 2 | Sign-in refused | Why did I not get in (wrong account, sign-in error) and what to do? |

### Inside the console, from general to specific

| # | Screen | What it answers |
|---|---|---|
| 3 | Overview | Is everything fine? What needs attention? Every project and environment, test projects apart. |
| 4 | Project | How is this project? Environments, components, the version of each component in each environment, the phase, the repository and whether the project file is valid. |
| 5 | Environment | How is this environment? Status of the system per resource, versions, addresses, database, cost, and variables and secrets (names only) per component. Tenants apart. |
| 6 | Tenant | How is this tenant in this environment? Its addresses and the status of each resource for it. |
| 7 | Resource | Everything about this resource: the explained fields and every other property the vendor returns. Secret values never show. |

### Inside the console, across projects

| # | Screen | What it answers |
|---|---|---|
| 8 | Shared platform | Is the instance on or stopped? Who uses it? What does it cost? |
| 9 | Domain | Which records does `aleogr.dev` have, what does each one do, and which belong to the console? |
| 10 | Made outside | What exists in the cloud that the console did not create? Shown, marked, never touched. |
| 11 | Costs | How much is being spent, per environment, the platform apart? Exists only if reading costs proves possible (roadmap step 1.2). |
| 12 | Connections | Are the repository, cloud and DNS vendors connected? With what access, and until when? |
| 13 | Preferences | Language, theme and sign out. |

### Places kept for deliveries 2 and 3 (not drawn now)

| Place | Where it fits |
|---|---|
| Create project (wizard) | Main action of the Overview |
| Tasks and history | A new screen, beside the ones across projects |
| Initialize, promote, guests | Actions and sections inside Environment and Tenant |
| Change, launch, remove | Actions inside Project, Environment and Tenant |
| Turn the instance on, schedule | Actions inside Shared platform |

### Choices made in the map

- **No Component screen.** Comparing one component across environments belongs
  to the Project screen; the detail belongs to the Resource screen.
- **Tenant has its own screen.** With many tenants the environment would grow
  too long, and status per tenant stays apart from the status of the system
  (decision 46).
- **Made outside has its own screen.** What was made outside belongs to no
  project of the console and needs a place. DNS records made outside stay on
  the Domain screen, marked.

## Screens

None approved yet.

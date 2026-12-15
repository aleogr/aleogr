# web

The screen (TypeScript, React): the public presentation and the console.

```
npm install
npm test
npm run build
```

`npm run build` writes `dist/`, which the service in `api/` serves.
`npm run dev` runs the screen on its own port and sends `/api` to the service
on port `8080`.

## Screens

| Path | Screen |
|---|---|
| `/` | The public presentation, with the sign-in |
| `/console` and the places of the navigation | Inside the frame (layout, "The frame"): side navigation, top bar with the path, the reading time, read again and Preferences, and the warning of a connection that is down. Shared platform, Domain and Not managed open and say they arrive with the next steps |
| `/console` | Overview (layout, screen 3): the summary line (connections, shared platform, not managed, cost of the month), what needs attention, one block per project with one row per environment, and the test projects apart and below |
| `/console/costs` | Costs (layout, screen 11): a month and the month before it, side by side. A summary (usage, credits, to pay), the shared platform, each project with its environments, and what is not managed, each with a total row. `?month=2026-10` chooses the month; links lead to the earlier and the later one |
| `/console/connections` | Connections (layout, screen 12): each vendor's state, access and last error; connect and disconnect for the borrowed ones |
| `/console/preferences` | Preferences: theme, language, sign out |

On the Overview, some things wait for their steps, and the screen says only
what it knows:

- "Status of the system" says whether the environment is in the cloud and how
  many resources it has there. The status of each resource arrives with step
  1.17, and with it the sign for "fine".
- There is no "Version" column before step 1.18.
- "Tenants" is how many the project file lists; their status arrives with
  step 1.17.
- The names of projects and environments are not links: the Project and
  Environment screens do not exist yet.
- "Shared platform" says created or not; on or stopped arrives with step 1.22.
- "Not managed" counts boxes and resources in the cloud; repositories without
  a project file and DNS records join with step 1.20.
- The block of a project folds and opens; folded, it shows how many
  environments it has and how many are in the cloud.

On Costs, three things differ from the layout, each for a reason:

- The summary has no "how much of the spending alert is used": nothing reads
  the alert yet.
- The shared platform has one row per box, not per part (instance, backup
  bucket): the vendor's export is read per box.
- "Not managed" also holds the costs of boxes the account does not see any
  more and the costs tied to no box, and boxes with the console's mark but
  without project or environment get a part of their own; otherwise the
  parts would not add up to the total.

The amount of a line is what is paid; when credits took from it, the usage
before credits shows under it. Amounts are rounded to cents on screen and
added before rounding.

On Connections, the sentences that say what an access sees, the names of its
permissions and the words of a last error come from the service as they are,
in English; every other text comes from the translation file.

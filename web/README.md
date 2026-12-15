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
| `/console` and the places of the navigation | Inside the frame (layout, "The frame"): side navigation, top bar with the path, the reading time, read again and Preferences, and the warning of a connection that is down. Overview, Shared platform, Domain, Not managed and Costs open and say they arrive with the next steps |
| `/console/connections` | Connections (layout, screen 12): each vendor's state, access and last error; connect and disconnect for the borrowed ones |
| `/console/preferences` | Preferences: theme, language, sign out |

On Connections, the sentences that say what an access sees, the names of its
permissions and the words of a last error come from the service as they are,
in English; every other text comes from the translation file.

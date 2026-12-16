# edge

The door of the console at its own domain: a Cloudflare Worker that receives
every visit to the domain and hands it to the service, at the address the
cloud gave it. It was chosen with the operator (decision 55 in
[`docs/decisions.md`](../docs/decisions.md)); the amounts are in
[`docs/facts.md`](../docs/facts.md).

| File | What it is |
|---|---|
| `worker.js` | The Worker. It changes only where the visit goes; the method, the headers, the cookies and the body go as they came, and the answer comes back as it is. A redirect is handed to the browser, not followed |
| `worker.test.js` | Its tests, run by Node with no dependency: `npm test` |

The Worker has one variable, set at the vendor and never written here:

| Variable | What it holds |
|---|---|
| `ORIGIN` | The host of the service, with no `https://` and no path |

The service does not learn its address from the visit: it reads it from its
own `PUBLIC_URL`. So nothing in the service changes when the door is put in
front of it, apart from that variable.

How the Worker is published and what was checked live is in
[`docs/hosting.md`](../docs/hosting.md).

// The door of one environment of a project (docs/decisions.md, 56 and 65):
// a Cloudflare Worker that stands at every address of the environment and
// hands each visit to the service it leads to.
//
// The address is closed in two places. The guest list (Cloudflare Access)
// stops whoever is not on it before this code runs, and gives a guest a
// signed token. The service accepts nobody but this door: the door hands
// the guest's token to Google, which checks it and lends, for a moment, the
// identity of an account that may only call the services of this
// environment. No key and no secret is kept here: only names.
//
// An address open to anyone (decision 77) has no list in front and its
// services accept whoever calls: the visit is handed on with no pass.
//
// The console uploads this file as it is and sets these variables:
//   ROUTES   {"<hostname>": [{"path": "/", "origin": "https://…"}, …],
//             "<hostname of a tenant>": "<hostname it leads the same as>",
//             "<clean alias, once launched>": {"to": "https://<domain>"}}
//   OPEN     ["<hostname open to anyone>", …]; absent, none is
//   PROVIDER the full name of what Google trusts the guest tokens through
//   ACCOUNT  the account the door acts as

const STS = "https://sts.googleapis.com/v1/token";
const CREDENTIALS = "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/";

// Passes kept in memory while this instance lives: one per guest token and
// service, so that the two calls to Google are not made at every visit.
// Keyed by the guest token itself: a made-up token never finds one.
const passes = new Map();
const KEPT = 200;

function say(status, text) {
  return new Response(text + "\n", {
    status,
    headers: { "content-type": "text/plain; charset=utf-8", "cache-control": "no-store" },
  });
}

// Where a visit leads: the longest path of the hostname that holds it. The
// address of a tenant only names the one of its environment.
export function lead(routes, hostname, pathname) {
  let of = routes && routes[hostname];
  if (typeof of === "string") of = routes[of];
  if (!Array.isArray(of)) return null;
  let best = null;
  for (const route of of) {
    if (!route || typeof route.path !== "string" || typeof route.origin !== "string") continue;
    const path = route.path.replace(/\/+$/, "");
    const holds = path === "" || pathname === path || pathname.startsWith(path + "/");
    if (holds && (best === null || path.length > best.path.length)) best = { path, origin: route.origin };
  }
  return best;
}

// Whether an address is open to anyone. What is missing or cannot be read
// never opens one.
function isOpen(env, hostname) {
  try {
    const open = JSON.parse(env.OPEN ? String(env.OPEN) : "[]");
    return Array.isArray(open) && open.includes(hostname);
  } catch {
    return false;
  }
}

async function pass(env, guest, origin, now) {
  const key = guest + " " + origin;
  const kept = passes.get(key);
  if (kept && kept.ends > now + 60_000) return kept.token;

  const lent = await fetch(STS, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      grantType: "urn:ietf:params:oauth:grant-type:token-exchange",
      audience: env.PROVIDER,
      scope: "https://www.googleapis.com/auth/cloud-platform",
      requestedTokenType: "urn:ietf:params:oauth:token-type:access_token",
      subjectTokenType: "urn:ietf:params:oauth:token-type:jwt",
      subjectToken: guest,
    }),
  });
  if (!lent.ok) return null;
  const federated = (await lent.json()).access_token;
  if (typeof federated !== "string" || federated === "") return null;

  const made = await fetch(CREDENTIALS + encodeURIComponent(env.ACCOUNT) + ":generateIdToken", {
    method: "POST",
    headers: { "content-type": "application/json", authorization: "Bearer " + federated },
    body: JSON.stringify({ audience: origin, includeEmail: true }),
  });
  if (!made.ok) return null;
  const token = (await made.json()).token;
  if (typeof token !== "string" || token === "") return null;

  // Google's pass lasts an hour; it is kept for less.
  if (passes.size >= KEPT) passes.delete(passes.keys().next().value);
  passes.set(key, { token, ends: now + 45 * 60_000 });
  return token;
}

export default {
  async fetch(request, env) {
    let routes = null;
    try {
      routes = JSON.parse(env && env.ROUTES ? String(env.ROUTES) : "");
    } catch {
      routes = null;
    }
    if (!routes || !env.PROVIDER || !env.ACCOUNT) {
      return say(500, "The door is not configured.");
    }
    const at = new URL(request.url);
    // The clean alias of a launched project only says where the project is.
    // It may be closed again one day: the browser is told not to keep this.
    const away = routes[at.hostname];
    if (away && typeof away === "object" && typeof away.to === "string" && /^https:\/\/[a-z0-9.-]+$/.test(away.to)) {
      return new Response(null, { status: 307, headers: { location: away.to + at.pathname + at.search, "cache-control": "no-store" } });
    }
    const to = lead(routes, at.hostname, at.pathname);
    if (!to || !/^https:\/\/[a-z0-9.-]+$/.test(to.origin)) {
      return say(404, "Nothing answers at this address.");
    }
    // Nothing is handed on that came without https: whoever is in the middle
    // could read it. A guest list does this by itself; an open address has
    // none in front.
    if (at.protocol === "http:") {
      at.protocol = "https:";
      return new Response(null, { status: 308, headers: { location: at.toString(), "cache-control": "no-store" } });
    }
    // The list signs every visit it lets through. One without the token did
    // not come through the list: it is not handed on.
    const open = isOpen(env, at.hostname);
    const guest = request.headers.get("cf-access-jwt-assertion");
    if (!open && !guest) {
      return say(403, "This address is closed: it is opened through its guest list.");
    }
    // A component at a path is a folder of the address: "/help" becomes
    // "/help/", so that the links of its pages, written without a leading
    // slash, stay under its path.
    if (to.path !== "" && at.pathname === to.path) {
      at.pathname = to.path + "/";
      return new Response(null, { status: 308, headers: { location: at.toString(), "cache-control": "no-store" } });
    }
    let token = null;
    try {
      if (!open) token = await pass(env, guest, to.origin, Date.now());
    } catch {
      token = null;
    }
    if (!open && !token) {
      return say(403, "The door could not prove itself to the service for this visit.");
    }
    const target = new URL(to.origin);
    // The path that led here is the door's business, not the component's:
    // it is taken off, so a component answers the same at "/", at a path
    // or at a hostname of its own. The path taken off goes in a header.
    target.pathname = at.pathname.slice(to.path.length) || "/";
    target.search = at.search;
    // The method, the headers and the body go as they came.
    const onward = new Request(target, request);
    // The service reads its own pass here and leaves Authorization to the
    // program. The guest's token goes on: the program may read who came.
    if (open) {
      // Nobody signed in here: a visit that says so made it up.
      onward.headers.delete("x-serverless-authorization");
      onward.headers.delete("cf-access-jwt-assertion");
    } else {
      onward.headers.set("x-serverless-authorization", "Bearer " + token);
    }
    onward.headers.set("x-forwarded-host", at.hostname);
    if (to.path !== "") onward.headers.set("x-forwarded-prefix", to.path);
    else onward.headers.delete("x-forwarded-prefix");
    // A redirect is not followed here: the browser must see it.
    return fetch(onward, { redirect: "manual" });
  },
};

// For the tests: forget every pass.
export function forget() {
  passes.clear();
}

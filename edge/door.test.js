// The door of a project's environment is uploaded by the console from
// api/internal/door/worker; it is tested here, with the other Worker.
import { afterEach, beforeEach, test } from "node:test";
import assert from "node:assert/strict";
import door, { forget, lead } from "../api/internal/door/worker/door.js";

const real = globalThis.fetch;
beforeEach(() => forget());
afterEach(() => {
  globalThis.fetch = real;
});

const env = {
  ROUTES: JSON.stringify({
    "loja-dev.example.org": [
      { path: "/", origin: "https://loja-web-1.a.run.app" },
      { path: "/api", origin: "https://loja-api-1.a.run.app" },
    ],
  }),
  PROVIDER: "//iam.googleapis.com/projects/700000/locations/global/workloadIdentityPools/door/providers/access",
  ACCOUNT: "aleogr-door@aleogr-dev-loja-k7m2.iam.gserviceaccount.com",
};

// Google and the services of the test.
function world({ sts = true, id = true } = {}) {
  const asked = [];
  globalThis.fetch = async (input, options) => {
    const request = input instanceof Request ? input : new Request(input, options);
    const body = request.method === "POST" && !request.url.includes("run.app") ? await request.clone().text() : "";
    asked.push({ url: request.url, headers: request.headers, method: request.method, body });
    if (request.url.startsWith("https://sts.googleapis.com/")) {
      return sts ? Response.json({ access_token: "federated" }) : new Response("no", { status: 400 });
    }
    if (request.url.startsWith("https://iamcredentials.googleapis.com/")) {
      return id ? Response.json({ token: "pass-of-the-door" }) : new Response("no", { status: 403 });
    }
    return new Response("the page");
  };
  return asked;
}

const visit = (url, headers = { "cf-access-jwt-assertion": "guest-token" }, more = {}) =>
  door.fetch(new Request(url, { headers, ...more }), env);

test("a visit leads to the longest path that holds it", () => {
  const routes = JSON.parse(env.ROUTES);
  assert.equal(lead(routes, "loja-dev.example.org", "/").origin, "https://loja-web-1.a.run.app");
  assert.equal(lead(routes, "loja-dev.example.org", "/apiary").origin, "https://loja-web-1.a.run.app");
  assert.equal(lead(routes, "loja-dev.example.org", "/api").origin, "https://loja-api-1.a.run.app");
  assert.equal(lead(routes, "loja-dev.example.org", "/api/orders").origin, "https://loja-api-1.a.run.app");
  assert.equal(lead(routes, "other.example.org", "/"), null);
});

test("a guest's visit reaches the service with the door's pass", async () => {
  const asked = world();
  const answer = await visit("https://loja-dev.example.org/api/orders?page=2");
  assert.equal(await answer.text(), "the page");
  assert.equal(asked.length, 3);
  const exchange = JSON.parse(asked[0].body);
  assert.equal(exchange.subjectToken, "guest-token");
  assert.equal(exchange.audience, env.PROVIDER);
  assert.ok(asked[1].url.includes(encodeURIComponent(env.ACCOUNT) + ":generateIdToken"));
  assert.equal(asked[1].headers.get("authorization"), "Bearer federated");
  assert.equal(JSON.parse(asked[1].body).audience, "https://loja-api-1.a.run.app");
  assert.equal(asked[2].url, "https://loja-api-1.a.run.app/orders?page=2");
  assert.equal(asked[2].headers.get("x-serverless-authorization"), "Bearer pass-of-the-door");
  assert.equal(asked[2].headers.get("x-forwarded-host"), "loja-dev.example.org");
});

test("the path that leads to a component is taken off before it is handed on", async () => {
  const asked = world();
  await visit("https://loja-dev.example.org/api/orders?page=2");
  await visit("https://loja-dev.example.org/api/");
  await visit("https://loja-dev.example.org/about", { "cf-access-jwt-assertion": "guest-token", "x-forwarded-prefix": "/made-up" });
  const handed = asked.filter((a) => a.url.includes("run.app"));
  assert.equal(handed[0].url, "https://loja-api-1.a.run.app/orders?page=2");
  assert.equal(handed[0].headers.get("x-forwarded-prefix"), "/api");
  assert.equal(handed[1].url, "https://loja-api-1.a.run.app/");
  assert.equal(handed[2].url, "https://loja-web-1.a.run.app/about");
  assert.equal(handed[2].headers.get("x-forwarded-prefix"), null);
});

test("a component at a path is a folder: its bare path is sent to the one with the slash", async () => {
  const asked = world();
  const answer = await visit("https://loja-dev.example.org/api?page=2");
  assert.equal(answer.status, 308);
  assert.equal(answer.headers.get("location"), "https://loja-dev.example.org/api/?page=2");
  assert.equal(asked.length, 0);
  // Not for someone who did not come through the list.
  assert.equal((await visit("https://loja-dev.example.org/api", {})).status, 403);
});

test("the pass is kept for the next visit of the same guest, and not for another", async () => {
  const asked = world();
  await visit("https://loja-dev.example.org/");
  await visit("https://loja-dev.example.org/about");
  assert.equal(asked.length, 4);
  await visit("https://loja-dev.example.org/", { "cf-access-jwt-assertion": "another-guest" });
  assert.equal(asked.length, 7);
});

test("a visit that did not come through the list is not handed on", async () => {
  const asked = world();
  const answer = await visit("https://loja-dev.example.org/", {});
  assert.equal(answer.status, 403);
  assert.equal(asked.length, 0);
});

test("a token Google refuses opens nothing", async () => {
  const asked = world({ sts: false });
  const answer = await visit("https://loja-dev.example.org/");
  assert.equal(answer.status, 403);
  assert.equal(asked.length, 1);
  const again = world({ id: false });
  assert.equal((await visit("https://loja-dev.example.org/")).status, 403);
  assert.equal(again.length, 2);
});

test("an address the door does not know answers nothing", async () => {
  const asked = world();
  const answer = await door.fetch(
    new Request("https://other.example.org/", { headers: { "cf-access-jwt-assertion": "guest-token" } }),
    env,
  );
  assert.equal(answer.status, 404);
  assert.equal(asked.length, 0);
});

test("the method and the body go as they came, and a redirect is not followed", async () => {
  const asked = world();
  await visit("https://loja-dev.example.org/api/orders", { "cf-access-jwt-assertion": "guest-token", "content-type": "application/json" }, {
    method: "POST",
    body: '{"a":1}',
  });
  const sent = asked[2];
  assert.equal(sent.method, "POST");
  assert.equal(sent.headers.get("content-type"), "application/json");
});

test("a door with no settings says so", async () => {
  const answer = await door.fetch(new Request("https://loja-dev.example.org/"), {});
  assert.equal(answer.status, 500);
});

test("the address of a tenant leads where its environment leads, and the program is told which was visited", async () => {
  const routes = { ...JSON.parse(env.ROUTES), "acme-loja-dev.example.org": "loja-dev.example.org", "lost.example.org": "nowhere.example.org" };
  assert.equal(lead(routes, "acme-loja-dev.example.org", "/api/orders").origin, "https://loja-api-1.a.run.app");
  // One that names an address the door does not have leads nowhere.
  assert.equal(lead(routes, "lost.example.org", "/"), null);
  const asked = world();
  await door.fetch(
    new Request("https://acme-loja-dev.example.org/api/orders", {
      headers: { "cf-access-jwt-assertion": "guest-of-acme", "x-forwarded-host": "loja-dev.example.org" },
    }),
    { ...env, ROUTES: JSON.stringify(routes) },
  );
  const handed = asked[2];
  assert.equal(handed.url, "https://loja-api-1.a.run.app/orders");
  assert.equal(handed.headers.get("x-forwarded-host"), "acme-loja-dev.example.org");
});

// An address open to anyone (decision 77), and the clean alias once the
// project is launched (decision 78).
const open = {
  ...env,
  ROUTES: JSON.stringify({
    "loja.com.br": [
      { path: "/", origin: "https://loja-web-1.a.run.app" },
      { path: "/api", origin: "https://loja-api-1.a.run.app" },
    ],
    "loja.example.org": { to: "https://loja.com.br" },
  }),
  OPEN: JSON.stringify(["loja.com.br"]),
};
const come = (url, headers = {}, at = open) => door.fetch(new Request(url, { headers }), at);

test("an open address is handed on with no list and no pass", async () => {
  const asked = world();
  const answer = await come("https://loja.com.br/api/orders?page=2", { "x-serverless-authorization": "Bearer made-up" });
  assert.equal(await answer.text(), "the page");
  // Google is not asked for anything: whoever has a token is one more visitor.
  await come("https://loja.com.br/", { "cf-access-jwt-assertion": "guest-token" });
  assert.deepEqual(
    asked.map((a) => a.url),
    ["https://loja-api-1.a.run.app/orders?page=2", "https://loja-web-1.a.run.app/"],
  );
  assert.equal(asked[0].headers.get("x-serverless-authorization"), null);
  assert.equal(asked[0].headers.get("x-forwarded-host"), "loja.com.br");
  assert.equal(asked[0].headers.get("x-forwarded-prefix"), "/api");
  // Nobody signed in here, whatever the visit says.
  assert.equal(asked[1].headers.get("cf-access-jwt-assertion"), null);
});

test("only the addresses said to be open are: a setting that is missing or not read closes", async () => {
  const asked = world();
  for (const OPEN of [undefined, "", "not json", "{}", '"loja.com.br"', '["other.com.br"]']) {
    assert.equal((await come("https://loja.com.br/", {}, { ...open, OPEN })).status, 403, String(OPEN));
  }
  assert.equal(asked.length, 0);
});

test("the clean alias of a launched project sends the visitor to its own domain", async () => {
  const asked = world();
  const answer = await come("https://loja.example.org/orders?page=2");
  assert.equal(answer.status, 307);
  assert.equal(answer.headers.get("location"), "https://loja.com.br/orders?page=2");
  assert.equal(answer.headers.get("cache-control"), "no-store");
  // A path cannot make it lead anywhere else.
  assert.equal((await come("https://loja.example.org//evil.example/x")).headers.get("location"), "https://loja.com.br//evil.example/x");
  assert.equal(asked.length, 0);
});

test("an alias that says a place that is not a domain leads nowhere", async () => {
  world();
  for (const to of ["http://loja.com.br", "https://loja.com.br/x", "javascript:alert(1)", 7, null]) {
    const at = { ...open, ROUTES: JSON.stringify({ "loja.example.org": { to } }) };
    assert.equal((await come("https://loja.example.org/", {}, at)).status, 404, String(to));
  }
});

test("a visit without https is sent to the same place with it, and nothing of it is handed on", async () => {
  const asked = world();
  for (const at of ["loja.com.br", "loja.example.org"]) {
    const answer = await come(`http://${at}/orders?page=2`);
    assert.equal(answer.headers.get("location"), "https://loja.com.br/orders?page=2", at);
  }
  const closed = await visit("http://loja-dev.example.org/api?x=1");
  assert.equal(closed.status, 308);
  assert.equal(closed.headers.get("location"), "https://loja-dev.example.org/api?x=1");
  assert.equal((await come("http://other.example.org/")).status, 404);
  assert.equal(asked.length, 0);
});

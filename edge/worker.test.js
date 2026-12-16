import { afterEach, test } from "node:test";
import assert from "node:assert/strict";
import worker from "./worker.js";

const real = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = real;
});

// The service of the test: it keeps what it was asked and answers `answer`.
function service(answer = new Response("ok")) {
  const asked = [];
  globalThis.fetch = (request, options) => {
    asked.push({ request, options });
    return Promise.resolve(answer);
  };
  return asked;
}
const env = { ORIGIN: "console-example.a.run.app" };

test("a visit goes to the service with the same path and query", async () => {
  const asked = service();
  await worker.fetch(new Request("https://loja.com.br/console/costs?month=2026-10"), env);
  assert.equal(asked.length, 1);
  assert.equal(asked[0].request.url, "https://console-example.a.run.app/console/costs?month=2026-10");
});

test("a visit that arrives without encryption still goes encrypted, on the usual port", async () => {
  const asked = service();
  await worker.fetch(new Request("http://loja.com.br:8080/"), env);
  assert.equal(asked[0].request.url, "https://console-example.a.run.app/");
});

test("the method, the cookies and the body go as they came", async () => {
  const asked = service();
  await worker.fetch(
    new Request("https://loja.com.br/api/connections/dns", {
      method: "POST",
      headers: { cookie: "session=abc", "content-type": "application/json" },
      body: '{"a":1}',
    }),
    env,
  );
  const { request } = asked[0];
  assert.equal(request.method, "POST");
  assert.equal(request.headers.get("cookie"), "session=abc");
  assert.equal(request.headers.get("content-type"), "application/json");
  assert.equal(await request.text(), '{"a":1}');
});

test("a redirect is not followed: the browser receives it, with its cookies", async () => {
  const headers = new Headers({ location: "/console" });
  headers.append("set-cookie", "session=abc; Path=/; HttpOnly; Secure");
  headers.append("set-cookie", "flow=; Path=/; Max-Age=0");
  const asked = service(new Response(null, { status: 303, headers }));
  const answer = await worker.fetch(new Request("https://loja.com.br/auth/callback?code=x"), env);
  assert.equal(asked[0].options.redirect, "manual");
  assert.equal(answer.status, 303);
  assert.equal(answer.headers.get("location"), "/console");
  assert.deepEqual(answer.headers.getSetCookie(), ["session=abc; Path=/; HttpOnly; Secure", "flow=; Path=/; Max-Age=0"]);
});

test("the answer of the service comes back as it is", async () => {
  service(new Response('{"error":"not signed in"}', { status: 401, headers: { "content-type": "application/json" } }));
  const answer = await worker.fetch(new Request("https://loja.com.br/api/session"), env);
  assert.equal(answer.status, 401);
  assert.equal(await answer.text(), '{"error":"not signed in"}');
});

for (const [name, bad] of [
  ["missing", {}],
  ["empty", { ORIGIN: "  " }],
  ["an address and not a host", { ORIGIN: "https://console-example.a.run.app/" }],
]) {
  test(`without the service's host (${name}) it says so and asks nobody`, async () => {
    const asked = service();
    const answer = await worker.fetch(new Request("https://loja.com.br/"), bad);
    assert.equal(answer.status, 500);
    assert.match(await answer.text(), /ORIGIN/);
    assert.equal(asked.length, 0);
  });
}

test("spaces around the service's host, as pasted in a form, do no harm", async () => {
  const asked = service();
  await worker.fetch(new Request("https://loja.com.br/"), { ORIGIN: " console-example.a.run.app\n" });
  assert.equal(asked[0].request.url, "https://console-example.a.run.app/");
});

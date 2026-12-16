// The door of the console at its own domain: a Cloudflare Worker that hands
// every visit to the service, at the address the cloud gave it, and returns
// the answer as it came.
//
// ORIGIN is the host of the service (no scheme, no path). It is a variable
// of the Worker at the vendor, never written in this repository.
export default {
  async fetch(request, env) {
    const origin = (env && env.ORIGIN ? String(env.ORIGIN) : "").trim();
    if (!/^[a-z0-9.-]+$/i.test(origin)) {
      return new Response("The door is not configured: ORIGIN is missing.\n", {
        status: 500,
        headers: { "content-type": "text/plain; charset=utf-8", "cache-control": "no-store" },
      });
    }
    const to = new URL(request.url);
    to.protocol = "https:";
    to.hostname = origin;
    to.port = "";
    // The method, the headers (cookies among them) and the body go as they
    // came. A redirect is not followed here: the browser must see it, since
    // the sign-in travels by redirects and sets its cookies on them.
    return fetch(new Request(to, request), { redirect: "manual" });
  },
};

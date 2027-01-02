import { afterEach, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { I18nProvider } from "../i18n/I18nProvider";
import en from "../i18n/en.json";
import { GUESTS_API, Guests, guestsApi, type GuestsAnswer } from "./Guests";

afterEach(() => vi.unstubAllGlobals());

const text = (key: keyof typeof en, values: Record<string, string | number> = {}) =>
  en[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));
const address = "loja-uat.example.dev";
const empty: GuestsAnswer = { guests: [], others: 0, signIns: true, used: 0, seats: 50 };

// The service: what the list answers, and what adding answers.
function service(list: { status?: number; body: unknown }, added?: { status?: number; body: unknown }) {
  const sent: { url: string; body: string }[] = [];
  vi.stubGlobal("fetch", (url: string, init?: RequestInit) => {
    const said = init?.method === "POST" ? added! : list;
    if (init?.method === "POST") sent.push({ url, body: String(init.body) });
    else expect(url).toBe(guestsApi("loja", "uat"));
    const status = said.status ?? 200;
    return Promise.resolve({ ok: status === 200, status, json: () => Promise.resolve(said.body) });
  });
  return sent;
}
function open() {
  render(
    <I18nProvider>
      <Guests project="loja" environment="uat" address={address} turn={0} />
    </I18nProvider>,
  );
}
const button = (key: keyof typeof en) => screen.getByRole("button", { name: en[key] });
const addButton = () => screen.findByRole("button", { name: new RegExp(en["guests.add"]) });
const type = (value: string) => fireEvent.change(screen.getByLabelText(en["guests.email"]), { target: { value } });

test("each guest has a line with the last sign-in, and the seats are said", async () => {
  service({ body: { ...empty, guests: [{ email: "ana@example.com", lastSignIn: "2026-01-02T12:00:00Z" }, { email: "bia@example.com" }], used: 5 } });
  open();
  const lines = within(await screen.findByRole("list", { name: en.guests })).getAllByRole("listitem");
  expect(lines).toHaveLength(2);
  expect(lines[0].textContent).toContain("Jan 2, 2026");
  expect(lines[1].textContent).toContain(en["guests.last.never"]);
  expect(screen.getByText(text("guests.seats", { used: 5, seats: 50 }))).toBeTruthy();
});

test("what the token may not read is said, and no seats are made up", async () => {
  service({ body: { ...empty, guests: [{ email: "ana@example.com" }], signIns: false } });
  open();
  expect(await screen.findByText(en["guests.last.unread"])).toBeTruthy();
  expect(screen.queryByText(en["guests.last.never"])).toBeNull();
  expect(screen.queryByText(text("guests.seats", { used: 0, seats: 50 }))).toBeNull();
});

test("a rule made outside the console is said", async () => {
  service({ body: { ...empty, others: 2 } });
  open();
  expect(await screen.findByText(text("guests.others", { count: 2 }))).toBeTruthy();
});

test("a guest is added in place, by the dashed line", async () => {
  const sent = service({ body: empty }, { body: { ...empty, guests: [{ email: "ana@example.com" }] } });
  open();
  fireEvent.click(await addButton());
  expect((button("guests.add.do") as HTMLButtonElement).disabled).toBe(true);
  type("ana");
  fireEvent.click(button("guests.add.do"));
  expect(screen.getByRole("alert").textContent).toBe(en["initialize.guest.wrong"]);
  expect(sent).toHaveLength(0);
  type(" ana@example.com ");
  fireEvent.click(button("guests.add.do"));
  expect(await screen.findByText(text("guests.added", { email: "ana@example.com", address }))).toBeTruthy();
  // The e-mail goes in the body, never in the address.
  expect(sent).toEqual([{ url: GUESTS_API, body: JSON.stringify({ project: "loja", environment: "uat", email: "ana@example.com" }) }]);
  expect(within(screen.getByRole("list", { name: en.guests })).getAllByRole("listitem")).toHaveLength(1);
  expect(await addButton()).toBeTruthy();
});

test("a guest who could not be added stays in the field, and it is said", async () => {
  service({ body: empty }, { status: 502, body: {} });
  open();
  fireEvent.click(await addButton());
  type("ana@example.com");
  fireEvent.click(button("guests.add.do"));
  expect((await screen.findByRole("alert")).textContent).toBe(en["guests.failed"]);
  expect((screen.getByLabelText(en["guests.email"]) as HTMLInputElement).value).toBe("ana@example.com");
  fireEvent.click(button("guests.cancel"));
  expect(screen.queryByLabelText(en["guests.email"])).toBeNull();
});

test("why a guest could not be added or taken off is said, when the service says it", async () => {
  const body = { error: "vendor unavailable", detail: "the vendor did not answer" };
  service({ body: ana }, { status: 424, body });
  open();
  fireEvent.click(await addButton());
  type("caio@example.com");
  fireEvent.click(button("guests.add.do"));
  const why = text("guests.why", { why: body.detail });
  expect((await screen.findByRole("alert")).textContent).toBe(`${en["guests.failed"]} ${why}`);
  fireEvent.click(button("guests.cancel"));
  fireEvent.click(await removeAna());
  fireEvent.click(button("guests.remove.yes"));
  expect((await screen.findByRole("alert")).textContent).toBe(`${en["guests.remove.failed"]} ${why}`);
});

test("a list that was not read says so and offers nothing", async () => {
  service({ status: 409, body: { error: "not connected" } });
  open();
  expect((await screen.findByRole("alert")).textContent).toContain(en["guests.unread"]);
  expect(screen.queryByRole("button", { name: new RegExp(en["guests.add"]) })).toBeNull();
});

const ana = { ...empty, guests: [{ email: "ana@example.com" }, { email: "bia@example.com" }], used: 2 };
const removeAna = () => screen.findByRole("button", { name: text("guests.remove.whom", { email: "ana@example.com" }) });

test("a guest is taken off only after the confirmation", async () => {
  const sent = service({ body: ana }, { body: { ...empty, guests: [{ email: "bia@example.com" }], used: 1 } });
  open();
  fireEvent.click(await removeAna());
  const box = screen.getByRole("group", { name: text("guests.remove.confirm", { email: "ana@example.com" }) });
  fireEvent.click(within(box).getByRole("button", { name: en["guests.cancel"] }));
  expect(screen.queryByRole("group")).toBeNull();
  expect(sent).toHaveLength(0);
  fireEvent.click(await removeAna());
  fireEvent.click(button("guests.remove.yes"));
  expect(await screen.findByText(text("guests.removed", { email: "ana@example.com" }))).toBeTruthy();
  expect(sent).toEqual([{ url: `${GUESTS_API}/remove`, body: JSON.stringify({ project: "loja", environment: "uat", email: "ana@example.com" }) }]);
  expect(within(screen.getByRole("list", { name: en.guests })).getAllByRole("listitem")).toHaveLength(1);
  expect(screen.queryByRole("alert")).toBeNull();
});

test("what could not be done after the list is said, and may be asked again", async () => {
  const added: { body: unknown } = { body: { ...empty, left: ["sign out", "seat"] } };
  const sent = service({ body: ana }, added);
  open();
  fireEvent.click(await removeAna());
  fireEvent.click(button("guests.remove.yes"));
  const said = await screen.findByRole("alert");
  expect(said.textContent).toContain(en["guests.left.signOut"]);
  expect(said.textContent).toContain(en["guests.left.seat"]);
  added.body = empty;
  fireEvent.click(button("guests.left.again"));
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  expect(sent).toHaveLength(2);
  expect(sent[1]).toEqual(sent[0]);
});

test("a removal that failed keeps the guest and says so", async () => {
  service({ body: ana }, { status: 502, body: {} });
  open();
  fireEvent.click(await removeAna());
  fireEvent.click(button("guests.remove.yes"));
  expect((await screen.findByRole("alert")).textContent).toBe(en["guests.remove.failed"]);
  expect(within(screen.getByRole("list", { name: en.guests })).getAllByRole("listitem")).toHaveLength(2);
});

test("a guest of an environment with tenants is told to open their addresses too", async () => {
  service({ body: empty }, { body: { ...empty, guests: [{ email: "ana@example.com" }] } });
  render(
    <I18nProvider>
      <Guests project="loja" environment="uat" address={address} turn={0} tenants />
    </I18nProvider>,
  );
  fireEvent.click(await addButton());
  type("ana@example.com");
  fireEvent.click(button("guests.add.do"));
  expect(await screen.findByText(text("guests.added.tenants", { email: "ana@example.com", address }))).toBeTruthy();
});

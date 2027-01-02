import { useEffect, useRef, useState } from "react";
import type { TextKey } from "../i18n/I18nProvider";
import { CONNECTIONS_API, backFrom, type Vendor } from "./Connections";
import type { Plan } from "./Before";

// Asking what a task will do, and starting it (docs/layout.md, "Before it
// starts"): shared by the screens that start a task with one button.
export const TASKS_PLAN_API = "/api/tasks/plan";
export const TASKS_API = "/api/tasks";
export const TASKS_PATH = "/console/tasks";

export type Planned = { state: "asking" } | { state: "unread" } | { state: "refused"; detail: string } | { state: "read"; plan: Plan };

// The plan of what would be sent; nothing is asked while there is nothing to send.
export function usePlan(sent: string): Planned {
  const [planned, setPlanned] = useState<Planned>({ state: "asking" });
  useEffect(() => {
    if (!sent) return;
    let current = true;
    setPlanned({ state: "asking" });
    fetch(TASKS_PLAN_API, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: sent })
      .then((answer) =>
        Promise.resolve()
          .then(() => answer.json())
          .catch(() => ({}))
          .then((body: Plan & { detail?: string }) => {
            if (!current) return;
            if (answer.ok) setPlanned({ state: "read", plan: body });
            else if (answer.status === 400) setPlanned({ state: "refused", detail: body.detail ?? "" });
            else setPlanned({ state: "unread" });
          }),
      )
      .catch(() => current && setPlanned({ state: "unread" }));
    return () => {
      current = false;
    };
  }, [sent]);
  return planned;
}

// What is typed, once the typing stops: the plan is not asked at each key.
export function useSettled(value: string, wait: number): string {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), wait);
    return () => clearTimeout(timer);
  }, [value, wait]);
  return settled;
}

// held: the task that works on the same thing, when that is why.
export type Holder = { id: string; name: string; state: string; what: string };
export type Failed = { key: TextKey; detail?: string; link?: boolean; held?: Holder };

// What the service answers to a task that does not start.
export type Refusal = { id?: string; error?: string; detail?: string; task?: { id: string; name: string; state: string; project?: string; environment?: string } };

// The failure to show when another task holds what this one is about.
export function heldBy(said: Refusal): Failed | null {
  if (said.error !== "held" || !said.task) return null;
  const { id, name, state, project, environment } = said.task;
  return {
    key: state === "stopped" ? "starting.failed.held.stopped" : "starting.failed.held",
    held: { id, name, state, what: [environment, project].filter(Boolean).join(" · ") },
  };
}

function kept(key: string): string | null {
  try {
    return window.sessionStorage.getItem(key);
  } catch {
    return null;
  }
}

function keep(key: string, body: string | null) {
  try {
    if (body === null) window.sessionStorage.removeItem(key);
    else window.sessionStorage.setItem(key, body);
  } catch {
    // Without the storage the task is asked again after the access is raised.
  }
}

// Starts a task. When the access has to go up first, what was shown is kept
// in the browser under key, the vendor sends the browser back to the path
// back, and the task starts then: the same one, and no other.
export function useStart({
  storage,
  back,
  vendor,
  search,
  leave,
}: {
  storage: string;
  back: string;
  vendor: Vendor;
  search: string;
  leave: (to: string) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<Failed | null>(null);
  const returned = useRef(backFrom(search));
  // Two parts of one screen may each start a task: the return of another
  // vendor's access is not about this one.
  const before = useRef(returned.current?.vendor === vendor ? kept(storage) : null);

  const start = (body: string) => {
    setBusy(true);
    setFailed(null);
    fetch(TASKS_API, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body })
      .then((answer) =>
        Promise.resolve()
          .then(() => answer.json())
          .catch(() => ({}))
          .then((said: Refusal) => {
            if (answer.status === 201 && said.id) {
              keep(storage, null);
              return leave(`${TASKS_PATH}/${encodeURIComponent(said.id)}`);
            }
            setBusy(false);
            if (answer.status === 409 && said.error === "needs write") {
              keep(storage, body);
              return leave(`${CONNECTIONS_API}/${vendor}/raise?for=task&back=${encodeURIComponent(back)}`);
            }
            if (answer.status === 409) return setFailed(heldBy(said) ?? { key: "starting.failed.connection", link: true });
            if (answer.status === 400) return setFailed({ key: "starting.failed.invalid", detail: said.detail });
            setFailed({ key: "starting.failed" });
          }),
      )
      .catch(() => {
        setBusy(false);
        setFailed({ key: "starting.failed" });
      });
  };

  // Back from the vendor: with the access raised the task starts; without
  // it the screen says so and nothing was changed.
  const done = useRef(false);
  useEffect(() => {
    if (done.current || !returned.current) return;
    done.current = true;
    const body = before.current;
    keep(storage, null);
    if (!body) return;
    if (returned.current.how === "raised") start(body);
    else setFailed({ key: returned.current.how === "cancelled" ? "starting.failed.cancelled" : "starting.failed.raise" });
    // Once, on arriving.
  }, []);

  return { start, busy, failed, before: before.current };
}

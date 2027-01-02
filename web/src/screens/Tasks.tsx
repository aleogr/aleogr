import { useEffect, useRef, useState, type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Alters, Expected, Monthly, Removal, alters, compares, type Line } from "./Before";
import { CONNECTIONS_API, CONNECTIONS_PATH, backFrom } from "./Connections";
import { MAIL } from "./Initialize";
import { Field } from "./NewProject";
import { environmentPath, projectPath } from "./Overview";
import "./resource.css";
import "./tasks.css";
import "./newproject.css";

export const TASKS_PATH = "/console/tasks";
export const TASKS_API = "/api/tasks";

// A task as the service answers it (docs/layout.md, "Tasks" and "Task").
export type TaskStep = {
  name: string;
  vendor?: string;
  state: "to come" | "running" | "done" | "stopped";
  made?: { name: string; kind?: string; link?: string }[];
  started?: string;
  ended?: string;
  detail?: string;
};
export type Task = {
  id: string;
  kind: string;
  name: string;
  project?: string;
  environment?: string;
  state: "running" | "stopped" | "done" | "given up";
  reason?: string;
  steps: TaskStep[];
  at: number;
  started: string;
  ended?: string;
  continued: number;
  // For how many seconds it was stopped before it was continued.
  idle?: number;
  // What was shown before it started, and the accesses raised for it.
  before?: Line[];
  // What a removal, or a change, said would stay.
  stays?: Line[];
  // What was said it would cost each month; the last line is the total.
  monthly?: Line[];
  cost?: string;
  costNote?: string;
  giveBack?: string[];
  // Stopped, it forgot the guest a step to come would use.
  asksGuest?: boolean;
};
export type TasksAnswer = { tasks?: Task[]; running?: number; needYou?: number; kept?: string; more?: boolean };
// How many tasks run and how many need the operator: the sign in the top bar.
export type TaskCounts = { running: number; needYou: number };

export const taskPath = (id: string) => `${TASKS_PATH}/${encodeURIComponent(id)}`;

// The task an address names, when it is the address of one.
export function taskAsked(path: string): string | null {
  if (!path.startsWith(TASKS_PATH + "/")) return null;
  const id = path.slice(TASKS_PATH.length + 1);
  return id && !id.includes("/") ? decodeURIComponent(id) : null;
}

// Where a task acts, written: "uat · Loja".
const whereOf = (task: Task) => [task.environment, task.project].filter(Boolean).join(" · ");
export const titleOf = (task: Task) => [task.name, whereOf(task)].filter(Boolean).join(" · ");

type Polled<T> = { state: "reading" | "failed" | "missing" } | { state: "read"; answer: T };

// One address of the service, read again by itself while what it answered
// is still moving. The last answer stays on screen between two readings.
function usePolled<T>(url: string, turn: number, moving: (answer: T) => boolean, every: number): [Polled<T>, () => void] {
  const [read, setRead] = useState<Polled<T>>({ state: "reading" });
  const [beat, setBeat] = useState(0);
  const last = useRef("");
  useEffect(() => {
    let current = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    if (last.current !== url + "|" + turn) {
      last.current = url + "|" + turn;
      setRead((was) => (was.state === "read" ? was : { state: "reading" }));
    }
    fetch(url, { credentials: "same-origin" })
      .then((answer) => {
        if (!current) return;
        if (answer.status === 404) return setRead({ state: "missing" });
        if (!answer.ok) return setRead({ state: "failed" });
        return (answer.json() as Promise<T>).then((body) => {
          if (!current) return;
          setRead({ state: "read", answer: body });
          if (moving(body)) timer = setTimeout(() => current && setBeat((n) => n + 1), every);
        });
      })
      .catch(() => current && setRead({ state: "failed" }));
    return () => {
      current = false;
      if (timer) clearTimeout(timer);
    };
    // moving and every do not change what is read.
  }, [url, turn, beat]);
  return [read, () => setBeat((n) => n + 1)];
}

// A short explanation beside a title, shown on hover and on focus.
export function Tip({ text }: { text: string }) {
  const { t } = useI18n();
  return (
    <span className="tasks-tip">
      <button type="button" aria-label={t("tasks.tip")} aria-description={text}>
        <span aria-hidden="true">{t("tasks.tip.sign")}</span>
      </button>
      <span role="tooltip">{text}</span>
    </span>
  );
}

function useWritten() {
  const { t, language } = useI18n();
  const when = (value: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
  // idle is what does not count: the seconds a task was stopped.
  const took = (from: string, to?: string, idle = 0) => {
    const seconds = Math.max(0, Math.round(((to ? new Date(to).getTime() : Date.now()) - new Date(from).getTime()) / 1000) - idle);
    if (seconds < 60) return t("tasks.took.seconds", { s: seconds });
    if (seconds < 3600) return t("tasks.took.minutes", { m: Math.floor(seconds / 60), s: seconds % 60 });
    return t("tasks.took.hours", { h: Math.floor(seconds / 3600), m: Math.floor((seconds % 3600) / 60) });
  };
  return { when, took };
}

// What the service said when it would not continue a task. With "write",
// the connection whose access has to go up comes with it.
type Refusal = "connection" | "held" | "write" | "failed" | `write ${string}`;

function continueTask(id: string, guest = ""): Promise<Refusal | null> {
  const named = guest ? { headers: { "Content-Type": "application/json" }, body: JSON.stringify({ guest }) } : {};
  return fetch(`${TASKS_API}/${encodeURIComponent(id)}/continue`, { method: "POST", credentials: "same-origin", ...named })
    .then((answer): Promise<Refusal | null> | null => {
      if (answer.ok) return null;
      if (answer.status !== 409) return Promise.resolve("failed");
      const vendor = answer.headers?.get("X-Connection") ?? "";
      return Promise.resolve()
        .then(() => answer.json())
        .then((said: { error?: string }): Refusal =>
          said.error === "needs write"
            ? /^[a-z]+$/.test(vendor)
              ? `write ${vendor}`
              : "write"
            : said.error === "not connected" || said.error === "expired"
              ? "connection"
              : said.error === "held"
                ? "held"
                : "failed",
        )
        .catch((): Refusal => "failed");
    })
    .catch((): Refusal => "failed");
}

// Where the browser goes to raise an access for a task and come back to
// the task, which continues then.
const raiseFor = (vendor: string, id: string) =>
  `${CONNECTIONS_API}/${vendor}/raise?for=task&back=${encodeURIComponent(taskPath(id) + "?continue=1")}`;

function Refused({ why, id }: { why: Refusal; id: string }) {
  const { t } = useI18n();
  if (why.startsWith("write ")) {
    return (
      <p className="tasks-refused" role="alert">
        {t("tasks.continue.write")} <a href={raiseFor(why.slice(6), id)}>{t("tasks.continue.raise")}</a>
      </p>
    );
  }
  return (
    <p className="tasks-refused" role="alert">
      {t(`tasks.continue.${why}` as TextKey)}
      {why !== "failed" && why !== "held" && (
        <>
          {" "}
          <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
        </>
      )}
    </p>
  );
}

// The key and the class of a state: "given up" is written in one word.
const word = (state: Task["state"]) => state.replace(" ", "");

// The state of a task: the word, and "Continue" and "Give up" under it when
// it stopped. With no onContinue, or no onGiveUp, the button leads to the
// screen of the task, where what the task asks for is written.
function State({ task, onContinue, onGiveUp, busy }: { task: Task; onContinue?: () => void; onGiveUp?: () => void; busy: boolean }) {
  const { t } = useI18n();
  return (
    <div className={`tasks-state tasks-state-${word(task.state)}`}>
      <span className="tasks-word">{t(`tasks.state.${word(task.state)}` as TextKey)}</span>
      {task.state === "stopped" &&
        (onContinue ? (
          <button type="button" className="tasks-button" disabled={busy} onClick={onContinue}>
            {t("tasks.continue")}
          </button>
        ) : (
          <a className="tasks-button" href={taskPath(task.id)}>
            {t("tasks.continue")}
          </a>
        ))}
      {task.state === "stopped" &&
        (onGiveUp ? (
          <button type="button" className="tasks-button" onClick={onGiveUp}>
            {t("tasks.giveUp")}
          </button>
        ) : (
          <a className="tasks-button" href={`${taskPath(task.id)}?giveup=1`}>
            {t("tasks.giveUp")}
          </a>
        ))}
    </div>
  );
}

// What giving up means for a kind of task: whether the same action, started
// again, goes on from what this one made.
const PROPOSALS = ["automation", "add environment", "change environment", "add component", "change component", "add tenant", "take tenant out", "take component out", "take environment out", "take project out"];
const REMOVALS = ["remove tenant", "remove component", "remove environment"];
const BY_HAND = ["new project", "shared platform"];

// Asks before a task is given up: it erases nothing, so no name is typed.
function GiveUp({ task, onKeep, onGiven }: { task: Task; onKeep: () => void; onGiven: () => void }) {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const made = task.steps.flatMap((s) => s.made ?? []).map((item) => item.name);
  const removal = REMOVALS.includes(task.kind);
  const what = task.environment || task.project;
  const costs = made.length > 0 && (task.before ?? []).some((line) => line.cost);
  const give = () => {
    setBusy(true);
    setFailed(false);
    fetch(`${TASKS_API}/${encodeURIComponent(task.id)}/giveup`, { method: "POST", credentials: "same-origin" })
      .then((answer) => (answer.ok ? onGiven() : setFailed(true)))
      .catch(() => setFailed(true))
      .finally(() => setBusy(false));
  };
  return (
    <section aria-labelledby="tasks-giveup" className="tasks-giveup">
      <h2 id="tasks-giveup">{t("tasks.giveUp.ask")}</h2>
      <p>{what ? t("tasks.giveUp.free", { what }) : t("tasks.giveUp.ends")}</p>
      <p>{removal ? t("tasks.giveUp.gone") : made.length > 0 ? t("tasks.giveUp.stays", { made: made.join(", ") }) : t("tasks.giveUp.nothing")}</p>
      {costs && <p>{t("tasks.giveUp.cost", { cost: task.cost || (task.before ?? []).map((l) => l.cost).filter(Boolean).join(" + ") })}</p>}
      <p>
        {t(
          removal
            ? "tasks.giveUp.removal"
            : made.length === 0
              ? "tasks.giveUp.anew"
              : PROPOSALS.includes(task.kind)
                ? "tasks.giveUp.proposal"
                : BY_HAND.includes(task.kind)
                  ? "tasks.giveUp.byHand"
                  : "tasks.giveUp.again",
        )}
      </p>
      {failed && (
        <p className="tasks-refused" role="alert">
          {t("tasks.giveUp.failed")}
        </p>
      )}
      <div className="tasks-giveup-actions">
        <button type="button" className="tasks-button tasks-button-filled" disabled={busy} onClick={give}>
          {t("tasks.giveUp.yes")}
        </button>
        <button type="button" className="tasks-button" disabled={busy} onClick={onKeep}>
          {t("tasks.giveUp.keep")}
        </button>
      </div>
    </section>
  );
}

// One segment per step, and which one is being done.
function Progress({ task }: { task: Task }) {
  const { t } = useI18n();
  const done = task.steps.filter((s) => s.state === "done").length;
  return (
    <div className="tasks-progress">
      <div className="tasks-segments" role="img" aria-label={t("tasks.progress", { done, total: task.steps.length })}>
        {task.steps.map((step, at) => (
          <span key={at} className={`tasks-segment tasks-segment-${step.state.replace(" ", "-")}`} />
        ))}
      </div>
      <span className="tasks-step-now">
        {task.state === "done"
          ? t("tasks.steps.done", { total: task.steps.length })
          : t("tasks.step.of", { n: task.at + 1, total: task.steps.length, name: task.steps[task.at]?.name ?? "" })}
      </span>
    </div>
  );
}

const DEFAULT_EVERY = 4000;
const SHOWN = 50;

export function Tasks({
  search = "",
  turn = 0,
  every = DEFAULT_EVERY,
  onCounts,
  onRead,
}: {
  search?: string;
  turn?: number;
  every?: number;
  onCounts?: (counts: TaskCounts) => void;
  onRead?: (at: Date) => void;
}) {
  const { t } = useI18n();
  const { when, took } = useWritten();
  const [limit, setLimit] = useState(SHOWN);
  const [read, again] = usePolled<TasksAnswer>(`${TASKS_API}?limit=${limit}`, turn, (a) => (a.running ?? 0) > 0, every);
  const [busy, setBusy] = useState("");
  const [refused, setRefused] = useState<{ id: string; why: Refusal } | null>(null);
  const [project, setProject] = useState("");
  const [result, setResult] = useState("");
  const answer = read.state === "read" ? read.answer : null;
  useEffect(() => {
    if (!answer) return;
    onCounts?.({ running: answer.running ?? 0, needYou: answer.needYou ?? 0 });
    onRead?.(new Date());
    // Told once per answer.
  }, [answer]);

  const go = (id: string) => {
    setBusy(id);
    setRefused(null);
    continueTask(id).then((why) => {
      setBusy("");
      if (why) setRefused({ id, why });
      again();
    });
  };
  const start = (input: { steps: number; seconds: number; stop: number }) => {
    setBusy("test");
    setRefused(null);
    fetch(TASKS_API, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ kind: "test", input }),
    })
      .then((said) => {
        if (said.ok) return;
        return Promise.resolve()
          .then(() => said.json())
          .catch(() => ({}))
          .then((body: { error?: string }) =>
            setRefused({ id: "test", why: said.status === 409 && body.error !== "not stopped" ? "connection" : "failed" }),
          );
      })
      .catch(() => setRefused({ id: "test", why: "failed" }))
      .finally(() => {
        setBusy("");
        again();
      });
  };

  let body: ReactNode;
  if (!answer) {
    body =
      read.state === "reading" ? (
        <p className="resource-note">{t("overview.reading")}</p>
      ) : (
        <p className="resource-note" role="alert">
          {t("tasks.unread")}
        </p>
      );
  } else {
    const tasks = answer.tasks ?? [];
    // The ones that need the operator come first.
    const now = [...tasks.filter((x) => x.state === "stopped"), ...tasks.filter((x) => x.state === "running")];
    const ended = tasks.filter((x) => x.state === "done" || x.state === "given up");
    // "Stopped · left as is" is a result too: a stopped task shows in both parts.
    const history = [...ended, ...tasks.filter((x) => x.state === "stopped")].sort((a, b) => (a.started < b.started ? 1 : -1));
    const projects = [...new Set(history.map((x) => x.project ?? "").filter(Boolean))].sort();
    const shown = history.filter((x) => (!project || x.project === project) && (!result || x.state === result));
    body = (
      <>
        {answer.kept === "memory" && (
          <p className="tasks-memory" role="note">
            {t("tasks.memory")}
          </p>
        )}
        <section aria-labelledby="tasks-now">
          <h2 id="tasks-now">
            {t("tasks.now")} <Tip text={t("tasks.now.tip")} />
          </h2>
          {now.length === 0 ? (
            <p className="tasks-none">{t(tasks.length === 0 ? "tasks.never" : "tasks.nothing")}</p>
          ) : (
            <>
              <p className="resource-note">{t("tasks.summary", { needYou: answer.needYou ?? 0, running: answer.running ?? 0 })}</p>
              <ul className="tasks-lines">
                {now.map((task) => (
                  <li key={task.id} className={`tasks-line tasks-line-${task.state}`}>
                    <State task={task} busy={busy === task.id} onContinue={task.asksGuest ? undefined : () => go(task.id)} />
                    <div className="tasks-what">
                      <a href={taskPath(task.id)}>{titleOf(task)}</a>
                      {task.state === "stopped" && task.reason && <span className="tasks-reason">{task.reason}</span>}
                      <span className="tasks-when">{t("tasks.started", { when: when(task.started) })}</span>
                      {refused?.id === task.id && <Refused why={refused.why} id={task.id} />}
                    </div>
                    <Progress task={task} />
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>

        {history.length > 0 && (
          <section aria-labelledby="tasks-history">
            <h2 id="tasks-history">
              {t("tasks.history")} <Tip text={t("tasks.history.tip")} />
            </h2>
            <div className="tasks-filters">
              <label>
                {t("tasks.filter.project")}
                <select value={project} onChange={(e) => setProject(e.target.value)}>
                  <option value="">{t("tasks.filter.all")}</option>
                  {projects.map((p) => (
                    <option key={p} value={p}>
                      {p}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                {t("tasks.filter.result")}
                <select value={result} onChange={(e) => setResult(e.target.value)}>
                  <option value="">{t("tasks.filter.all")}</option>
                  <option value="done">{t("tasks.result.done")}</option>
                  <option value="stopped">{t("tasks.result.stopped")}</option>
                  <option value="given up">{t("tasks.result.givenup")}</option>
                </select>
              </label>
            </div>
            <div className="tasks-table">
              <table>
                <thead>
                  <tr>
                    <th scope="col">{t("tasks.column.task")}</th>
                    <th scope="col">{t("tasks.column.where")}</th>
                    <th scope="col">{t("tasks.column.result")}</th>
                    <th scope="col">{t("tasks.column.started")}</th>
                    <th scope="col" className="tasks-took">
                      {t("tasks.column.took")}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {shown.map((task) => (
                    <tr key={task.id}>
                      <td className="tasks-cell-task">
                        <a href={taskPath(task.id)}>{task.name}</a>
                      </td>
                      <td className="tasks-cell-where">{whereOf(task)}</td>
                      <td className="tasks-cell-result">{t(`tasks.result.${word(task.state)}` as TextKey)}</td>
                      <td className="tasks-cell-started">{when(task.started)}</td>
                      <td className="tasks-took">{task.ended ? took(task.started, task.ended, task.idle) : ""}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className="resource-note">
              {t("tasks.shown", { shown: shown.length, total: history.length })}{" "}
              {answer.more && (
                <button type="button" className="tasks-link" onClick={() => setLimit((n) => n + SHOWN)}>
                  {t("tasks.older")}
                </button>
              )}
            </p>
          </section>
        )}

        {new URLSearchParams(search).has("test") && (
          <section aria-labelledby="tasks-test" className="tasks-test">
            <h2 id="tasks-test">{t("tasks.test")}</h2>
            <p className="resource-note">{t("tasks.test.what")}</p>
            <p className="tasks-test-buttons">
              <button type="button" className="tasks-button" disabled={busy === "test"} onClick={() => start({ steps: 4, seconds: 30, stop: 0 })}>
                {t("tasks.test.run")}
              </button>
              <button type="button" className="tasks-button" disabled={busy === "test"} onClick={() => start({ steps: 3, seconds: 5, stop: 2 })}>
                {t("tasks.test.stops")}
              </button>
            </p>
            {refused?.id === "test" && <Refused why={refused.why} id="" />}
          </section>
        )}
      </>
    );
  }

  return (
    <main className="resource tasks">
      <h1>{t("place.tasks")}</h1>
      {body}
    </main>
  );
}

// The screen of one task: each step, what it made, where it stopped.
export function TaskScreen({
  id,
  search = "",
  turn = 0,
  every = 3000,
  onName,
  onRead,
  onMoved,
}: {
  id: string;
  // Back from the vendor with the access raised: the task continues.
  search?: string;
  turn?: number;
  every?: number;
  onName?: (name: string) => void;
  onRead?: (at: Date) => void;
  // Told when the task changes state under the screen: the sign in the top
  // bar counted it as it was.
  onMoved?: () => void;
}) {
  const { t } = useI18n();
  const { when, took } = useWritten();
  const [read, again] = usePolled<Task>(`${TASKS_API}/${encodeURIComponent(id)}`, turn, (a) => a.state === "running", every);
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<Refusal | null>(null);
  const task = read.state === "read" ? read.answer : null;
  const title = task ? titleOf(task) : "";
  useEffect(() => {
    if (title) onName?.(title);
    // Told when the name is known.
  }, [title]);
  useEffect(() => {
    if (task) onRead?.(new Date());
    // Told once per answer.
  }, [task]);
  const was = useRef("");
  const state = task?.state ?? "";
  useEffect(() => {
    if (was.current && state && was.current !== state) onMoved?.();
    if (state) was.current = state;
    // Told when the state changes.
  }, [state]);

  // The guest a stopped task forgot, named again.
  const [guest, setGuest] = useState("");
  const asks = task?.state === "stopped" && task.asksGuest === true;
  const named = asks ? guest.trim() : "";
  const wrong = named !== "" && !MAIL.test(named);
  const go = () => {
    setBusy(true);
    setRefused(null);
    continueTask(id, named).then((why) => {
      setBusy(false);
      setRefused(why);
      again();
    });
  };
  const [giving, setGiving] = useState(() => new URLSearchParams(search).get("giveup") === "1");
  const resumed = useRef(false);
  useEffect(() => {
    if (resumed.current || state !== "stopped") return;
    resumed.current = true;
    // One that asks for its guest waits for who it is.
    if (new URLSearchParams(search).get("continue") === "1" && backFrom(search)?.how === "raised" && !asks) go();
    // Once, when the task is first read.
  }, [state]);

  if (!task) {
    return (
      <main className="resource tasks">
        <h1>{t("tasks.task")}</h1>
        {read.state === "reading" ? (
          <p className="resource-note">{t("overview.reading")}</p>
        ) : (
          <p className="resource-note" role="alert">
            {t(read.state === "missing" ? "tasks.missing" : "tasks.unread")}
          </p>
        )}
      </main>
    );
  }
  // The environment a task removed is no longer there to open.
  const inside = task.kind === "remove environment" ? undefined : task.environment;
  const total = task.monthly?.at(-1);
  const place = task.project && inside ? environmentPath(task.project, inside) : task.project ? projectPath(task.project) : "";

  return (
    <main className="resource tasks">
      <h1>{title}</h1>
      <section aria-label={t("tasks.state")} className={`tasks-line tasks-line-${word(task.state)} tasks-one`}>
        <State task={task} busy={busy || wrong} onContinue={go} onGiveUp={() => setGiving(true)} />
        <div className="tasks-what">
          {(task.state === "stopped" || task.state === "given up") && task.reason && <span className="tasks-reason">{task.reason}</span>}
          <span className="tasks-when">{t("tasks.started", { when: when(task.started) })}</span>
          <span className="tasks-when">
            {t(task.state === "running" ? "tasks.runs" : task.state === "stopped" || task.state === "given up" ? "tasks.stoppedAfter" : "tasks.tookFor", {
              time: took(task.started, task.state === "running" ? undefined : task.ended, task.idle),
            })}
          </span>
          {task.continued > 0 && <span className="tasks-when">{t(task.continued === 1 ? "tasks.continued.one" : "tasks.continued", { n: task.continued })}</span>}
          {task.before && (
            <span className="tasks-when">{t("tasks.cost", { cost: task.cost || (total && t("tasks.cost.monthly", { expected: total.cost ?? "", worst: total.worst ?? "" })) || task.before.map((l) => l.cost).filter(Boolean).join(" + ") || t("tasks.cost.none") })}</span>
          )}
          {task.state === "done" && place && (
            <a href={place}>{t("tasks.open", { place: inside ?? task.project ?? "" })}</a>
          )}
          {refused && <Refused why={refused} id={task.id} />}
        </div>
        <Progress task={task} />
        {asks && (
          <div className="tasks-guest">
            <Field
              label={t("initialize.guest")}
              note={
                <>
                  {wrong && (
                    <span className="new-note new-wrong" role="alert">
                      {t("initialize.guest.wrong")}
                    </span>
                  )}
                  <span className="new-note">{t("tasks.guest.about")}</span>
                </>
              }
            >
              <input type="text" inputMode="email" autoComplete="off" spellCheck={false} placeholder={t("initialize.guest.example")} value={guest} onChange={(e) => setGuest(e.target.value)} />
            </Field>
          </div>
        )}
      </section>

      {giving && task.state === "stopped" && (
        <GiveUp
          task={task}
          onKeep={() => setGiving(false)}
          onGiven={() => {
            setGiving(false);
            again();
          }}
        />
      )}

      <section aria-labelledby="tasks-steps">
        <h2 id="tasks-steps">{t("tasks.steps")}</h2>
        <ol className="tasks-steps">
          {task.steps.map((step, at) => (
            <li key={at} className={`tasks-step tasks-step-${step.state.replace(" ", "-")}`}>
              <span className="tasks-number" aria-hidden="true">
                {step.state === "done" ? t("tasks.step.mark") : at + 1}
              </span>
              <div className="tasks-step-what">
                <span className="tasks-step-name">
                  {step.name}
                  <span className="tasks-hidden"> {t(`tasks.step.${step.state.replace(" ", "")}` as TextKey)}</span>
                </span>
                {step.vendor && <span className="tasks-step-vendor">{t(`connections.vendor.${step.vendor}` as TextKey)}</span>}
                {(step.made ?? []).length > 0 && (
                  <ul className="tasks-made">
                    {(step.made ?? []).map((item, n) => (
                      <li key={n}>
                        {item.link ? (
                          <a href={item.link} {...(/^https?:/.test(item.link) ? { target: "_blank", rel: "noreferrer" } : {})}>
                            {item.name}
                          </a>
                        ) : (
                          item.name
                        )}
                      </li>
                    ))}
                  </ul>
                )}
                {step.state === "stopped" && (
                  <div className="tasks-stopped-box" role="alert">
                    <p>{t("tasks.stopped.said", { said: step.detail ?? "" })}</p>
                    {task.state === "stopped" && <p>{t("tasks.stopped.next")}</p>}
                  </div>
                )}
              </div>
              <span className="tasks-step-took">{step.started && step.ended ? took(step.started, step.ended) : ""}</span>
            </li>
          ))}
        </ol>
      </section>

      {task.before && task.before.length > 0 && (
        <details className="tasks-before">
          <summary>{t("tasks.before")}</summary>
          {alters(task.before) ? (
            <Alters lines={task.before} same={task.stays ?? []} />
          ) : task.stays ? (
            <Removal goes={task.before} stays={task.stays} />
          ) : compares(task.before) ? (
            <Monthly lines={task.before} note={task.costNote} />
          ) : (
            <table className="new-table">
              <thead>
                <tr>
                  <th scope="col">{t("new.column.what")}</th>
                  <th scope="col">{t("new.column.where")}</th>
                  <th scope="col">{t("new.column.cost")}</th>
                </tr>
              </thead>
              <tbody>
                {task.before.map((line, n) => (
                  <tr key={n} className={line.cost ? "new-line-cost" : undefined}>
                    <td>{line.what}</td>
                    <td className="new-where">{line.where}</td>
                    <td className="new-cost">{line.cost || t("new.cost.none")}</td>
                  </tr>
                ))}
              </tbody>
              {task.cost && (
                <tfoot>
                  <tr>
                    <td>
                      {t("new.total", { n: task.steps.length })}
                      {task.costNote && <span className="new-note new-total-note">{task.costNote}</span>}
                    </td>
                    <td className="new-where" />
                    <td className="new-cost">{task.cost}</td>
                  </tr>
                </tfoot>
              )}
            </table>
          )}
          {task.monthly && <Expected lines={task.monthly} note={task.costNote} />}
          {(task.giveBack ?? []).length > 0 && (
            <p className="resource-note">
              {t("tasks.before.raised", {
                vendors: (task.giveBack ?? []).map((key) => t(`connections.vendor.${key.split(" ")[0]}` as TextKey)).join(", "),
              })}
            </p>
          )}
        </details>
      )}
    </main>
  );
}

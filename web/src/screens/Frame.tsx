import { useEffect, useState, type ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { useTheme } from "../theme/ThemeProvider";
import type { Connection } from "./Connections";
import "./frame.css";

// The places across projects, in the order of the side navigation (layout,
// "The frame"). Project, Environment, Tenant and Resource are not here: they
// are reached by going down from the Overview.
export const PLACES = [
  { path: "/console", text: "place.overview", icon: "overview" },
  { path: "/console/tasks", text: "place.tasks", icon: "tasks" },
  { path: "/console/platform", text: "place.platform", icon: "platform", divider: true },
  { path: "/console/domain", text: "place.domain", icon: "domain" },
  { path: "/console/not-managed", text: "place.notManaged", icon: "notManaged" },
  { path: "/console/costs", text: "place.costs", icon: "costs" },
  { path: "/console/connections", text: "connections.title", icon: "connections" },
] as const satisfies readonly { path: string; text: TextKey; icon: IconName; divider?: boolean }[];

export const PREFERENCES_PATH = "/console/preferences";

// Whether the side navigation is collapsed to its icons, remembered in the
// browser like the theme.
export const COLLAPSED_KEY = "aleogr.navigation";

function rememberedCollapsed(): boolean {
  try {
    return window.localStorage.getItem(COLLAPSED_KEY) === "collapsed";
  } catch {
    return false;
  }
}

// One step of the path in the top bar. The last one is where the operator
// is; the others are links back.
export type Step = { text: string; path?: string };

type IconName = "overview" | "tasks" | "platform" | "domain" | "notManaged" | "costs" | "connections" | "menu" | "close" | "again" | "preferences" | "back" | "dark" | "light";

// Drawn here, in the current color: the screen loads nothing from outside.
const ICONS: Record<IconName, string> = {
  overview: "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z",
  tasks: "M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2",
  platform: "M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3v12c0 1.7-3.6 3-8 3s-8-1.3-8-3zM4 6c0 1.7 3.6 3 8 3s8-1.3 8-3M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3",
  domain: "M12 3a9 9 0 100 18 9 9 0 000-18zM3 12h18M12 3c-3 3-3 15 0 18M12 3c3 3 3 15 0 18",
  notManaged: "M4 4h6v6H4zM14 14h6v6h-6zM14 4l6 6M20 4l-6 6M4 14l6 6M10 14l-6 6",
  costs: "M12 3a9 9 0 100 18 9 9 0 000-18zM14.5 9.5c-.4-.9-1.3-1.5-2.5-1.5-1.5 0-2.5.8-2.5 2s1 1.7 2.5 2 2.5.8 2.5 2-1 2-2.5 2c-1.200 0-2.100-.6-2.500-1.500M12 6v2M12 16v2",
  connections: "M9 3v5M15 3v5M7 8h10v3a5 5 0 01-10 0zM12 16v5",
  menu: "M4 7h16M4 12h16M4 17h16",
  close: "M6 6l12 12M18 6L6 18",
  again: "M20 12a8 8 0 11-2.300-5.600M20 4v5h-5",
  preferences: "M4 7h10M18 7h2M4 17h2M10 17h10M16 5v4M8 15v4",
  back: "M15 5l-7 7 7 7",
  dark: "M20 14.5A8 8 0 019.5 4a8 8 0 1010.5 10.5z",
  light: "M12 8a4 4 0 100 8 4 4 0 000-8zM12 2v2.5M12 19.5V22M2 12h2.5M19.5 12H22M4.9 4.9l1.8 1.8M17.3 17.3l1.800 1.800M4.900 19.100l1.800-1.800M17.300 6.700l1.800-1.800",
};

function Icon({ name }: { name: IconName }) {
  return (
    <svg className="frame-icon" viewBox="0 0 24 24" aria-hidden="true">
      <path d={ICONS[name]} />
    </svg>
  );
}

const down = (c: Connection) => c.status === "expired" || c.status === "unknown";

// The frame: what stays fixed around every screen of the console.
export function Frame({
  path,
  steps,
  connections = [],
  readAt,
  reading = false,
  onReadAgain,
  tasks,
  children,
}: {
  path: string;
  steps: Step[];
  connections?: Connection[];
  readAt?: Date | null;
  // The operator asked to read again and it is being read.
  reading?: boolean;
  onReadAgain?: () => void;
  // How many tasks run and how many need the operator, when any does.
  tasks?: { running: number; needYou: number };
  children: ReactNode;
}) {
  const { t, language } = useI18n();
  const { dark, setTheme } = useTheme();
  const [open, setOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(rememberedCollapsed);
  const collapse = (next: boolean) => {
    setCollapsed(next);
    try {
      window.localStorage.setItem(COLLAPSED_KEY, next ? "collapsed" : "open");
    } catch {
      // The choice still holds for this visit.
    }
  };
  // The panel of a narrow screen also closes with Escape.
  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);
  const time = (value: Date | string, withDay = false) =>
    new Intl.DateTimeFormat(language, withDay ? { dateStyle: "medium", timeStyle: "short" } : { timeStyle: "short" }).format(
      new Date(value),
    );
  const here = steps[steps.length - 1];
  const above = steps.length > 1 ? steps[steps.length - 2] : undefined;
  const warnings = connections.filter(down);

  return (
    <div className={"frame" + (open ? " frame-open" : "") + (collapsed ? " frame-collapsed" : "")}>
      <nav className="frame-side" aria-label={t("frame.places")}>
        <div className="frame-brand">
          <a className="frame-home" href="/console" aria-label={t("frame.home", { name: t("app.name"), kind: t("app.kind") })}>
            <span className="presentation-mark" aria-hidden="true">
              {t("app.name").charAt(0)}
            </span>
            <span className="presentation-name frame-label">{t("app.name")}</span>
            <span className="presentation-kind frame-label">{t("app.kind")}</span>
          </a>
          <button type="button" className="frame-button frame-close" aria-label={t("frame.close")} onClick={() => setOpen(false)}>
            <Icon name="close" />
          </button>
        </div>
        <ul>
          {PLACES.map((place) => (
            <li key={place.path} className={"divider" in place && place.divider ? "frame-divided" : undefined}>
              <a href={place.path} aria-current={place.path === path ? "page" : undefined} title={collapsed ? t(place.text) : undefined}>
                <Icon name={place.icon} />
                <span className="frame-label">{t(place.text)}</span>
              </a>
            </li>
          ))}
        </ul>
      </nav>
      {open && <div className="frame-scrim" onClick={() => setOpen(false)} />}

      <div className="frame-main">
        <header className="frame-top">
          <button
            type="button"
            className="frame-button frame-menu"
            aria-label={t("frame.menu")}
            aria-expanded={open}
            onClick={() => setOpen(true)}
          >
            <Icon name="menu" />
          </button>
          {/* On a wide screen the same sign collapses the navigation to its icons. */}
          <button
            type="button"
            className="frame-button frame-collapse"
            aria-label={t(collapsed ? "frame.expand" : "frame.collapse")}
            title={t(collapsed ? "frame.expand" : "frame.collapse")}
            aria-expanded={!collapsed}
            onClick={() => collapse(!collapsed)}
          >
            <Icon name="menu" />
          </button>
          <nav className="frame-path" aria-label={t("frame.path")}>
            <ol>
              {steps.map((step, at) => (
                <li key={at} aria-current={step === here ? "page" : undefined}>
                  {step.path && step !== here ? <a href={step.path}>{step.text}</a> : step.text}
                </li>
              ))}
            </ol>
            {/* On a narrow screen the path is the way up and the current name. */}
            {above?.path && (
              <a className="frame-button frame-up" href={above.path} aria-label={t("frame.back", { place: above.text })}>
                <Icon name="back" />
              </a>
            )}
            <span className="frame-here" aria-hidden="true">
              {here.text}
            </span>
          </nav>
          {/* While a task runs or needs the operator, every screen says so. */}
          {tasks && tasks.needYou > 0 && (
            <a className="frame-tasks frame-tasks-need" href="/console/tasks">
              <span className="frame-tasks-label">
                {t(tasks.needYou === 1 ? "frame.tasks.needYou.one" : "frame.tasks.needYou", { n: tasks.needYou })}
              </span>
              <span className="frame-tasks-bare" aria-hidden="true">
                {tasks.needYou}
              </span>
            </a>
          )}
          {tasks && tasks.running > 0 && (
            <a className="frame-tasks" href="/console/tasks">
              <span className="frame-tasks-label">
                {t(tasks.running === 1 ? "frame.tasks.running.one" : "frame.tasks.running", { n: tasks.running })}
              </span>
              <span className="frame-tasks-bare" aria-hidden="true">
                {tasks.running}
              </span>
            </a>
          )}
          {readAt && (
            <span className={reading ? "frame-read frame-read-now" : "frame-read"}>
              <span className="frame-read-label">{t("frame.readAt", { time: time(readAt) })}</span>
              <span className="frame-read-bare" aria-hidden="true">
                {time(readAt)}
              </span>
              <span className="frame-reading" role="status">
                {reading ? t("frame.reading") : ""}
              </span>
            </span>
          )}
          {onReadAgain && (
            <button type="button" className={reading ? "frame-button frame-again-now" : "frame-button"} aria-label={t("frame.again")} title={t("frame.again")} onClick={onReadAgain}>
              <Icon name="again" />
            </button>
          )}
          <button
            type="button"
            className="frame-button"
            aria-label={t(dark ? "frame.theme.light" : "frame.theme.dark")}
            title={t(dark ? "frame.theme.light" : "frame.theme.dark")}
            onClick={() => setTheme(dark ? "light" : "dark")}
          >
            <Icon name={dark ? "light" : "dark"} />
          </button>
          <a
            className="frame-button"
            href={PREFERENCES_PATH}
            aria-label={t("preferences.title")}
            title={t("preferences.title")}
            aria-current={path === PREFERENCES_PATH ? "page" : undefined}
          >
            <Icon name="preferences" />
          </a>
        </header>

        {warnings.length > 0 && (
          <div className="frame-warning" role="alert">
            <ul>
              {warnings.map((c) => (
                <li key={c.vendor}>
                  {t(c.status === "expired" ? "frame.warning.expired" : "frame.warning.unknown", {
                    vendor: t(`connections.vendor.${c.vendor}` as TextKey),
                  })}
                  {c.lastError && " " + t("frame.warning.since", { when: time(c.lastError.when, true) })}
                </li>
              ))}
            </ul>
            {path !== "/console/connections" && <a href="/console/connections">{t("frame.warning.link")}</a>}
          </div>
        )}

        <div className="frame-screen">{children}</div>
      </div>
    </div>
  );
}

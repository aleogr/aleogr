import { useState } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Before } from "./Before";
import { type Connection } from "./Connections";
import { record, word } from "./Overview";
import { usePlan, useStart } from "./starting";
import { Tip } from "./Tasks";
import { WhyNot } from "./WhyNot";
import "./newproject.css";
import "./guests.css";
import "./tenants.css";

// "Add tenant" on the Environment screen (docs/layout.md, "Tenants"): a
// small form, in place, and what the task will do before it starts. The
// tenant is only written in the project file, by a pull request.
const KIND = "add tenant";
// What was shown is kept in the browser while the access is raised.
export const ADD_TENANT_KEY = "aleogr.addTenant";
// How many a closed environment takes for now (decision 69).
export const MAX_TENANTS = 9;
const NAME = /^[a-z][a-z0-9]{2,13}$/;
const NEVER = ["dev", "prd"];

// Why a name does not serve, or nothing.
export function wrongName(name: string, tenants: string[], components: string[], environments: string[]): TextKey | null {
  if (!NAME.test(name)) return "tenant.name.bad";
  if (NEVER.includes(name)) return "new.name.never";
  if (tenants.includes(name)) return "tenant.name.taken";
  if (components.includes(name)) return "tenant.name.component";
  if (environments.includes(name)) return "tenant.name.environment";
  return null;
}

// The tenant a task kept in the browser was about, when it is of this
// environment.
function tenantOf(body: string | null, project: string, environment: string): string {
  try {
    const input = record(record(JSON.parse(body ?? "null")).input);
    return input.project === project && input.environment === environment ? word(input.tenant) : "";
  } catch {
    return "";
  }
}

export function AddTenant({
  project,
  environment,
  repository,
  closed,
  tenants,
  components,
  environments,
  address,
  connections,
  search = "",
  leave = (to: string) => window.location.assign(to),
}: {
  project: string;
  environment: string;
  repository: { owner: string; name: string };
  closed: boolean;
  tenants: string[];
  components: string[];
  // Every environment of the project: a tenant takes the name of none.
  environments: string[];
  address: (tenant: string) => string | null;
  connections: Connection[] | null;
  search?: string;
  leave?: (to: string) => void;
}) {
  const { t } = useI18n();
  const { start, busy, failed, before } = useStart({
    storage: ADD_TENANT_KEY,
    back: `/console/projects/${encodeURIComponent(project)}/${encodeURIComponent(environment)}`,
    vendor: "github",
    search,
    leave,
  });
  // Back from the vendor, what shows is what was shown before leaving.
  const was = tenantOf(before, project, environment);
  const [open, setOpen] = useState(was !== "");
  const [name, setName] = useState(was);
  const [next, setNext] = useState(was !== "");
  const [wrong, setWrong] = useState<TextKey | null>(null);
  const body = JSON.stringify({ kind: KIND, input: { owner: repository.owner, name: repository.name, project, environment, tenant: name } });
  const planned = usePlan(open && next ? body : "");
  const plan = open && next && planned.state === "read" ? planned.plan : null;

  if (closed && tenants.length >= MAX_TENANTS) {
    return <p className="environment-note tenant-full">{t("tenant.full", { environment, max: MAX_TENANTS })}</p>;
  }
  if (!open) {
    return (
      <button type="button" className="new-dashed guests-add" onClick={() => setOpen(true)}>
        <span aria-hidden="true">{t("new.plus")}</span> {t("tenant.add")}
      </button>
    );
  }
  const close = () => {
    setOpen(false);
    setNext(false);
    setName("");
    setWrong(null);
  };
  const cancel = (
    <button type="button" className="automation-button automation-tonal" disabled={busy} onClick={close}>
      {t("automation.cancel")}
    </button>
  );
  const where = address(name);
  return (
    <form
      className="guests-form tenant-form"
      aria-label={t("tenant.add")}
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (plan) return start(body);
        const why = wrongName(name, tenants, components, environments);
        setWrong(why);
        setNext(!why);
      }}
    >
      {!next ? (
        <>
          <label htmlFor="tenant-name">{t("tenant.name")}</label>
          <input
            id="tenant-name"
            type="text"
            autoComplete="off"
            autoCapitalize="none"
            autoFocus
            spellCheck={false}
            value={name}
            aria-invalid={!!wrong}
            aria-describedby="tenant-name-about"
            onChange={(e) => {
              setName(e.target.value.trim());
              setWrong(null);
            }}
          />
          {wrong && (
            <p className="guests-failed" role="alert">
              {t(wrong, { environment })}
            </p>
          )}
          <p id="tenant-name-about">{t("tenant.name.note")}</p>
          <dl className="tenant-facts">
            <div>
              <dt>{t("overview.column.address")}</dt>
              <dd>
                {name && !wrongName(name, [], [], []) && where ? where : t("tenant.address.later")}
                {closed && <span className="environment-small">{t("tenant.address.closed")}</span>}
              </dd>
            </div>
            <div>
              <dt>
                {t("environment.column.model")} <Tip text={t("tenant.model.tip")} />
              </dt>
              <dd>{t("tenant.model.shared")}</dd>
            </div>
          </dl>
        </>
      ) : (
        <h3>{t("tenant.title", { name, environment })}</h3>
      )}
      {next && planned.state === "asking" && <p>{t("overview.reading")}</p>}
      {next && (planned.state === "unread" || planned.state === "refused") && (
        <p className="guests-failed" role="alert">
          {planned.state === "unread" ? t("starting.plan.unread") : `${t("starting.failed.invalid")} ${planned.detail}`}
        </p>
      )}
      {plan && (
        <>
          <Before plan={plan} connections={connections} />
          <p className="new-not">{t("tenant.not")}</p>
        </>
      )}
      {failed && (
        <p className="guests-failed" role="alert">
          <WhyNot failed={failed} vendor="github" />
        </p>
      )}
      <div className="automation-actions">
        {cancel}
        {!next && (
          <button type="submit" className="automation-button" disabled={name === ""}>
            {t("promote.next")}
          </button>
        )}
        {plan && (
          <button type="submit" className="automation-button" disabled={busy}>
            {t("automation.start")}
          </button>
        )}
      </div>
    </form>
  );
}

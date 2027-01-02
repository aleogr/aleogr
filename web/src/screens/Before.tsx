import type { ReactNode } from "react";
import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Changes } from "./Changes";
import type { Connection } from "./Connections";

// What a task will do, shown before it starts (docs/layout.md, "Before it
// starts"): each thing with where and its cost, and the access it needs.
// Of a removal, back says whether what goes can come back, and until how
// long what stays does. now is the amount before the task, in a plan that
// compares a month now and after; with after it is how a thing is before and
// after, and not an amount.
export type Line = { what: string; where: string; cost?: string; now?: string; after?: string; back?: string; until?: string; worst?: string };
export type Plan = { name: string; before: Line[]; stays?: Line[]; monthly?: Line[]; cost?: string; costNote?: string; steps: string[]; needs: { vendor: string; write: boolean }[] };

// What goes and what stays, in a removal (docs/layout.md, "Removing"). On a
// phone each value stands under its title.
export function Removal({ goes, stays }: { goes: Line[]; stays: Line[] }) {
  const { t } = useI18n();
  const part = (title: TextKey, last: TextKey, lines: Line[], value: (line: Line) => string | undefined) => (
    <section aria-label={t(title)}>
      <h3>{t(title)}</h3>
      <table className="new-table new-leaves">
        <thead>
          <tr>
            <th scope="col">{t("new.column.what")}</th>
            <th scope="col">{t("new.column.where")}</th>
            <th scope="col">{t(last)}</th>
          </tr>
        </thead>
        <tbody>
          {lines.map((line) => (
            <tr key={line.what}>
              <td>{line.what}</td>
              <td className="new-where" data-title={t("new.column.where")}>
                {line.where}
              </td>
              <td className="new-where" data-title={t(last)}>
                {value(line) || t("remove.noEnd")}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
  return (
    <>
      {part("remove.goes", "remove.column.back", goes, (l) => l.back)}
      {part("remove.stays", "remove.column.until", stays, (l) => l.until)}
    </>
  );
}

// Whether a plan says how things are before and after it, and not what it
// makes (docs/layout.md, "Launching", part 5).
export const alters = (lines: Line[]) => lines.some((l) => l.after);

export function Alters({ lines, same }: { lines: Line[]; same: Line[] }) {
  const { t } = useI18n();
  return (
    <>
      <Changes rows={lines.map((l) => [l.what, l.now ?? "", l.after ?? ""])} first="new.column.what" />
      {same.length > 0 && (
        <section aria-labelledby="open-same">
          <h3 id="open-same">{t("open.same")}</h3>
          <table className="new-table">
            <thead>
              <tr>
                <th scope="col">{t("new.column.what")}</th>
                <th scope="col">{t("new.column.where")}</th>
              </tr>
            </thead>
            <tbody>
              {same.map((line) => (
                <tr key={line.what}>
                  <td>{line.what}</td>
                  <td className="new-where">{line.where}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  );
}

// Whether a plan compares the cost of a month now and after.
export const compares = (lines: Line[]) => lines.some((l) => l.now);

// The cost of a month, now and after (docs/layout.md, "Shared platform").
// The last line is the total.
export function Monthly({ lines, note }: { lines: Line[]; note?: string }) {
  const { t } = useI18n();
  const row = (line: Line) => (
    <tr key={line.what}>
      <td>{line.what}</td>
      <td className="new-where" data-title={t("new.column.now")}>
        {line.now}
      </td>
      <td className="new-where" data-title={t("new.column.after")}>
        {line.cost}
      </td>
    </tr>
  );
  return (
    <section aria-label={t("platform.start.cost")}>
      <h3>{t("platform.start.cost")}</h3>
      <table className="new-table new-leaves new-monthly">
        <thead>
          <tr>
            <th scope="col">{t("new.column.what")}</th>
            <th scope="col">{t("new.column.now")}</th>
            <th scope="col">{t("new.column.after")}</th>
          </tr>
        </thead>
        <tbody>{lines.slice(0, -1).map(row)}</tbody>
        <tfoot>{lines.slice(-1).map(row)}</tfoot>
      </table>
      {note && <p className="new-note">{note}</p>}
    </section>
  );
}

// What the thing costs each month once it is there, expected and at worst
// (docs/layout.md, "Launching"). The last line is the total.
export function Expected({ lines, note }: { lines: Line[]; note?: string }) {
  const { t } = useI18n();
  const row = (line: Line) => (
    <tr key={line.what}>
      <td>{line.what}</td>
      <td className="new-where" data-title={t("launch.expected")}>
        {line.cost}
      </td>
      <td className="new-where" data-title={t("launch.worst")}>
        {line.worst}
      </td>
    </tr>
  );
  return (
    <section aria-label={t("launch.cost")}>
      <h3>{t("launch.cost")}</h3>
      <table className="new-table new-leaves new-monthly">
        <thead>
          <tr>
            <th scope="col">{t("new.column.what")}</th>
            <th scope="col">{t("launch.expected")}</th>
            <th scope="col">{t("launch.worst")}</th>
          </tr>
        </thead>
        <tbody>{lines.slice(0, -1).map(row)}</tbody>
        <tfoot>{lines.slice(-1).map(row)}</tfoot>
      </table>
      {note && <p className="new-note">{note}.</p>}
    </section>
  );
}

export function Before({ plan, connections, middle, agree }: { plan: Plan; connections: Connection[] | null; middle?: ReactNode; agree?: ReactNode }) {
  const { t } = useI18n();
  const changes = alters(plan.before);
  return (
    <>
      {changes && <Alters lines={plan.before} same={plan.stays ?? []} />}
      {plan.monthly && (
        <>
          <Expected lines={plan.monthly} note={plan.costNote} />
          {agree}
        </>
      )}
      {changes ? null : plan.stays ? (
        <Removal goes={plan.before} stays={plan.stays} />
      ) : compares(plan.before) ? (
        <Monthly lines={plan.before} note={plan.costNote} />
      ) : (
        <section aria-labelledby="new-will">
          <h3 id="new-will">{t("new.will")}</h3>
          <table className="new-table">
            <thead>
              <tr>
                <th scope="col">{t("new.column.what")}</th>
                <th scope="col">{t("new.column.where")}</th>
                <th scope="col">{t("new.column.cost")}</th>
              </tr>
            </thead>
            <tbody>
              {plan.before.map((line, n) => (
                <tr key={n} className={line.cost ? "new-line-cost" : undefined}>
                  <td>{line.what}</td>
                  <td className="new-where">{line.where}</td>
                  <td className="new-cost">{line.cost || t("new.cost.none")}</td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr>
                <td>
                  {t("new.total", { n: plan.steps.length })}
                  {plan.costNote && !plan.monthly && <span className="new-note new-total-note">{plan.costNote}</span>}
                </td>
                <td className="new-where" />
                <td className="new-cost">{plan.cost || t("new.cost.none")}</td>
              </tr>
            </tfoot>
          </table>
        </section>
      )}
      {middle}
      {plan.stays && plan.costNote && !changes && (
        <section aria-labelledby="remove-cost">
          <h3 id="remove-cost">{t("new.column.cost")}</h3>
          <p className="new-not">{plan.costNote}.</p>
          {agree}
        </section>
      )}
      <section aria-labelledby="new-access">
        <h3 id="new-access">{t("new.access")}</h3>
        <table className="new-table">
          <thead>
            <tr>
              <th scope="col">{t("new.column.connection")}</th>
              <th scope="col">{t("new.column.now")}</th>
              <th scope="col">{t("new.column.task")}</th>
            </tr>
          </thead>
          <tbody>
            {(connections ?? []).map((c) => {
              // A task may ask for both accesses of a vendor: writing is the one
              // that has to go up.
              const needs = plan.needs.filter((n) => n.vendor === c.vendor);
              const need = needs.find((n) => n.write) ?? needs[0];
              const now = c.status !== "connected" ? t("new.access.none") : t(c.access === "write" ? "new.access.write" : "new.access.read");
              return (
                <tr key={c.vendor}>
                  <td>{t(`connections.vendor.${c.vendor}` as TextKey)}</td>
                  <td className="new-cost">{now}</td>
                  <td className="new-where">
                    {!need ? t("new.access.notNeeded") : !need.write || c.access === "write" ? t("new.access.enough") : t(c.vendor === "gcp" ? "new.access.raised.gcp" : c.vendor === "cloudflare" ? "new.access.raised.cloudflare" : "new.access.raised")}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </section>
      {plan.stays && !plan.costNote && <p className="new-not">{plan.cost || t("new.cost.none")}.</p>}
    </>
  );
}

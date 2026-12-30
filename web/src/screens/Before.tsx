import { useI18n, type TextKey } from "../i18n/I18nProvider";
import type { Connection } from "./Connections";

// What a task will do, shown before it starts (docs/layout.md, "Before it
// starts"): each thing with where and its cost, and the access it needs.
export type Line = { what: string; where: string; cost?: string };
export type Plan = { name: string; before: Line[]; cost?: string; costNote?: string; steps: string[]; needs: { vendor: string; write: boolean }[] };

export function Before({ plan, connections }: { plan: Plan; connections: Connection[] | null }) {
  const { t } = useI18n();
  return (
    <>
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
                {plan.costNote && <span className="new-note new-total-note">{plan.costNote}</span>}
              </td>
              <td className="new-where" />
              <td className="new-cost">{plan.cost || t("new.cost.none")}</td>
            </tr>
          </tfoot>
        </table>
      </section>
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
                    {!need ? t("new.access.notNeeded") : !need.write || c.access === "write" ? t("new.access.enough") : t(c.vendor === "gcp" ? "new.access.raised.gcp" : "new.access.raised")}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </section>
    </>
  );
}

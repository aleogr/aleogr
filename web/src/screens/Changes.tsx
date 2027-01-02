import { useI18n, type TextKey } from "../i18n/I18nProvider";

// What changes: each property, as it is and as it will be.
// first: what the first column is called.
export function Changes({ rows, first = "change.column.property" }: { rows: [string, string, string][]; first?: TextKey }) {
  const { t } = useI18n();
  return (
    <section aria-labelledby="change-what">
      <h3 id="change-what">{t("change.what")}</h3>
      <table className="new-table new-leaves">
        <thead>
          <tr>
            <th scope="col">{t(first)}</th>
            <th scope="col">{t("change.column.now")}</th>
            <th scope="col">{t("change.column.after")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([property, now, after]) => (
            <tr key={property}>
              <td>{property}</td>
              <td className="new-where" data-title={t("change.column.now")}>
                {now}
              </td>
              <td className="new-where" data-title={t("change.column.after")}>
                {after}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

import { useI18n } from "../i18n/I18nProvider";

// What changes: each property, as it is and as it will be.
export function Changes({ rows }: { rows: [string, string, string][] }) {
  const { t } = useI18n();
  return (
    <section aria-labelledby="change-what">
      <h3 id="change-what">{t("change.what")}</h3>
      <table className="new-table new-leaves">
        <thead>
          <tr>
            <th scope="col">{t("change.column.property")}</th>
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

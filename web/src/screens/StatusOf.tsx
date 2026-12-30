import { useI18n, type TextKey } from "../i18n/I18nProvider";
import { Sign, signOf, type Resource } from "./readings";

// The status of a resource: its sign, its word and what the vendor says.
export function StatusOf({ resource: r }: { resource: Pick<Resource, "status" | "said"> }) {
  const { t } = useI18n();
  const sign = signOf(r.status);
  const known = ["fine", "needs attention", "stopped", "absent"].includes(r.status);
  return (
    <>
      {sign && <Sign kind={sign} />}
      {t(`status.${known ? r.status : "unknown"}` as TextKey)}
      {r.said && <span className="environment-small">{t("environment.said", { said: r.said })}</span>}
    </>
  );
}

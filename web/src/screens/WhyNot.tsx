import { useI18n } from "../i18n/I18nProvider";
import { CONNECTIONS_PATH } from "./Connections";
import { TASKS_PATH, type Failed } from "./starting";

// Why a task did not start, and where to go about it: the connection that
// is missing, or the task that holds the same thing.
export function WhyNot({ failed, vendor }: { failed: Failed; vendor: string }) {
  const { t } = useI18n();
  return (
    <>
      {t(failed.key, { vendor: t(`connections.vendor.${vendor}` as "connections.vendor.gcp"), what: failed.held?.what ?? "" })} {failed.detail}
      {failed.link && (
        <>
          {" "}
          <a href={CONNECTIONS_PATH}>{t("frame.warning.link")}</a>
        </>
      )}
      {failed.held && <a href={`${TASKS_PATH}/${encodeURIComponent(failed.held.id)}`}>{t("starting.failed.held.open", { name: failed.held.name })}</a>}
    </>
  );
}

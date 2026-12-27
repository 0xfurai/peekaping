import { FormSection } from "@/components/section-card";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import Tags from "../shared/tags";
import Probe from "../shared/probe";
import LocationRule from "../shared/location-rule";
import General from "../shared/general";
import Intervals from "../shared/intervals";
import Notifications from "../shared/notifications";
import SMTPSettings from "./settings";
import Authentication from "./authentication";
import OpenRelay from "./open-relay";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const SmtpForm = () => {
  const { t } = useLocalizedTranslation();
  const { setNotifierSheetOpen, isPending } = useMonitorFormContext();

  return (
    <>
      <fieldset disabled={isPending} className="space-y-10">
        <FormSection
          title={t("ui.general")}
          description={t("monitors.form.sections.general")}
        >
          <General />
        </FormSection>

        <FormSection title={t("monitors.form.smtp.title")}>
          <SMTPSettings />
        </FormSection>

        <FormSection title={t("monitors.form.smtp.authentication_title")}>
          <Authentication />
        </FormSection>

        <FormSection title={t("monitors.form.smtp.open_relay_title")}>
          <OpenRelay />
        </FormSection>

        <FormSection title={t("monitors.form.sections.organize_title")}>
          <Tags />
          <Probe />
          <LocationRule />
        </FormSection>

        <FormSection
          title={t("monitors.form.shared.notifications.title")}
          description={t("monitors.form.sections.notifications")}
        >
          <Notifications onNewNotifier={() => setNotifierSheetOpen(true)} />
        </FormSection>

        <FormSection
          title={t("ui.intervals_retries")}
          description={t("monitors.form.sections.intervals")}
        >
          <Intervals />
        </FormSection>
      </fieldset>
    </>
  );
};

export default SmtpForm;

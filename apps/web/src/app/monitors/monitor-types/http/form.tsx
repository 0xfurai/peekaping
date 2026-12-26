import { FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import Advanced from "./advanced";
import Authentication from "./authentication";
import HttpOptions from "./options";
import { FormSection } from "@/components/section-card";
import Notifications from "../shared/notifications";
import Proxies from "../shared/proxies";
import Intervals from "../shared/intervals";
import General from "../shared/general";
import Tags from "../shared/tags";
import Probe from "../shared/probe";
import LocationRule from "../shared/location-rule";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const HttpForm = () => {
  const { t } = useLocalizedTranslation();
  const { form, setNotifierSheetOpen, setProxySheetOpen } = useMonitorFormContext();

  return (
    <>
      <FormSection
        title={t("ui.general")}
        description={t("monitors.form.sections.general")}
      >
        <General />
      </FormSection>

      <FormSection title="URL">
        <FormField
          control={form.control}
          name="url"
          render={({ field }) => (
            <FormItem>
              <FormLabel>URL</FormLabel>
              <FormControl>
                <Input placeholder="https://" {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
      </FormSection>

      <FormSection
        title={t("monitors.form.shared.notifications.title")}
        description={t("monitors.form.sections.notifications")}
      >
        <Notifications onNewNotifier={() => setNotifierSheetOpen(true)} />
      </FormSection>

      <FormSection title={t("monitors.form.sections.organize_title")}>
        <Tags />
        <Probe />
        <LocationRule />
      </FormSection>

      <FormSection title={t("monitors.form.shared.proxy.title")}>
        <Proxies onNewProxy={() => setProxySheetOpen(true)} />
      </FormSection>

      <FormSection
        title={t("ui.intervals_retries")}
        description={t("monitors.form.sections.intervals")}
      >
        <Intervals />
      </FormSection>

      <FormSection title={t("monitors.form.http.advanced.title")}>
        <Advanced />
      </FormSection>

      <FormSection title={t("monitors.form.http.authentication.title")}>
        <Authentication />
      </FormSection>

      <FormSection title={t("monitors.form.http.options.title")}>
        <HttpOptions />
      </FormSection>
    </>
  );
};

export default HttpForm;

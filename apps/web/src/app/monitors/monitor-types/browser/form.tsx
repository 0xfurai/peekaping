import { FormSection } from "@/components/section-card";
import { Checkbox } from "@/components/ui/checkbox";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import AcceptedStatusCodes from "../http/accepted-status-codes-field";
import StepsField from "./steps-field";
import General from "../shared/general";
import Intervals from "../shared/intervals";
import LocationRule from "../shared/location-rule";
import Notifications from "../shared/notifications";
import Probe from "../shared/probe";
import Tags from "../shared/tags";

const BrowserForm = () => {
  const { t } = useLocalizedTranslation();
  const { form, setNotifierSheetOpen } = useMonitorFormContext();

  return (
    <>
      <FormSection
        title={t("ui.general")}
        description={t("monitors.form.sections.general")}
      >
        <General />
      </FormSection>

      <FormSection
        title="URL"
        description={t("monitors.form.browser.description")}
      >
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

        <FormField
          control={form.control}
          name="keyword"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.form.http_keyword.keyword_label")}</FormLabel>
              <FormControl>
                <Input {...field} value={field.value ?? ""} />
              </FormControl>
              <FormDescription>{t("monitors.form.browser.keyword_description")}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <AcceptedStatusCodes />

        <FormField
          control={form.control}
          name="ignore_tls_errors"
          render={({ field }) => (
            <FormItem className="flex flex-row items-start space-x-3 space-y-0">
              <FormControl>
                <Checkbox checked={field.value ?? false} onCheckedChange={field.onChange} />
              </FormControl>
              <div className="space-y-1 leading-none">
                <FormLabel>{t("monitors.form.redis.ignore_tls_label")}</FormLabel>
                <FormDescription>{t("monitors.form.http.advanced.ignore_tls_description")}</FormDescription>
              </div>
            </FormItem>
          )}
        />
      </FormSection>

      <FormSection
        title={t("monitors.form.browser.steps_title")}
        description={t("monitors.form.browser.steps_description")}
      >
        <StepsField />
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
    </>
  );
};

export default BrowserForm;

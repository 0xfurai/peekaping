import { FormSection } from "@/components/section-card";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { FormField, FormItem, FormLabel, FormControl, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import Notifications from "../shared/notifications";
import Tags from "../shared/tags";
import Probe from "../shared/probe";
import LocationRule from "../shared/location-rule";
import Intervals from "../shared/intervals";
import General from "../shared/general";
import { useMonitorFormContext } from "../../context/monitor-form-context";

const PostgresForm = () => {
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

      <FormSection title={t("monitors.form.postgres.connection_title")}>
        <FormField
          control={form.control}
          name="database_connection_string"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.form.postgres.connection_string_label")}</FormLabel>
              <FormControl>
                <Input placeholder="postgres://user:password@host:5432/database" {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name="database_query"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.form.postgres.query_label")}</FormLabel>
              <FormControl>
                <Textarea placeholder="SELECT 1" {...field} />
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

      <FormSection
        title={t("ui.intervals_retries")}
        description={t("monitors.form.sections.intervals")}
      >
        <Intervals />
      </FormSection>
    </>
  );
};

export default PostgresForm;

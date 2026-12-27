import { FormSection } from "@/components/section-card";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import General from "../shared/general";
import Intervals from "../shared/intervals";
import Notifications from "../shared/notifications";
import Tags from "../shared/tags";

// No probe to choose: the server reports the status itself
const ManualForm = () => {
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

      <FormSection title={t("monitors.view.set_status")}>
        <FormField
          control={form.control}
          name="manual_status"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.filters.monitor_status")}</FormLabel>
              {/* The select calls back with nothing when its value is set from outside */}
              <Select value={field.value ?? ""} onValueChange={(value) => value && field.onChange(value)}>
                <FormControl>
                  <SelectTrigger data-testid="manual-status-select">
                    <SelectValue />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  <SelectItem value="up">{t("monitors.view.status.up")}</SelectItem>
                  <SelectItem value="down">{t("monitors.view.status.down")}</SelectItem>
                </SelectContent>
              </Select>
              <FormDescription>{t("monitors.form.manual.description")}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </FormSection>

      <FormSection title={t("monitors.form.sections.organize_title")}>
        <Tags />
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
        <Intervals noChecks />
      </FormSection>
    </>
  );
};

export default ManualForm;

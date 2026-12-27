import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import Advanced from "../http/advanced";
import Authentication from "../http/authentication";
import HttpOptions from "../http/options";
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

const HttpKeywordForm = () => {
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

      <FormSection title={t("monitors.form.http_keyword.keyword_validation_title")}>
        <FormField
          control={form.control}
          name="keyword"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.form.http_keyword.keyword_label")}</FormLabel>
              <FormControl>
                <Input
                  placeholder="Search keyword in plain HTML or JSON response. The search is case-sensitive."
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="keyword_is_regex"
          render={({ field }) => (
            <FormItem className="flex flex-row items-center justify-between rounded-lg border p-3 shadow-sm">
              <div className="space-y-0.5">
                <FormLabel>{t("monitors.form.http_keyword.keyword_is_regex_label")}</FormLabel>
                <FormDescription>
                  {t("monitors.form.http_keyword.keyword_is_regex_description")}
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="invert_keyword"
          render={({ field }) => (
            <FormItem className="flex flex-row items-center justify-between rounded-lg border p-3 shadow-sm">
              <div className="space-y-0.5">
                <FormLabel>{t("monitors.form.http_keyword.invert_keyword_label")}</FormLabel>
                <FormDescription>
                  {t("monitors.form.http_keyword.invert_keyword_description")}
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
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

export default HttpKeywordForm;

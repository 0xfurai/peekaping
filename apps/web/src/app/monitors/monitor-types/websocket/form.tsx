import { TypographyH4 } from "@/components/ui/typography";
import { FormSection } from "@/components/section-card";
import { Checkbox } from "@/components/ui/checkbox";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import General from "../shared/general";
import Intervals from "../shared/intervals";
import LocationRule from "../shared/location-rule";
import Notifications from "../shared/notifications";
import Probe from "../shared/probe";
import Tags from "../shared/tags";

const headersPlaceholder = `{
  "Authorization": "Bearer token"
}`;

const WebsocketForm = () => {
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

      <FormSection title="URL">
        <TypographyH4>{t("monitors.form.websocket.title")}</TypographyH4>
        <FormField
          control={form.control}
          name="url"
          render={({ field }) => (
            <FormItem>
              <FormLabel>URL</FormLabel>
              <FormControl>
                <Input placeholder="wss://" {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="subprotocols"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.form.websocket.subprotocols")}</FormLabel>
              <FormControl>
                <Input placeholder="graphql-ws" {...field} value={field.value ?? ""} />
              </FormControl>
              <FormDescription>{t("monitors.form.websocket.subprotocols_description")}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="headers"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.form.http.options.headers")}</FormLabel>
              <FormControl>
                <Textarea placeholder={headersPlaceholder} {...field} value={field.value ?? ""} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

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

        <FormField
          control={form.control}
          name="ignore_accept_header"
          render={({ field }) => (
            <FormItem className="flex flex-row items-start space-x-3 space-y-0">
              <FormControl>
                <Checkbox checked={field.value ?? false} onCheckedChange={field.onChange} />
              </FormControl>
              <div className="space-y-1 leading-none">
                <FormLabel>{t("monitors.form.websocket.ignore_accept")}</FormLabel>
                <FormDescription>{t("monitors.form.websocket.ignore_accept_description")}</FormDescription>
              </div>
            </FormItem>
          )}
        />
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

export default WebsocketForm;

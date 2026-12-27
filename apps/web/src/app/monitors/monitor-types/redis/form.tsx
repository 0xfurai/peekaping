import { FormSection } from "@/components/section-card";
import { Checkbox } from "@/components/ui/checkbox";
import { Textarea } from "@/components/ui/textarea";
import Intervals from "../shared/intervals";
import General from "../shared/general";
import Notifications from "../shared/notifications";
import Tags from "../shared/tags";
import Probe from "../shared/probe";
import LocationRule from "../shared/location-rule";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import { FormControl, FormField, FormItem, FormLabel, FormMessage, FormDescription } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const RedisForm = () => {
  const { form, setNotifierSheetOpen } = useMonitorFormContext();
  const { t } = useLocalizedTranslation();

  return (
    <>
      <FormSection
        title={t("ui.general")}
        description={t("monitors.form.sections.general")}
      >
        <General />
      </FormSection>

      <FormSection title={t("monitors.form.redis.title")}>
        <FormField
          control={form.control}
          name="databaseConnectionString"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("monitors.form.redis.connection_string_label")}</FormLabel>
              <FormControl>
                <Input
                  placeholder="redis://user:password@host:port"
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t("monitors.form.redis.connection_string_description", {
                  redis: "redis://[user:password@]host[:port][/db]",
                  rediss: "rediss://[user:password@]host[:port][/db]",
                })}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="ignoreTls"
          render={({ field }) => (
            <FormItem className="flex flex-row items-start space-x-3 space-y-0">
              <FormControl>
                <Checkbox
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
              <div className="space-y-1 leading-none">
                <FormLabel>{t("monitors.form.redis.ignore_tls_label")}</FormLabel>
                <FormDescription>
                  {t("monitors.form.redis.ignore_tls_description")}
                </FormDescription>
              </div>
            </FormItem>
          )}
        />

        {form.watch("databaseConnectionString")?.startsWith("rediss://") && (
          <>
            <FormField
              control={form.control}
              name="caCert"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("monitors.form.redis.ca_certificate_label")}</FormLabel>
                  <FormControl>
                    <Textarea
                      placeholder="-----BEGIN CERTIFICATE-----&#10;...&#10;-----END CERTIFICATE-----"
                      className="font-mono text-sm"
                      rows={6}
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t("monitors.form.redis.ca_certificate_description")}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name="clientCert"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("monitors.form.redis.client_certificate_label")}</FormLabel>
                  <FormControl>
                    <Textarea
                      placeholder="-----BEGIN CERTIFICATE-----&#10;...&#10;-----END CERTIFICATE-----"
                      className="font-mono text-sm"
                      rows={6}
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t("monitors.form.redis.client_certificate_description")}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name="clientKey"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("monitors.form.redis.client_key_label")}</FormLabel>
                  <FormControl>
                    <Textarea
                      placeholder="-----BEGIN PRIVATE KEY-----&#10;...&#10;-----END PRIVATE KEY-----"
                      className="font-mono text-sm"
                      rows={6}
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t("monitors.form.redis.client_key_description")}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </>
        )}
      </FormSection>

      <FormSection
        title={t("ui.intervals_retries")}
        description={t("monitors.form.sections.intervals")}
      >
        <Intervals />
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
    </>
  );
};

export default RedisForm;

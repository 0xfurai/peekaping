import { Input } from "@/components/ui/input";
import { FormField, FormItem, FormLabel, FormControl, FormMessage, FormDescription } from "@/components/ui/form";
import { SecretInput, SecretTextarea } from "../../components/saved-secrets";
import { Textarea } from "@/components/ui/textarea";
import { Select, SelectTrigger, SelectContent, SelectItem, SelectValue } from "@/components/ui/select";
import { useFormContext } from "react-hook-form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

export default function AppriseForm() {
  const form = useFormContext();
  const sendTo = form.watch("send_to");
  const { t } = useLocalizedTranslation();

  return (
    <>
      <FormField
        control={form.control}
        name="server_url"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.apprise.server_url_label")}</FormLabel>
            <FormControl>
              <Input placeholder="http://apprise:8000" type="url" required {...field} />
            </FormControl>
            <FormDescription>
              {t("notifications.form.apprise.server_url_description")}{" "}
              <a
                href="https://docs.peekaping.com/notifications/apprise"
                target="_blank"
                rel="noopener noreferrer"
                className="underline text-blue-600"
              >
                {t("notifications.form.apprise.docs_link")}
              </a>
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name="send_to"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.apprise.send_to_label")}</FormLabel>
            <Select
              onValueChange={(val) => {
                if (!val) {
                  return;
                }
                field.onChange(val);
              }}
              value={field.value}
            >
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem value="urls">{t("notifications.form.apprise.urls_label")}</SelectItem>
                <SelectItem value="config_key">{t("notifications.form.apprise.send_to_config_key")}</SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        )}
      />

      {sendTo === "urls" && (
        <FormField
          control={form.control}
          name="apprise_urls"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t("notifications.form.apprise.urls_label")}</FormLabel>
              <FormControl>
                <SecretTextarea
                  placeholder={"tgram://bot-token/chat-id\nmailto://user:password@example.com"}
                  className="min-h-[100px] font-mono text-sm"
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t("notifications.form.apprise.urls_description")}{" "}
                <a
                  href="https://github.com/caronc/apprise#supported-notifications"
                  target="_blank"
                  rel="noopener noreferrer"
                  className="underline text-blue-600"
                >
                  {t("notifications.form.apprise.services_link")}
                </a>
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      )}

      {sendTo === "config_key" && (
        <>
          <FormField
            control={form.control}
            name="config_key"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("notifications.form.apprise.config_key_label")}</FormLabel>
                <FormControl>
                  <SecretInput placeholder="apprise" autoComplete="new-password" {...field} />
                </FormControl>
                <FormDescription>{t("notifications.form.apprise.config_key_description")}</FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name="tags"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("notifications.form.apprise.tags_label")}</FormLabel>
                <FormControl>
                  <Input placeholder="ops, family" {...field} />
                </FormControl>
                <FormDescription>{t("notifications.form.apprise.tags_description")}</FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </>
      )}

      <FormField
        control={form.control}
        name="format"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.apprise.format_label")}</FormLabel>
            <Select
              onValueChange={(val) => {
                if (!val) {
                  return;
                }
                field.onChange(val);
              }}
              value={field.value}
            >
              <FormControl>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                <SelectItem value="text">{t("notifications.form.apprise.format_text")}</SelectItem>
                <SelectItem value="markdown">Markdown</SelectItem>
                <SelectItem value="html">HTML</SelectItem>
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name="title"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.apprise.custom_title_label")}</FormLabel>
            <FormControl>
              <Input placeholder="{{ monitor.name }} is {{ status }}" {...field} />
            </FormControl>
            <FormDescription>{t("notifications.form.apprise.custom_title_description")}</FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name="custom_message"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.apprise.custom_message_label")}</FormLabel>
            <FormControl>
              <Textarea
                placeholder="{{ monitor.name }} is {{ status }} - {{ msg }}"
                className="min-h-[100px]"
                {...field}
              />
            </FormControl>
            <FormDescription>
              {t("notifications.form.apprise.custom_message_description")}: {"{{ msg }}"}, {"{{ monitor.name }}"},{" "}
              {"{{ status }}"}, {"{{ heartbeat.* }}"}. {t("notifications.form.apprise.custom_message_description_2")}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
    </>
  );
}

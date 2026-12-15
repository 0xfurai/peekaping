import { Input } from "@/components/ui/input";
import { FormField, FormItem, FormLabel, FormControl, FormMessage, FormDescription } from "@/components/ui/form";
import { SecretInput } from "../../components/saved-secrets";
import { useFormContext } from "react-hook-form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

export default function MailkubeForm() {
  const form = useFormContext();
  const { t } = useLocalizedTranslation();

  return (
    <>
      <FormField
        control={form.control}
        name="api_key"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.mailkube.api_key_label")}</FormLabel>
            <FormControl>
              <SecretInput
                placeholder="mk_xxxxxxxxxxxxxxxxxxxx"
                {...field}
              />
            </FormControl>
            <FormDescription>
              {t("notifications.form.mailkube.api_key_description")}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
      <FormField
        control={form.control}
        name="from_email"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.mailkube.from_email_label")}</FormLabel>
            <FormControl>
              <Input placeholder="noreply@example.com" {...field} />
            </FormControl>
            <FormDescription>
              {t("notifications.form.mailkube.from_email_description")}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
      <FormField
        control={form.control}
        name="to_email"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.mailkube.to_email_label")}</FormLabel>
            <FormControl>
              <Input placeholder="recipient@example.com" {...field} />
            </FormControl>
            <FormDescription>
              {t("notifications.form.mailkube.to_email_description")}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
      <FormField
        control={form.control}
        name="cc_email"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.mailkube.cc_email_label")}</FormLabel>
            <FormControl>
              <Input placeholder="cc1@example.com, cc2@example.com" {...field} />
            </FormControl>
            <FormDescription>
              {t("notifications.form.mailkube.cc_email_description")}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
      <FormField
        control={form.control}
        name="bcc_email"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.mailkube.bcc_email_label")}</FormLabel>
            <FormControl>
              <Input placeholder="bcc1@example.com, bcc2@example.com" {...field} />
            </FormControl>
            <FormDescription>
              {t("notifications.form.mailkube.bcc_email_description")}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
      <FormField
        control={form.control}
        name="subject"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("notifications.form.mailkube.subject_label")}</FormLabel>
            <FormControl>
              <Input placeholder="{{ name }} - {{ status }}" {...field} />
            </FormControl>
            <FormDescription>
              {t("notifications.form.mailkube.subject_description")}
              <br />
              <b>{t("notifications.form.mailkube.subject_variables_label")}</b>
              <span className="block">
                <code className="text-pink-500">{"{{ msg }}"}</code>: {t("notifications.form.mailkube.subject_variables_msg")}
              </span>
              <span className="block">
                <code className="text-pink-500">{"{{ name }}"}</code>: {t("notifications.form.mailkube.subject_variables_name")}
              </span>
              <span className="block">
                <code className="text-pink-500">{"{{ status }}"}</code>: {t("notifications.form.mailkube.subject_variables_status")}
              </span>
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
    </>
  );
}

import { useFormContext } from "react-hook-form";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { SecretInput } from "../../components/saved-secrets";

export default function WxPusherForm() {
  const form = useFormContext();
  const { t } = useLocalizedTranslation();

  return (
    <FormField
      control={form.control}
      name="spt"
      render={({ field }) => (
        <FormItem>
          <FormLabel>{t("notifications.form.wxpusher.token")}</FormLabel>
          <FormControl>
            <SecretInput placeholder="SPT_…" autoComplete="new-password" {...field} />
          </FormControl>
          <FormDescription>
            {t("notifications.form.wxpusher.description")}{" "}
            <a
              href={"https://wxpusher.zjiecode.com/docs/spt.html?utm_source=peekaping&utm_medium=integration&utm_campaign=peekaping-spt&utm_content=guide-spt#get"}
              target="_blank"
              rel="noopener noreferrer"
              className="underline text-primary"
            >
              {t("notifications.form.wxpusher.guide")}
            </a>
          </FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  );
}

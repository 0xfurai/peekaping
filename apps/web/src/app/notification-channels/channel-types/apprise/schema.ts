import { z } from "zod";
import { SECRET_PLACEHOLDER, withSavedSecret } from "../../secrets";

export const appriseSchema = z.object({
  type: z.literal("apprise"),
  server_url: withSavedSecret(z.string().url({ message: "Valid server URL is required" })),
  send_to: z.enum(["urls", "config_key"]),
  apprise_urls: withSavedSecret(z.string()).optional(),
  config_key: withSavedSecret(z.string()).optional(),
  tags: z.string().optional(),
  format: z.enum(["text", "markdown", "html"]),
  title: z.string().optional(),
  custom_message: z.string().optional(),
});

export type AppriseFormValues = z.infer<typeof appriseSchema>;

export const appriseDefaultValues: AppriseFormValues = {
  type: "apprise",
  server_url: "",
  send_to: "urls",
  apprise_urls: "",
  config_key: "",
  tags: "",
  format: "text",
  title: "",
  custom_message: "",
};

// Cross-field rules, applied by the notification form's superRefine: only what the channel sends
// to is required. The server checks the same.
export function refine(data: AppriseFormValues, ctx: z.RefinementCtx) {
  const issue = (path: "apprise_urls" | "config_key", message: string) =>
    ctx.addIssue({ code: z.ZodIssueCode.custom, path: [path], message });

  if (data.send_to === "config_key") {
    const key = data.config_key ?? "";
    if (key !== SECRET_PLACEHOLDER && !/^[A-Za-z0-9_-]+$/.test(key)) {
      issue("config_key", "A configuration key of letters, digits, dashes and underscores is required");
    }
    return;
  }

  if (data.apprise_urls === SECRET_PLACEHOLDER) return;
  const urls = (data.apprise_urls ?? "").split("\n").filter((line) => line.trim() !== "");
  if (urls.length === 0) {
    issue("apprise_urls", "At least one Apprise URL is required");
  } else if (urls.some((url) => url.trim().indexOf("://") < 1)) {
    issue("apprise_urls", "Each line must be an Apprise URL, such as tgram://bot-token/chat-id");
  }
}

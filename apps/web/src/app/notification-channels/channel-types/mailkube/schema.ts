import { z } from "zod";
import { withSavedSecret } from "../../secrets";

export const mailkubeSchema = z.object({
  type: z.literal("mailkube"),
  api_key: withSavedSecret(z.string().min(1, { message: "API key is required" })),
  from_email: z.string().email({ message: "Valid sender email is required" }),
  to_email: z.string().min(1, { message: "Recipient email(s) required" }),
  cc_email: z.string().optional(),
  bcc_email: z.string().optional(),
  subject: z.string().optional(),
});

export type MailkubeFormValues = z.infer<typeof mailkubeSchema>;

export const mailkubeDefaultValues: MailkubeFormValues = {
  type: "mailkube",
  api_key: "",
  from_email: "noreply@example.com",
  to_email: "recipient@example.com",
  cc_email: "",
  bcc_email: "",
  subject: "{{ name }} - {{ status }}",
};

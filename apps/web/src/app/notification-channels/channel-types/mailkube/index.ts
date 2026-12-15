import { defineChannelType } from "../definition";
import { mailkubeSchema, mailkubeDefaultValues } from "./schema";
import MailkubeForm from "./form";

export const mailkubeChannelType = defineChannelType({
  type: "mailkube",
  displayName: "Mailkube",
  schema: mailkubeSchema,
  defaultValues: mailkubeDefaultValues,
  Form: MailkubeForm,
});

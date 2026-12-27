import { defineChannelType } from "../definition";
import { appriseSchema, appriseDefaultValues, refine } from "./schema";
import AppriseForm from "./form";

export const appriseChannelType = defineChannelType({
  type: "apprise",
  displayName: "Apprise",
  schema: appriseSchema,
  defaultValues: appriseDefaultValues,
  refine,
  Form: AppriseForm,
});

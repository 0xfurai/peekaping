import { z } from "zod";
import { monitorBaseSchema, monitorBaseDefaultValues } from "../shared/schema";

export const manualSchema = z
  .object({
    type: z.literal("manual"),
    manual_status: z.enum(["up", "down"]),
  })
  .merge(monitorBaseSchema);

export type ManualFormValues = z.infer<typeof manualSchema>;

export const manualDefaultValues: ManualFormValues = {
  type: "manual",
  manual_status: "up",
  ...monitorBaseDefaultValues,
};

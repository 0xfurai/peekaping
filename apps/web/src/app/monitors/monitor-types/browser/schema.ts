import { z } from "zod";
import { MAX_STEPS, stepSchema } from "./steps";
import { monitorBaseSchema, monitorBaseDefaultValues } from "../shared/schema";

// Whether the text is an http:// or https:// URL with a host, as the server checks it. The browser
// opens web pages only: a file:// URL would read its own disk.
const isPageUrl = (value: string): boolean => {
  try {
    new URL(value);
    return /^https?:\/\/[^/?#]/i.test(value);
  } catch {
    return false;
  }
};

export const browserSchema = z
  .object({
    type: z.literal("browser"),
    url: z.string().refine(isPageUrl, { message: "Invalid URL" }),
    // Optional, since an edited monitor that changes to this type has no value for these yet
    accepted_statuscodes: z.array(z.string()).min(1, { message: "Required" }).optional(),
    keyword: z.string().optional(),
    ignore_tls_errors: z.boolean().optional(),
    steps: z.array(stepSchema).max(MAX_STEPS).optional(),
  })
  .merge(monitorBaseSchema);

export type BrowserFormValues = z.infer<typeof browserSchema>;

export const browserDefaultValues: BrowserFormValues = {
  type: "browser",
  url: "https://example.com",
  accepted_statuscodes: ["2XX"],
  keyword: "",
  ignore_tls_errors: false,
  steps: [],
  ...monitorBaseDefaultValues,
};

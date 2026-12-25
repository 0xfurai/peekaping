import { z } from "zod";
import { monitorBaseSchema, monitorBaseDefaultValues } from "../shared/schema";

// Whether the text is a ws:// or wss:// URL with a host, as the server checks it. URL alone would
// also take "wss:example.com", which the server refuses.
const isWebSocketUrl = (value: string): boolean => {
  try {
    new URL(value);
    return /^wss?:\/\/[^/?#]/i.test(value);
  } catch {
    return false;
  }
};

// Whether the text is empty or a JSON object with only text values, as the server reads headers
const isHeaders = (value: string): boolean => {
  if (!value) return true;
  try {
    return z.record(z.string(), z.string()).safeParse(JSON.parse(value)).success;
  } catch {
    return false;
  }
};

export const websocketSchema = z
  .object({
    type: z.literal("websocket"),
    url: z.string().refine(isWebSocketUrl, { message: "Invalid URL" }),
    // Optional, since an edited monitor that changes to this type has no value for these yet
    headers: z.string().refine(isHeaders, { message: "Invalid JSON" }).optional(),
    subprotocols: z.string().optional(),
    ignore_tls_errors: z.boolean().optional(),
    ignore_accept_header: z.boolean().optional(),
  })
  .merge(monitorBaseSchema);

export type WebsocketFormValues = z.infer<typeof websocketSchema>;

export const websocketDefaultValues: WebsocketFormValues = {
  type: "websocket",
  url: "wss://example.com",
  headers: "",
  subprotocols: "",
  ignore_tls_errors: false,
  ignore_accept_header: false,
  ...monitorBaseDefaultValues,
};

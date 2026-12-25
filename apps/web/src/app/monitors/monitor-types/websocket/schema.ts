import { z } from "zod";
import { isJson } from "@/lib/utils";
import { monitorBaseSchema, monitorBaseDefaultValues } from "../shared/schema";

// Whether the text is a ws:// or wss:// URL with a host, as the server checks it
const isWebSocketUrl = (value: string): boolean => {
  try {
    return ["ws:", "wss:"].includes(new URL(value).protocol);
  } catch {
    return false;
  }
};

export const websocketSchema = z
  .object({
    type: z.literal("websocket"),
    url: z.string().refine(isWebSocketUrl, { message: "Invalid URL" }),
    // Optional, since an edited monitor that changes to this type has no value for these yet
    headers: z.string().refine(isJson, { message: "Invalid JSON" }).optional(),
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

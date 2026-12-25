import type { MonitorCreateUpdateDto, MonitorMonitorResponseDto } from "@/api";
import type { WebsocketFormValues } from "./schema";
import { formatUrlTarget, getString, parseMonitorConfig } from "../monitor-target";
import { deserializeMonitorBase, serializeMonitorBase } from "../shared/codec";

export interface WebsocketConfig {
  url: string;
  headers: string; // a JSON object, or empty
  subprotocols: string; // separated by commas
  ignore_tls_errors: boolean;
  ignore_accept_header: boolean;
}

export const formatTarget = formatUrlTarget;

export const deserialize = (data: MonitorMonitorResponseDto): WebsocketFormValues => {
  const config = parseMonitorConfig(data.config);

  return {
    type: "websocket",
    ...deserializeMonitorBase(data),
    url: getString(config, "url") ?? "",
    headers: getString(config, "headers") ?? "",
    subprotocols: getString(config, "subprotocols") ?? "",
    ignore_tls_errors: config.ignore_tls_errors === true,
    ignore_accept_header: config.ignore_accept_header === true,
  };
};

export const serialize = (values: WebsocketFormValues): MonitorCreateUpdateDto => {
  const config: WebsocketConfig = {
    url: values.url,
    headers: values.headers ?? "",
    subprotocols: values.subprotocols ?? "",
    ignore_tls_errors: values.ignore_tls_errors ?? false,
    ignore_accept_header: values.ignore_accept_header ?? false,
  };

  return {
    type: "websocket",
    ...serializeMonitorBase(values),
    config: JSON.stringify(config),
  };
};

import type { MonitorCreateUpdateDto, MonitorMonitorResponseDto } from "@/api";
import type { BrowserFormValues } from "./schema";
import { readSteps, writeSteps, type BrowserStep } from "./steps";
import { formatUrlTarget, getString, getStrings, parseMonitorConfig } from "../monitor-target";
import { deserializeMonitorBase, serializeMonitorBase } from "../shared/codec";

export interface BrowserConfig {
  url: string;
  accepted_statuscodes: string[]; // a class such as "2XX" or a code such as "200"
  keyword: string; // a text the page has to show, or empty
  ignore_tls_errors: boolean;
  steps?: Partial<BrowserStep>[]; // run in order once the page has loaded
}

export const formatTarget = formatUrlTarget;

export const deserialize = (data: MonitorMonitorResponseDto): BrowserFormValues => {
  const config = parseMonitorConfig(data.config);

  return {
    type: "browser",
    ...deserializeMonitorBase(data),
    url: getString(config, "url") ?? "",
    accepted_statuscodes: getStrings(config, "accepted_statuscodes"),
    // Not getString, which drops a text of spaces only
    keyword: typeof config.keyword === "string" ? config.keyword : "",
    ignore_tls_errors: config.ignore_tls_errors === true,
    steps: readSteps(config.steps),
  };
};

export const serialize = (values: BrowserFormValues): MonitorCreateUpdateDto => {
  const config: BrowserConfig = {
    url: values.url,
    accepted_statuscodes: values.accepted_statuscodes ?? ["2XX"],
    keyword: values.keyword ?? "",
    ignore_tls_errors: values.ignore_tls_errors ?? false,
    ...(values.steps?.length && { steps: writeSteps(values.steps) }),
  };

  return {
    type: "browser",
    ...serializeMonitorBase(values),
    config: JSON.stringify(config),
  };
};

import { describe, expect, it } from "vitest";
import { SECRET_PLACEHOLDER } from "../../secrets";
import { channelFormSchema } from "../registry";
import { appriseDefaultValues, type AppriseFormValues } from "./schema";

// The fields the form reports an error on
const errorsOf = (values: Partial<AppriseFormValues>) => {
  const result = channelFormSchema.safeParse({
    name: "Channel",
    ...appriseDefaultValues,
    server_url: "http://apprise:8000",
    ...values,
  });
  return result.success ? [] : result.error.issues.map((issue) => issue.path[0]);
};

describe("apprise channel", () => {
  it("requires only what the channel sends to", () => {
    expect(errorsOf({ send_to: "urls" })).toEqual(["apprise_urls"]);
    expect(errorsOf({ send_to: "urls", apprise_urls: "tgram://token/1" })).toEqual([]);
    expect(errorsOf({ send_to: "config_key" })).toEqual(["config_key"]);
    expect(errorsOf({ send_to: "config_key", config_key: "home_ops-1" })).toEqual([]);
  });

  it("takes one URL a line, among blank lines", () => {
    expect(errorsOf({ apprise_urls: "\ntgram://token/1\r\n\n  ntfy://topic \n" })).toEqual([]);
    expect(errorsOf({ apprise_urls: " \n " })).toEqual(["apprise_urls"]);
    expect(errorsOf({ apprise_urls: "tgram://token/1\nntfy.sh/topic" })).toEqual(["apprise_urls"]);
    expect(errorsOf({ apprise_urls: "://topic" })).toEqual(["apprise_urls"]);
  });

  it("refuses a key the server can't have", () => {
    expect(errorsOf({ send_to: "config_key", config_key: "../del/home" })).toEqual(["config_key"]);
  });

  it("accepts the saved URLs and key, which the form holds as the placeholder", () => {
    expect(errorsOf({ send_to: "urls", apprise_urls: SECRET_PLACEHOLDER })).toEqual([]);
    expect(errorsOf({ send_to: "config_key", config_key: SECRET_PLACEHOLDER })).toEqual([]);
  });
});

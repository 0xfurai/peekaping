import { describe, expect, it } from "vitest";
import { ntfyDefaultValues, ntfySchema } from "./schema";

describe("ntfySchema", () => {
  it("keeps a saved channel's choice to ignore TLS errors, so saving the channel again keeps it", () => {
    const saved = { ...ntfyDefaultValues, ignore_tls_errors: true };

    expect(ntfySchema.parse(saved).ignore_tls_errors).toBe(true);
  });

  it("verifies certificates unless the channel says otherwise", () => {
    expect(ntfyDefaultValues.ignore_tls_errors).toBe(false);
  });
});

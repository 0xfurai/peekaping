import { describe, expect, it } from "vitest";
import { smtpDefaultValues, smtpSchema } from "./schema";

describe("smtpDefaultValues", () => {
  // A new channel used to be filled with cc@example.com and bcc@example.com as real values, and the
  // server sent to them
  it("has no CC or BCC address of its own", () => {
    expect(smtpDefaultValues.cc).toBe("");
    expect(smtpDefaultValues.bcc).toBe("");
  });

  it("passes the schema with CC and BCC empty", () => {
    expect(smtpSchema.safeParse(smtpDefaultValues).success).toBe(true);
  });
});

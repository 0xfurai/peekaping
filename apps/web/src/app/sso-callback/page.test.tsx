import { describe, expect, it } from "vitest";
import { getAuthConfigQueryKey } from "@/api/@tanstack/react-query.gen";
import { renderAs, text } from "@/test-support/render-with-me";
import { SsoFailure } from "./page";

const failure = (accountUnverified: boolean, accountEmails: boolean) =>
  renderAs(
    { instanceAdmin: false, role: "member" },
    <SsoFailure message="Refused" accountUnverified={accountUnverified} />,
    "/sso/callback",
    (queryClient) => queryClient.setQueryData(getAuthConfigQueryKey(), { data: { accountEmails } })
  );

describe("SsoFailure", () => {
  it("says why and leads back to the sign-in page", () => {
    const html = failure(false, true);
    expect(html).toContain("Refused");
    expect(html).toContain('href="/login"');
    expect(html).not.toContain("/forgot-password");
  });

  it("leads someone who came with an invite back to a sign-in that keeps it", () => {
    const html = renderAs(
      { instanceAdmin: false, role: "member" },
      <SsoFailure message="Refused" inviteToken="pki_1" />,
      "/sso/callback"
    );
    expect(html).toContain('href="/login?next=%2Finvite%2Fpki_1"');
  });

  it("offers a password reset for an account with an unverified address, if the install can send one", () => {
    expect(failure(true, true)).toContain('href="/forgot-password"');
    expect(failure(true, true)).toContain(text("auth.login.forgot_password"));
    expect(failure(true, false)).not.toContain("/forgot-password");
  });
});

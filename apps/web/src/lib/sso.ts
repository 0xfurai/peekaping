import { isAxiosError } from "axios";
import { getInvitesByToken } from "@/api/sdk.gen";
import type { AuthSsoErrorBody } from "@/api/types.gen";

// A sign-in at the SSO provider that this tab started: the server's proof of it, which goes back
// with the provider's code, and the invite the visitor came from. It lives in the tab's session
// storage, so that a callback address opened in any other browser or tab signs nobody in.
export type SsoFlow = { flow: string; inviteToken?: string };

const STORAGE_KEY = "sso-flow";

export const saveSsoFlow = (flow: SsoFlow, storage: Storage = sessionStorage) =>
  storage.setItem(STORAGE_KEY, JSON.stringify(flow));

/** The sign-in this tab started, once: reading it forgets it, as the provider's code works once. */
export const takeSsoFlow = (storage: Storage = sessionStorage): SsoFlow | null => {
  const saved = storage.getItem(STORAGE_KEY);
  storage.removeItem(STORAGE_KEY);
  if (!saved) return null;
  try {
    const parsed = JSON.parse(saved) as Partial<SsoFlow> | null;
    if (typeof parsed?.flow !== "string") return null;
    return { flow: parsed.flow, ...(typeof parsed.inviteToken === "string" ? { inviteToken: parsed.inviteToken } : {}) };
  } catch {
    return null;
  }
};

const INVITE_CHECK_TIMEOUT_MS = 5000;

/**
 * Where a finished sign-in leads. Someone who had an account still has to accept the invite they came
 * from. A new account joined with it, which spent it. The session waits for this, so an invite check
 * that doesn't answer in time counts as no invite to accept.
 */
export const pathAfterSso = async (inviteToken?: string, timeoutMs = INVITE_CHECK_TIMEOUT_MS): Promise<string> => {
  if (!inviteToken) return "/";
  const { data } = await getInvitesByToken({ path: { token: inviteToken }, signal: AbortSignal.timeout(timeoutMs) });
  return data?.data.valid ? `/invite/${encodeURIComponent(inviteToken)}` : "/";
};

const ERROR_KEYS: Record<AuthSsoErrorBody["code"], string> = {
  SSO_UNAVAILABLE: "auth.sso.errors.unavailable",
  SSO_EXPIRED: "auth.sso.errors.expired",
  SSO_REFUSED: "auth.sso.errors.expired",
  SSO_NO_EMAIL: "auth.sso.errors.email_unverified",
  SSO_EMAIL_UNVERIFIED: "auth.sso.errors.email_unverified",
  SSO_NO_ACCOUNT: "auth.sso.errors.no_account",
  SSO_ACCOUNT_UNVERIFIED: "auth.sso.errors.account_unverified",
  SSO_ACCOUNT_DISABLED: "auth.sso.errors.account_disabled",
  SSO_WRONG_CODE: "auth.sso.errors.wrong_code",
};

/** The code of a refused SSO sign-in, or undefined for any other failure. */
export const ssoErrorCode = (error: unknown): AuthSsoErrorBody["code"] | undefined => {
  if (!isAxiosError(error)) return undefined;
  const code = error.response?.data?.error?.code;
  return typeof code === "string" && code in ERROR_KEYS ? (code as AuthSsoErrorBody["code"]) : undefined;
};

/** The translation key that words a failed SSO sign-in, or undefined for one the caller words. */
export const ssoErrorKey = (error: unknown): string | undefined => {
  const code = ssoErrorCode(error);
  if (code) return ERROR_KEYS[code];
  return isAxiosError(error) && error.response?.status === 429 ? "auth.errors.rate_limited" : undefined;
};

import { isAxiosError } from "axios";

// A public status page with a password (PP-41). Its visitor trades the password for a token, which
// the server takes for 30 days or until the password changes (status_page.password.go). The browser
// keeps the token for each page.

const storageKey = (slug: string) => `status-page-token:${slug}`;

/** The token of a page the visitor unlocked before. The server decides whether it still works. */
export const savedUnlockToken = (slug: string): string | null => {
  try {
    return localStorage.getItem(storageKey(slug));
  } catch {
    // A browser that blocks storage asks for the password on every load
    return null;
  }
};

export const saveUnlockToken = (slug: string, token: string) => {
  try {
    localStorage.setItem(storageKey(slug), token);
  } catch {
    // As above
  }
};

const refusal = (error: unknown): { code?: string; slug?: string } | undefined => {
  if (!isAxiosError(error) || error.response?.status !== 403) return undefined;
  return (error.response.data as { error?: { code?: string; slug?: string } } | undefined)?.error;
};

/** The slug of the page whose password a public status page request lacked, else null. */
export const lockedStatusPage = (error: unknown): string | null => {
  const refused = refusal(error);
  return refused?.code === "STATUS_PAGE_PASSWORD_REQUIRED" ? (refused.slug ?? null) : null;
};

/** The translation key for why a password didn't unlock the page. */
export const unlockFailure = (error: unknown): string => {
  if (refusal(error)?.code === "STATUS_PAGE_PASSWORD_WRONG") return "status.password.wrong";
  if (isAxiosError(error) && error.response?.status === 429) return "status.password.too_many_attempts";
  return "status.password.failed";
};

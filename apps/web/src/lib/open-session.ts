import { isAxiosError } from "axios";

// A session the server refuses right after it opened it would be opened again without end. An
// opening this soon after the last one waits for the user instead.
const REOPEN_AFTER_MS = 5_000;

export const opensAgainTooSoon = (openedAt: number | null, now: number): boolean =>
  openedAt !== null && now - openedAt < REOPEN_AFTER_MS;

/** The translation key that words a session the server did not open. */
export const openSessionErrorKey = (error: unknown): string =>
  isAxiosError(error) && error.response?.status === 403
    ? "login_off.address_not_allowed"
    : "auth.errors.generic";

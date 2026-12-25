import axios from "axios";

// How the websocket gets a fresh access token when the server refuses or closes its socket for an
// expired one.

export type TokenRefresh =
  | { kind: "refreshed"; accessToken: string; refreshToken: string }
  // The server turned the refresh token down (or there is none): the session is over, sign out
  | { kind: "rejected" }
  // The refresh did not get an answer (network error, 5xx): the tokens may still be good, so keep
  // them and try again later
  | { kind: "failed" };

export type RefreshRequest = (refreshToken: string) => Promise<{ accessToken?: string; refreshToken?: string } | undefined>;

const isRejection = (error: unknown) => {
  if (!axios.isAxiosError(error)) return false;
  const status = error.response?.status;
  return status === 401 || status === 403;
};

/**
 * Asks for new tokens with the refresh token. Only an answer of 401 or 403 (or having no refresh
 * token) says the session is over; any other failure leaves the tokens alone.
 */
export async function refreshSocketTokens(
  refreshToken: string | null | undefined,
  request: RefreshRequest,
): Promise<TokenRefresh> {
  if (!refreshToken) return { kind: "rejected" };
  try {
    const data = await request(refreshToken);
    if (!data?.accessToken) return { kind: "failed" };
    return { kind: "refreshed", accessToken: data.accessToken, refreshToken: data.refreshToken ?? refreshToken };
  } catch (error) {
    return isRejection(error) ? { kind: "rejected" } : { kind: "failed" };
  }
}

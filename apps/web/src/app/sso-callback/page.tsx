import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { AlertCircle } from "lucide-react";
import { getInvitesByToken, postAuthSso2Fa, postAuthSsoCallback } from "@/api/sdk.gen";
import type { AuthLoginResponse } from "@/api/types.gen";
import { TwoFADialog } from "@/app/login/components/two-fa-dialog";
import { AuthPageShell } from "@/components/auth-page-shell";
import { Loading } from "@/components/loading";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useAccountEmails } from "@/hooks/useAccountEmails";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { inviteNextPath } from "@/lib/next-path";
import { ssoErrorCode, ssoErrorKey, takeSsoFlow } from "@/lib/sso";
import { workspaceErrorMessage } from "@/lib/workspace-errors";
import { useAuthStore } from "@/store/auth";

type Failure = { message: string; accountUnverified?: boolean; inviteToken?: string };

export function SsoFailure({ message, accountUnverified, inviteToken }: Failure) {
  const { t } = useLocalizedTranslation();
  const accountEmails = useAccountEmails();
  return (
    <div className="grid gap-4">
      <Alert variant="destructive">
        <AlertCircle className="h-4 w-4" />
        <AlertTitle>{t("common.error")}</AlertTitle>
        <AlertDescription>{message}</AlertDescription>
      </Alert>
      {/* A reset link proves the address, after which SSO opens the account */}
      {accountUnverified && accountEmails && (
        <Button asChild>
          <Link to="/forgot-password">{t("auth.login.forgot_password")}</Link>
        </Button>
      )}
      <Button asChild variant="outline">
        <Link to={inviteToken ? inviteNextPath(inviteToken) : "/login"}>{t("auth.forgot.back_to_login")}</Link>
      </Button>
    </div>
  );
}

// Where the SSO provider returns to, with a code that the server turns into a session
export default function SsoCallbackPage() {
  const { t } = useLocalizedTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const setTokens = useAuthStore((state) => state.setTokens);
  const setUser = useAuthStore((state) => state.setUser);
  const [failure, setFailure] = useState<Omit<Failure, "inviteToken"> | null>(null);
  const [twoFaToken, setTwoFaToken] = useState<string | null>(null);
  const [verifying, setVerifying] = useState(false);
  const [codeError, setCodeError] = useState<string | null>(null);
  const inviteToken = useRef<string | undefined>(undefined);
  // The code works once, and React runs an effect twice in development
  const started = useRef(false);

  const messageOf = (error: unknown): string => {
    const key = ssoErrorKey(error);
    return key ? t(key) : workspaceErrorMessage(error, t, t("auth.errors.generic"));
  };

  const enter = async (login: AuthLoginResponse) => {
    // Someone who had an account still has to accept the invite they came from. A new account
    // joined with it, which spent it.
    let next = "/";
    const token = inviteToken.current;
    if (token) {
      const { data } = await getInvitesByToken({ path: { token } });
      if (data?.data.valid) next = `/invite/${encodeURIComponent(token)}`;
    }
    setTokens(login.accessToken, login.refreshToken);
    setUser(login.user);
    navigate(next, { replace: true });
  };

  const finish = async () => {
    const flow = takeSsoFlow();
    inviteToken.current = flow?.inviteToken;
    const code = params.get("code");
    const state = params.get("state");
    // No flow: another browser or tab started this sign-in. No code: the provider refused it, or
    // the visitor cancelled.
    if (!flow || !code || !state) {
      setFailure({ message: t("auth.sso.errors.expired") });
      return;
    }
    try {
      const { data } = await postAuthSsoCallback({ body: { ...flow, code, state }, throwOnError: true });
      if (data.data.login) await enter(data.data.login);
      else setTwoFaToken(data.data.twoFaToken);
    } catch (error) {
      setFailure({ message: messageOf(error), accountUnverified: ssoErrorCode(error) === "SSO_ACCOUNT_UNVERIFIED" });
    }
  };

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    void finish();
    // Once, for the address the provider returned to
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const submitCode = async (code: string) => {
    if (!twoFaToken) return;
    setCodeError(null);
    setVerifying(true);
    try {
      const { data } = await postAuthSso2Fa({ body: { twoFaToken, code }, throwOnError: true });
      await enter(data.data);
    } catch (error) {
      if (ssoErrorCode(error) === "SSO_EXPIRED") setFailure({ message: messageOf(error) });
      else setCodeError(messageOf(error));
    } finally {
      setVerifying(false);
    }
  };

  return (
    <AuthPageShell>
      {failure ? (
        <SsoFailure {...failure} inviteToken={inviteToken.current} />
      ) : twoFaToken ? (
        <TwoFADialog onSubmit={({ code }) => void submitCode(code)} error={codeError} loading={verifying} />
      ) : (
        <Loading />
      )}
    </AuthPageShell>
  );
}

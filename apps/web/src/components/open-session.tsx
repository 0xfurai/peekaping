import { useEffect, useRef } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AlertCircle } from "lucide-react";
import { getAuthConfigQueryKey, postAuthOpenSessionMutation } from "@/api/@tanstack/react-query.gen";
import { AuthPageShell } from "@/components/auth-page-shell";
import { Loading } from "@/components/loading";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { opensAgainTooSoon, openSessionErrorKey } from "@/lib/open-session";
import { useAuthStore } from "@/store/auth";

// When this page last got a session. It outlives the component, which unmounts once there is one.
let openedAt: number | null = null;

// What an install without login (DISABLE_AUTH) shows in place of the login page: it gets a session
// without asking for anything, and the app then opens at the address the visitor came to.
export function OpenSession() {
  const setTokens = useAuthStore((state) => state.setTokens);
  const queryClient = useQueryClient();
  const setUser = useAuthStore((state) => state.setUser);
  // React runs an effect twice in development
  const started = useRef(false);
  const tooSoon = useRef(opensAgainTooSoon(openedAt, Date.now()));

  const { mutate, error, isPending } = useMutation({
    ...postAuthOpenSessionMutation(),
    onSuccess: ({ data }) => {
      openedAt = Date.now();
      // Signing in empties the cache (main.tsx). The app then needs to know at once that login is off
      const config = queryClient.getQueryData(getAuthConfigQueryKey());
      setTokens(data.accessToken, data.refreshToken);
      queryClient.setQueryData(getAuthConfigQueryKey(), config);
      setUser(data.user);
    },
  });

  useEffect(() => {
    if (started.current || tooSoon.current) return;
    started.current = true;
    mutate({});
  }, [mutate]);

  if (!isPending && (error || tooSoon.current)) {
    return <OpenSessionFailure messageKey={openSessionErrorKey(error)} onRetry={() => mutate({})} />;
  }
  return <Loading />;
}

export function OpenSessionFailure({ messageKey, onRetry }: { messageKey: string; onRetry: () => void }) {
  const { t } = useLocalizedTranslation();
  return (
    <AuthPageShell>
      <div className="grid gap-4">
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertTitle>{t("common.error")}</AlertTitle>
          <AlertDescription>{t(messageKey, { origin: window.location.origin })}</AlertDescription>
        </Alert>
        <Button type="button" variant="outline" onClick={onRetry}>
          {t("common.retry")}
        </Button>
      </div>
    </AuthPageShell>
  );
}

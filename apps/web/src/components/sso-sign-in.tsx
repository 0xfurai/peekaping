import { useEffect, useState } from "react";
import { AlertCircle, Loader2 } from "lucide-react";
import { postAuthSsoStart } from "@/api/sdk.gen";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useAuthConfig } from "@/hooks/useAuthConfig";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { saveSsoFlow, ssoErrorKey } from "@/lib/sso";

// The button that signs in at the install's SSO provider, or nothing without one. It leaves the app
// for the provider's page, which returns to /sso/callback. Beside a password form it comes after
// an "or".
export function SsoSignIn({ inviteToken }: { inviteToken?: string }) {
  const { t } = useLocalizedTranslation();
  const { config } = useAuthConfig();
  const [starting, setStarting] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);

  // Back from the provider's page, the browser may show this one as it was left: still starting
  useEffect(() => {
    const restored = (event: PageTransitionEvent) => {
      if (event.persisted) setStarting(false);
    };
    window.addEventListener("pageshow", restored);
    return () => window.removeEventListener("pageshow", restored);
  }, []);

  if (!config?.ssoProviderName) return null;

  const start = async () => {
    setFailure(null);
    setStarting(true);
    try {
      const { data } = await postAuthSsoStart({ throwOnError: true });
      saveSsoFlow({ flow: data.data.flow, inviteToken });
      window.location.assign(data.data.authorizationUrl);
    } catch (error) {
      setFailure(t(ssoErrorKey(error) ?? "auth.errors.generic"));
      setStarting(false);
    }
  };

  return (
    <div className="grid gap-4">
      {config.passwordLogin && (
        <div className="flex items-center gap-3 text-sm text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
          {t("auth.sso.or")}
        </div>
      )}
      {failure && (
        <Alert variant="destructive">
          <AlertCircle className="h-4 w-4" />
          <AlertDescription>{failure}</AlertDescription>
        </Alert>
      )}
      <Button
        type="button"
        variant={config.passwordLogin ? "outline" : "default"}
        className="w-full"
        disabled={starting}
        onClick={() => void start()}
      >
        {starting && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
        {t("auth.sso.continue_with", { provider: config.ssoProviderName })}
      </Button>
    </div>
  );
}

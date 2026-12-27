import { useState } from "react";
import { useLocation } from "react-router-dom";
import { ShieldOff } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { useLoginOff } from "@/hooks/useLoginOff";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const DISMISSED_KEY = "login-off-warning-dismissed";
const DOCS_URL = "https://docs.peekaping.com/self-hosting/disable-login";

// The warning of an install without login (DISABLE_AUTH), at the top of every page until this
// browser dismisses it. The Security page has the warning in its content, for good.
export function LoginOffBanner() {
  const loginOff = useLoginOff();
  const onSecurity = useLocation().pathname.endsWith("/security");
  return loginOff && !onSecurity ? <DismissibleWarning /> : null;
}

function DismissibleWarning() {
  const [dismissed, setDismissed] = useState(() => localStorage.getItem(DISMISSED_KEY) === "true");
  if (dismissed) return null;
  return (
    <LoginOffWarning
      onDismiss={() => {
        localStorage.setItem(DISMISSED_KEY, "true");
        setDismissed(true);
      }}
    />
  );
}

export function LoginOffWarning({ onDismiss }: { onDismiss?: () => void }) {
  const { t } = useLocalizedTranslation();
  return (
    <Alert role="region" aria-label={t("login_off.title")}>
      <ShieldOff className="h-4 w-4" />
      <AlertTitle>{t("login_off.title")}</AlertTitle>
      <AlertDescription className="flex flex-col gap-3">
        <p>{t("login_off.warning")}</p>
        <div className="flex flex-wrap items-center gap-4">
          {onDismiss && (
            <Button size="sm" variant="outline" onClick={onDismiss}>
              {t("common.dismiss")}
            </Button>
          )}
          <a href={DOCS_URL} target="_blank" rel="noopener noreferrer" className="underline">
            {t("login_off.docs_link")}
          </a>
        </div>
      </AlertDescription>
    </Alert>
  );
}

import { type FormEvent, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Lock } from "lucide-react";
import { postStatusPagesSlugBySlugUnlockMutation } from "@/api/@tanstack/react-query.gen";
import { Button } from "@/components/ui/button";
import { PasswordInput } from "@/components/ui/password-input";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { saveUnlockToken, unlockFailure } from "@/lib/status-page-lock";

// What a visitor sees of a public status page with a password until they enter it. It names nothing
// of the page, whose title the server doesn't tell yet.
export function StatusPagePassword({ slug, onUnlock }: { slug: string; onUnlock: (token: string) => void }) {
  const { t } = useLocalizedTranslation();
  const [password, setPassword] = useState("");
  const unlock = useMutation({
    ...postStatusPagesSlugBySlugUnlockMutation(),
    onSuccess: ({ data }) => {
      saveUnlockToken(slug, data.token);
      onUnlock(data.token);
    },
  });

  const submit = (event: FormEvent) => {
    event.preventDefault();
    unlock.mutate({ path: { slug }, body: { password } });
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4 text-foreground">
      <form
        onSubmit={submit}
        className="flex w-full max-w-sm flex-col items-center gap-5 rounded-2xl border bg-card p-8 text-center shadow-panel"
        data-testid="status-page-password"
      >
        <Lock className="size-8 text-muted-foreground" aria-hidden />
        <h1 className="text-lg font-semibold tracking-tight text-balance">{t("status.password.title")}</h1>
        <div className="w-full space-y-2 text-left">
          <PasswordInput
            autoFocus
            required
            autoComplete="current-password"
            aria-label={t("forms.labels.password")}
            aria-invalid={unlock.isError}
            aria-describedby={unlock.isError ? "status-page-password-error" : undefined}
            placeholder={t("forms.labels.password")}
            value={password}
            onChange={(event) => {
              setPassword(event.target.value);
              // The error is about the password sent, not the one being typed
              if (unlock.isError) unlock.reset();
            }}
          />
          {unlock.isError && (
            <p id="status-page-password-error" role="alert" className="text-sm text-destructive">
              {t(unlockFailure(unlock.error))}
            </p>
          )}
        </div>
        <Button type="submit" className="w-full" disabled={unlock.isPending}>
          {t("status_pages.view_page")}
        </Button>
      </form>
    </div>
  );
}

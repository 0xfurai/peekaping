import Layout from "@/layout";
import UpdatePassword from "./components/update-password";
import Enable2FA from "./components/enable-2fa";
import APIKeys from "./components/api-keys";
import DeleteAccount from "./components/delete-account";
import { useAuthStore } from "@/store/auth";
import { CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { SectionCard } from "@/components/section-card";
import { Alert, AlertTitle, AlertDescription } from "@/components/ui/alert";
import { AlertCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { postAuth2FaDisableMutation } from "@/api/@tanstack/react-query.gen";
import { toast } from "sonner";
import { commonMutationErrorHandler } from "@/lib/utils";
import { PasswordInput } from "@/components/ui/password-input";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useCurrentAccess } from "@/hooks/useCurrentAccess";
import { useAuthConfig } from "@/hooks/useAuthConfig";
import { useLoginOff } from "@/hooks/useLoginOff";
import { useMe } from "@/hooks/useMe";
import { LoginOffWarning } from "@/components/login-off-banner";

const SecurityPage = () => {
  const { t } = useLocalizedTranslation();
  // API keys act as an admin of the workspace, so only an admin or owner manages them
  const { canManageWorkspace } = useCurrentAccess();
  // An account that SSO made has no password, and what asks for it is no use to them
  const hasPassword = useMe().data?.data?.user.hasPassword !== false;
  // Without login there is no account to protect: only the API keys are left to manage
  const loginOff = useLoginOff();
  const managesAccount = hasPassword && !loginOff;
  const passwordLogin = useAuthConfig().config?.passwordLogin !== false;
  const user = useAuthStore((s) => s.user);
  const setUser = useAuthStore((s) => s.setUser);
  const [showDisable, setShowDisable] = useState(false);
  const [password, setPassword] = useState("");
  const [loading, setLoading] = useState(false);

  const disable2FAMutation = useMutation({
    ...postAuth2FaDisableMutation(),
    onSuccess: () => {
      toast.success(
        t("security.enable_2fa.messages.2fa_disabled_successfully")
      );
      if (user) {
        setUser({ ...user, twofa_status: false });
      }
      setShowDisable(false);
      setPassword("");
    },
    onError: commonMutationErrorHandler(
      t("security.enable_2fa.messages.failed_to_disable_2fa")
    ),
  });

  const handleDisable2FA = (e: React.FormEvent) => {
    e.preventDefault();
    if (!user?.email)
      return toast.error(
        t("security.enable_2fa.messages.user_email_not_found")
      );
    setLoading(true);
    disable2FAMutation.mutate({
      body: { email: user.email, password },
    });
    setLoading(false);
  };

  return (
    <Layout pageName={t("security.page_name")}>
      <div className="flex flex-col gap-10">
      {loginOff && (
        <LoginOffWarning />
      )}

      {!hasPassword && !loginOff && (
        <Alert>
          <AlertCircle className="h-4 w-4" />
          <AlertDescription>{t("security.sso_only")}</AlertDescription>
        </Alert>
      )}

      {managesAccount && passwordLogin && <UpdatePassword />}

      {!managesAccount ? null : user?.twofa_status ? (
        <SectionCard>
          <CardHeader>
            <CardTitle>
              {t(
                "security.enable_2fa.messages.two_factor_authentication_enabled"
              )}
            </CardTitle>
            <CardDescription>
              {t("security.enable_2fa.messages.account_is_protected_with_2fa")}
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Alert variant="default" className="mb-4">
              <AlertCircle className="h-4 w-4" />
              <AlertTitle>
                {t("security.enable_2fa.messages.2fa_active")}
              </AlertTitle>
              <AlertDescription>
                {t("security.enable_2fa.messages.have_enabled_2fa")}
              </AlertDescription>
            </Alert>

            {showDisable ? (
              <form
                onSubmit={handleDisable2FA}
                className="flex flex-col gap-2 max-w-xs"
              >
                <PasswordInput
                  placeholder={t(
                    "security.enable_2fa.messages.enter_password_to_disable_2fa"
                  )}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />

                <div className="flex gap-2">
                  <Button
                    type="submit"
                    disabled={loading}
                    variant="destructive"
                  >
                    {loading
                      ? t("common.disabling")
                      : t("security.enable_2fa.messages.disable_2fa")}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => setShowDisable(false)}
                  >
                    {t("common.cancel")}
                  </Button>
                </div>
              </form>
            ) : (
              <Button
                variant="destructive"
                onClick={() => setShowDisable(true)}
              >
                {t("security.enable_2fa.messages.disable_2fa")}
              </Button>
            )}
          </CardContent>
        </SectionCard>
      ) : (
        <Enable2FA />
      )}

      {canManageWorkspace && <APIKeys />}

      {managesAccount && <DeleteAccount />}
      </div>
    </Layout>
  );
};

export default SecurityPage;

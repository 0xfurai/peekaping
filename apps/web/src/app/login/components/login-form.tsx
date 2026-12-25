import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";
import { postAuthLoginMutation } from "@/api/@tanstack/react-query.gen";
import { useMutation } from "@tanstack/react-query";
import { toast } from "sonner";
import { isAxiosError } from "axios";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { AlertCircle, Loader2 } from "lucide-react";

import React from "react";
import { useAuthStore } from "@/store/auth";
import type { AuthModel } from "@/api/types.gen";
import { TwoFADialog } from "./two-fa-dialog";
import { Link, useSearchParams } from "react-router-dom";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

import { PasswordInput } from "@/components/ui/password-input";
import { useAccountEmails } from "@/hooks/useAccountEmails";
import { useAuthConfig } from "@/hooks/useAuthConfig";
import { loginSignupOffer } from "@/lib/signup";
import { inviteTokenOf } from "@/lib/next-path";
import { SsoSignIn } from "@/components/sso-sign-in";

const loginSchema = z.object({
  email: z.string().email("forms.validation.email_invalid"),
  password: z.string().min(1, "forms.validation.password_required"),
});

type LoginFormValues = z.infer<typeof loginSchema>;

export function LoginForm({
  className,
  ...props
}: React.ComponentPropsWithoutRef<"div">) {
  const { t } = useLocalizedTranslation();
  const accountEmails = useAccountEmails();
  const { config } = useAuthConfig();
  const signupOffer = loginSignupOffer(config);
  // Off only when the install says so: while the config loads, or when it fails, the form shows
  const passwordLogin = config?.passwordLogin !== false;
  const [params] = useSearchParams();
  const [serverError, setServerError] = React.useState<string | null>(null);

  const setTokens = useAuthStore(
    (state: {
      setTokens: (accessToken: string, refreshToken: string) => void;
    }) => state.setTokens
  );
  const setUser = useAuthStore(
    (state: { setUser: (user: AuthModel | null) => void }) => state.setUser
  );
  const [show2FAPrompt, setShow2FAPrompt] = React.useState(false);
  const [verifying2FA, setVerifying2FA] = React.useState(false);

  const loginMutation = useMutation({
    ...postAuthLoginMutation(),
    onSuccess: (response) => {
      const { accessToken, refreshToken, user } = response.data || {};

      if (accessToken && refreshToken) {
        setTokens(accessToken, refreshToken);
        setUser(user ?? null);
        toast.success(t("messages.login_success"));
        setShow2FAPrompt(false);
      } else {
        toast.error(t("messages.login_no_tokens"));
      }
      setVerifying2FA(false);
    },
    onError: (error) => {
      if (isAxiosError(error)) {
        const errorMessage =
          error.response?.data.message || t("messages.login_error");

        if (errorMessage === "2FA token required") {
          setShow2FAPrompt(true);
        } else {
          setServerError(errorMessage);
          toast.error(errorMessage);
        }
      } else {
        const errorMessage = t("messages.unexpected_error");
        setServerError(errorMessage);
        console.error(error);
      }
      setVerifying2FA(false);
    },
  });

  const form = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      email: "",
      password: "",
    },
  });

  function onSubmit(data: LoginFormValues) {
    setServerError(null);
    loginMutation.mutate({
      body: data,
    });
  }

  return (
    <div className={cn("flex flex-col gap-6", className)} {...props}>
      {show2FAPrompt ? (
        <TwoFADialog
          onSubmit={({ code }) => {
            setServerError(null);
            setVerifying2FA(true);
            loginMutation.mutate({
              body: { ...form.getValues(), token: code },
            });
          }}
          error={serverError}
          loading={verifying2FA}
        />
      ) : (
        <Card>
          <CardHeader className="text-center">
            <CardTitle className="text-xl">{t("auth.login.title")}</CardTitle>
            {passwordLogin && <CardDescription>{t("auth.login.description")}</CardDescription>}
          </CardHeader>
          <CardContent className="grid gap-6">
            {passwordLogin && <Form {...form}>
              <form
                onSubmit={form.handleSubmit(onSubmit)}
                className="grid gap-6"
              >
                <FormField
                  control={form.control}
                  name="email"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t("forms.labels.email")}</FormLabel>
                      <FormControl>
                        <Input
                          placeholder="example@example.com"
                          type="email"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name="password"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t("forms.labels.password")}</FormLabel>
                      <FormControl>
                        <PasswordInput {...field} placeholder="********" />
                      </FormControl>
                      {accountEmails && (
                        <div className="text-right text-sm">
                          <Link
                            to="/forgot-password"
                            className="text-muted-foreground hover:text-primary hover:underline"
                          >
                            {t("auth.login.forgot_password")}
                          </Link>
                        </div>
                      )}
                      <FormMessage />
                    </FormItem>
                  )}
                />


                {serverError && (
                  <Alert variant="destructive">
                    <AlertCircle className="h-4 w-4" />
                    <AlertTitle>{t("common.error")}</AlertTitle>
                    <AlertDescription>{serverError}</AlertDescription>
                  </Alert>
                )}

                <Button type="submit" className="w-full">
                  {loginMutation.isPending && (
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  )}
                  {t("auth.login.submit")}
                </Button>

                {signupOffer === "register" && (
                  <div className="text-center text-sm text-muted-foreground">
                    {t("auth.login.no_account")}{" "}
                    <Link
                      to="/register"
                      className="font-medium text-primary hover:underline"
                    >
                      {t("auth.login.sign_up")}
                    </Link>
                  </div>
                )}
                {signupOffer === "ask_admin" && (
                  <div className="text-center text-sm text-muted-foreground">
                    {t("auth.login.ask_admin")}
                  </div>
                )}
              </form>
            </Form>}
            <SsoSignIn inviteToken={inviteTokenOf(params.get("next"))} />
          </CardContent>
        </Card>
      )}
    </div>
  );
}

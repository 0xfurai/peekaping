import { Button } from "@/components/ui/button";
import { CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { FormActions, SectionCard } from "@/components/section-card";
import { Input } from "@/components/ui/input";
import { PasswordInput } from "@/components/ui/password-input";
import { Textarea } from "@/components/ui/textarea";
import { Switch } from "@/components/ui/switch";
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from "@/components/ui/form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useForm } from "react-hook-form";
import { useState } from "react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { AlertCircleIcon } from "lucide-react";
import DomainsManager from "./domains-manager";
import PageMonitorsEditor from "./page-monitors-editor";
import { MAX_SECTION_NAME_LENGTH, toPayload } from "./section-layout";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  getStatusPagesInfiniteQueryKey,
  getStatusPagesByIdQueryKey,
  getStatusPagesDomainsByIdQueryKey,
  postStatusPagesMutation,
  patchStatusPagesByIdMutation,
} from "@/api/@tanstack/react-query.gen";
import { toast } from "sonner";
import { useNavigate } from "react-router-dom";
import { commonMutationErrorHandler } from "@/lib/utils";
import { showLimitReached } from "@/lib/limit-errors";
import type { AxiosError } from "axios";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";
import { useVerifyCustomDomains } from "@/hooks/useVerifyCustomDomains";

// DNS, ports 80 and 443 and the Caddyfiles that give each custom domain a certificate
const DOMAINS_DOCS_URL =
  "https://docs.peekaping.com/self-hosting/docker-with-sqlite#custom-domains-and-https";

// The class names to style, and what the server refuses
const CUSTOM_CSS_DOCS_URL = "https://docs.peekaping.com/status-pages#custom-css";

const monitorsSchema = z.array(
  z.object({
    label: z.string(),
    value: z.string(),
  })
);

// A section as the server takes it: a name of 1 to 150 characters that is not blank
const sectionSchema = z.object({
  key: z.string(),
  name: z
    .string()
    .refine((name) => name.trim() !== "", "status_pages.sections.name_required")
    // Characters as the server counts them, not UTF-16 units
    .refine((name) => [...name].length <= MAX_SECTION_NAME_LENGTH, "status_pages.sections.name_too_long"),
  monitors: monitorsSchema,
});

// As the server takes it (status_page.css.go)
const MAX_CUSTOM_CSS_LENGTH = 50_000;

// As the server takes a password (status_page.password.go)
const MIN_PASSWORD_LENGTH = 8;
const MAX_PASSWORD_BYTES = 72;

const statusPageFields = z.object({
  title: z.string().min(1, "Title is required"),
  slug: z
    .string()
    .min(1, "Slug is required")
    .regex(
      /^[a-z0-9-]+$/,
      "Slug must contain only lowercase letters, numbers, and hyphens"
    ),
  description: z.string().optional(),
  icon: z.string().optional(),
  footer_text: z.string().optional(),
  custom_css: z
    .string()
    .refine((css) => [...css].length <= MAX_CUSTOM_CSS_LENGTH, "status_pages.custom_css.too_long")
    .optional(),
  auto_refresh_interval: z.number().min(0).optional(),
  published: z.boolean(),
  show_locations: z.boolean(),
  // Whether the public page asks for a password, and the new one: empty keeps the one it has
  protected: z.boolean(),
  password: z.string(),
  // Whether the saved page has one, which the form only reads
  has_password: z.boolean(),
  // Those in no section
  monitors: monitorsSchema,
  sections: z.array(sectionSchema),
  domains: z.array(z.string()).optional(),
});

const passwordProblem = ({ protected: on, password, has_password }: z.infer<typeof statusPageFields>) => {
  if (!on) return null;
  if (password === "") return has_password ? null : "forms.validation.password_required";
  // Characters and bytes as the server counts them, not UTF-16 units
  if ([...password].length < MIN_PASSWORD_LENGTH) return "forms.validation.password_min_length";
  if (new TextEncoder().encode(password).length > MAX_PASSWORD_BYTES) return "status_pages.password.too_long";
  return null;
};

const statusPageSchema = statusPageFields.superRefine((values, ctx) => {
  const message = passwordProblem(values);
  if (message) ctx.addIssue({ code: "custom", path: ["password"], message });
});

export type StatusPageFormValues = z.infer<typeof statusPageSchema>;

type DomainAlreadyUsedError = {
  code: "DOMAIN_EXISTS";
  domain: string;
};

type SlugAlreadyUsedError = {
  code: "SLUG_EXISTS";
  slug: string;
};

const statusPageDefaultValues: StatusPageFormValues = {
  title: "",
  slug: "",
  description: "",
  icon: "",
  footer_text: "",
  custom_css: "",
  auto_refresh_interval: 300,
  published: true,
  show_locations: false,
  protected: false,
  password: "",
  has_password: false,
  monitors: [],
  sections: [],
  domains: [],
};

const CreateEditForm = ({
  initialValues,
  mode = "create",
  id,
}: {
  initialValues?: StatusPageFormValues;
  mode?: "create" | "edit";
  id?: string;
}) => {
  const { t } = useLocalizedTranslation();
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const queryClient = useQueryClient();
  const verifyDomains = useVerifyCustomDomains();
  const [domainToHighlight, setDomainToHighlight] = useState<string | undefined>(undefined);
  const [addingMonitors, setAddingMonitors] = useState(false);
  const [addingSection, setAddingSection] = useState(false);

  const form = useForm<StatusPageFormValues>({
    defaultValues: initialValues || statusPageDefaultValues,
    resolver: zodResolver(statusPageSchema),
  });

  const handleMutationError = (error: AxiosError<{error: DomainAlreadyUsedError | SlugAlreadyUsedError}>) => {
    // Fallback toast
    const fallbackMessage = mode === "create" ? "Failed to create status page" : "Failed to update status page";
    // Too many status pages, or custom domains across them
    showLimitReached(t, commonMutationErrorHandler(fallbackMessage))(error);
    
    // Handle structured error response
    const errorData = error.response?.data?.error;
    
    if (errorData?.code === "DOMAIN_EXISTS") {
      const domainErrorMessage = t("status_pages.domain_already_used", { domain: errorData.domain });
        
      form.setError("domains", { message: domainErrorMessage });
      
      if (errorData.domain) {
        setDomainToHighlight(errorData.domain);
      }
    }

    if (errorData?.code === "SLUG_EXISTS") {
      form.setError("slug", { message: t("status_pages.slug_already_used") });
    }
  };

  const createStatusPageMutation = useMutation({
    mutationFn: postStatusPagesMutation().mutationFn,
    onSuccess: () => {
      toast.success(t("status_pages.messages.created_successfully"));
      queryClient.invalidateQueries({
        queryKey: getStatusPagesInfiniteQueryKey(),
      });
      navigate(workspacePath("/status-pages"));
    },
    onError: handleMutationError,
  });

  const editStatusPageMutation = useMutation({
    mutationFn: patchStatusPagesByIdMutation({
      path: { id: id! },
    }).mutationFn,
    onSuccess: () => {
      toast.success(t("status_pages.messages.updated_successfully"));
      queryClient.invalidateQueries({
        queryKey: getStatusPagesInfiniteQueryKey(),
      });
      queryClient.removeQueries({
        queryKey: getStatusPagesByIdQueryKey({ path: { id: id! } }),
      });
      queryClient.invalidateQueries({
        queryKey: getStatusPagesDomainsByIdQueryKey({ path: { id: id! } }),
      });
      navigate(workspacePath("/status-pages"));
    },
    onError: handleMutationError,
  });

  const handleSubmit = (data: StatusPageFormValues) => {
    // Clear previous errors
    form.clearErrors(["domains", "slug"]);
    setDomainToHighlight(undefined);
    
    const { monitors, sections, protected: isProtected, password, has_password, ...rest } = data;
    const payload = {
      ...rest,
      ...toPayload({ monitors, sections }),
      // Left out, the password stays as it is. An empty one removes it.
      ...(isProtected ? password && { password } : has_password && { password: "" }),
    };

    if (mode === "create") {
      createStatusPageMutation.mutate({ body: payload });
    } else {
      editStatusPageMutation.mutate({
        body: payload,
        path: { id: id! },
      });
    }
  };

  const isPending = createStatusPageMutation.isPending || editStatusPageMutation.isPending;

  const isProtected = form.watch("protected");
  const hasPassword = form.watch("has_password");

  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit(handleSubmit)}
        className="space-y-10"
      >
        <SectionCard>
          <CardHeader>
            <CardTitle>{t("status_pages.basic_information")}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4 items-start">
              <FormField
                control={form.control}
                name="title"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("forms.labels.title")}</FormLabel>
                    <FormControl>
                      <Input placeholder={t("forms.placeholders.page_title")} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name="slug"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("forms.labels.slug")}</FormLabel>
                    <FormControl>
                      <Input placeholder={t("forms.placeholders.slug")} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>

            <FormField
              control={form.control}
              name="description"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("status_pages.description")}</FormLabel>
                  <FormControl>
                    <Textarea
                      placeholder={t("forms.placeholders.page_description")}
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name="icon"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("forms.labels.icon_url")}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t("forms.placeholders.icon_url")}
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

          </CardContent>
        </SectionCard>

        <SectionCard>
          <CardHeader>
            <CardTitle>{t("navigation.monitors")}</CardTitle>
          </CardHeader>
          <CardContent>
            <PageMonitorsEditor
              onAddingChange={setAddingMonitors}
              onAddingSectionChange={setAddingSection}
            />
          </CardContent>
        </SectionCard>

        <SectionCard>
          <CardHeader>
            <CardTitle>{t("status_pages.customization")}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <FormField
              control={form.control}
              name="footer_text"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("forms.labels.footer_text")}</FormLabel>
                  <FormControl>
                    <Input placeholder={t("forms.placeholders.footer_text")} {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name="custom_css"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("status_pages.custom_css.label")}</FormLabel>
                  <FormControl>
                    <Textarea
                      className="max-h-96 font-mono text-sm"
                      rows={6}
                      spellCheck={false}
                      placeholder=".status-page-title { color: rebeccapurple; }"
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t("status_pages.custom_css.info")}{" "}
                    <a
                      href={CUSTOM_CSS_DOCS_URL}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="underline text-link"
                    >
                      {t("status_pages.custom_css.docs_link")}
                    </a>
                  </FormDescription>
                  <FormMessage values={{ max: MAX_CUSTOM_CSS_LENGTH }} />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name="auto_refresh_interval"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("status_pages.auto_refresh_interval")}</FormLabel>
                  <FormControl>
                    <Input
                      type="number"
                      min="0"
                      placeholder={t("forms.placeholders.auto_refresh_help")}
                      {...field}
                      onChange={(e) => field.onChange(e.target.valueAsNumber)}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </CardContent>
        </SectionCard>

        <SectionCard>
          <CardHeader>
            <CardTitle>{t("common.settings")}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <FormField
              control={form.control}
              name="published"
              render={({ field }) => (
                <FormItem>
                  <div className="flex items-center justify-between">
                    <div className="space-y-0.5">
                      <FormLabel>{t("status_pages.published")}</FormLabel>
                      <p className="text-sm text-muted-foreground">
                        {t("status_pages.published_info")}
                      </p>
                    </div>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                      />
                    </FormControl>
                  </div>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="protected"
              render={({ field }) => (
                <FormItem>
                  <div className="flex items-center justify-between gap-4">
                    <div className="space-y-0.5">
                      <FormLabel>{t("status_pages.password.label")}</FormLabel>
                      <p className="text-sm text-muted-foreground">{t("status_pages.password.info")}</p>
                    </div>
                    <FormControl>
                      <Switch checked={field.value} onCheckedChange={field.onChange} />
                    </FormControl>
                  </div>
                </FormItem>
              )}
            />
            {isProtected && (
              <FormField
                control={form.control}
                name="password"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("forms.labels.password")}</FormLabel>
                    <FormControl>
                      <PasswordInput autoComplete="new-password" {...field} />
                    </FormControl>
                    {hasPassword && (
                      <FormDescription>{t("admin.settings.sender.password_set")}</FormDescription>
                    )}
                    <FormMessage />
                  </FormItem>
                )}
              />
            )}
            <FormField
              control={form.control}
              name="show_locations"
              render={({ field }) => (
                <FormItem>
                  <div className="flex items-center justify-between">
                    <div className="space-y-0.5">
                      <FormLabel>{t("status_pages.show_locations")}</FormLabel>
                      <p className="text-sm text-muted-foreground">
                        {t("status_pages.show_locations_info")}
                      </p>
                    </div>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                      />
                    </FormControl>
                  </div>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="domains"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("status_pages.domains")}</FormLabel>
                  <FormControl>
                    <DomainsManager
                      pageId={mode === "edit" ? id : undefined}
                      value={field.value || []}
                      onChange={field.onChange}
                      error={{
                        message: form.formState.errors.domains?.message,
                        domain: domainToHighlight,
                      }}
                    />
                  </FormControl>
                  <Alert className="mt-1">
                    <AlertCircleIcon className="w-4 h-4" />
                    <AlertDescription>
                      {verifyDomains
                        ? t("status_pages.domain_verification.info")
                        : t("status_pages.domains_info_warning")}{" "}
                      <a
                        href={DOMAINS_DOCS_URL}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="underline text-link"
                      >
                        {t("status_pages.domains_docs_link")}
                      </a>
                    </AlertDescription>
                  </Alert>
                </FormItem>
              )}
            />
          </CardContent>
        </SectionCard>

        <FormActions>
          <Button type="submit" disabled={isPending || addingMonitors || addingSection}>
            {isPending
              ? t("actions.saving")
              : mode === "create"
              ? t("status_pages.create_status_page")
              : t("status_pages.update_status_page")}
          </Button>
          <Button
            type="button"
            variant="ghost"
            onClick={() => window.history.back()}
          >
            {t("actions.cancel")}
          </Button>
        </FormActions>
      </form>
    </Form>
  );
};

export default CreateEditForm;

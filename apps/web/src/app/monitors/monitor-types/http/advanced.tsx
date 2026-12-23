import { useState } from "react";
import { MultiSelect } from "@/components/multi-select";
import { FormControl, FormField, FormLabel, FormMessage, FormDescription, FormItem } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Checkbox } from "@/components/ui/checkbox";
import { TypographyH4 } from "@/components/ui/typography";
import { useFormContext, useWatch } from "react-hook-form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { acceptedStatusCodeOptions } from "./accepted-status-codes";

const Advanced = () => {
  const { t } = useLocalizedTranslation();
  const form = useFormContext();
  const [statusCodeSearch, setStatusCodeSearch] = useState("");

  // Watch the monitor type to conditionally show certificate expiry field
  const monitorType = useWatch({
    control: form.control,
    name: "type",
  });

  return (
    <>
      <TypographyH4>{t("monitors.form.http.advanced.title")}</TypographyH4>

      <FormField
        control={form.control}
        name="accepted_statuscodes"
        render={({ field }) => {
          return <FormItem>
          <FormLabel>{t("monitors.form.http.advanced.accepted_status_codes")}</FormLabel>
          <FormControl>
            <MultiSelect
              options={acceptedStatusCodeOptions(field.value || [], statusCodeSearch)}
              onValueChange={(val) => {
                field.onChange(val)
                // A code picked from the search is in the list now, so the search starts over
                if (val.includes(statusCodeSearch.trim())) setStatusCodeSearch("");
              }}
              value={field.value || []}
              search={statusCodeSearch}
              onSearchChange={setStatusCodeSearch}
            />
          </FormControl>
          <FormDescription>
            {t("monitors.form.http.advanced.accepted_status_codes_description")}
          </FormDescription>
          <FormMessage />
        </FormItem>
        }}
      />

      <FormField
        control={form.control}
        name="max_redirects"
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t("monitors.form.http.advanced.max_redirects")}</FormLabel>
            <FormControl>
              <Input placeholder="10" {...field} type="number" />
            </FormControl>
            <FormDescription>
              {t("monitors.form.http.advanced.max_redirects_description")}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      <FormField
        control={form.control}
        name="ignore_tls_errors"
        render={({ field }) => (
          <FormItem className="flex flex-row items-start space-x-3 space-y-0">
            <FormControl>
              <Checkbox
                checked={field.value}
                onCheckedChange={field.onChange}
              />
            </FormControl>
            <div className="space-y-1 leading-none">
              <FormLabel>
                {t("monitors.form.http.advanced.ignore_tls")}
              </FormLabel>
              <FormDescription>
                {t("monitors.form.http.advanced.ignore_tls_description")}
              </FormDescription>
            </div>
          </FormItem>
        )}
      />

      {/* Only show certificate expiry field for HTTP monitors */}
      {monitorType === "http" && (
        <FormField
          control={form.control}
          name="check_cert_expiry"
          render={({ field }) => (
            <FormItem className="flex flex-row items-start space-x-3 space-y-0">
              <FormControl>
                <Checkbox
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
              <div className="space-y-1 leading-none">
                <FormLabel>
                  Check certificate expiry
                </FormLabel>
                <FormDescription>
                  Monitor SSL/TLS certificate expiration and send notifications when certificates are about to expire.
                </FormDescription>
              </div>
            </FormItem>
          )}
        />
      )}
    </>
  );
};

export default Advanced;

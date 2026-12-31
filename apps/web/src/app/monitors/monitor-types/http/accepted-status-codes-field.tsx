import { useState } from "react";
import { useFormContext } from "react-hook-form";
import { MultiSelect } from "@/components/multi-select";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { acceptedStatusCodeOptions } from "./accepted-status-codes";

const AcceptedStatusCodes = () => {
  const { t } = useLocalizedTranslation();
  const form = useFormContext();
  const [statusCodeSearch, setStatusCodeSearch] = useState("");

  return (
    <FormField
      control={form.control}
      name="accepted_statuscodes"
      render={({ field }) => (
        <FormItem>
          <FormLabel>{t("monitors.form.http.advanced.accepted_status_codes")}</FormLabel>
          <FormControl>
            <MultiSelect
              options={acceptedStatusCodeOptions(field.value || [], statusCodeSearch)}
              onValueChange={(val) => {
                field.onChange(val);
                // A code picked from the search is in the list now, so the search starts over
                if (val.includes(statusCodeSearch.trim())) setStatusCodeSearch("");
              }}
              value={field.value || []}
              search={statusCodeSearch}
              onSearchChange={setStatusCodeSearch}
            />
          </FormControl>
          <FormDescription>{t("monitors.form.http.advanced.accepted_status_codes_description")}</FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  );
};

export default AcceptedStatusCodes;

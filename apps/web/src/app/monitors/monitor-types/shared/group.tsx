import { FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useMonitorGroups } from "../../components/groups/queries";
import { groupOptions } from "../../components/groups/tree";
import { useMonitorFormContext } from "../../context/monitor-form-context";

// A select's item can't have an empty value
const NONE = "none";

// The monitor group the monitor is in, hidden while the workspace has none
const GroupField = () => {
  const { form } = useMonitorFormContext();
  const { t } = useLocalizedTranslation();
  const groups = useMonitorGroups().data?.data ?? [];
  if (!groups.length) return null;

  return (
    <FormField
      control={form.control}
      name="group_id"
      render={({ field }) => (
        <FormItem>
          <FormLabel>{t("monitor_groups.group")}</FormLabel>
          <Select
            value={field.value || NONE}
            // Radix reports "" when the value has no item yet; no item has it
            onValueChange={(value) => value && field.onChange(value === NONE ? "" : value)}
          >
            <FormControl>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
            </FormControl>
            <SelectContent>
              <SelectItem value={NONE}>{t("monitor_groups.none")}</SelectItem>
              {groupOptions(groups).map((group) => (
                <SelectItem key={group.id} value={group.id}>
                  {group.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <FormMessage />
        </FormItem>
      )}
    />
  );
};

export default GroupField;

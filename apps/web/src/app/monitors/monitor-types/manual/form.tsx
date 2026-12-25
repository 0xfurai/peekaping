import { Card, CardContent } from "@/components/ui/card";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import General from "../shared/general";
import Intervals from "../shared/intervals";
import Notifications from "../shared/notifications";
import Tags from "../shared/tags";

// No probe to choose: the server reports the status itself
const ManualForm = () => {
  const { t } = useLocalizedTranslation();
  const { form, setNotifierSheetOpen } = useMonitorFormContext();

  return (
    <>
      <Card>
        <CardContent className="space-y-4">
          <General />
        </CardContent>
      </Card>

      <Card>
        <CardContent className="space-y-4">
          <FormField
            control={form.control}
            name="manual_status"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("monitors.filters.monitor_status")}</FormLabel>
                {/* The select calls back with nothing when its value is set from outside */}
                <Select value={field.value ?? ""} onValueChange={(value) => value && field.onChange(value)}>
                  <FormControl>
                    <SelectTrigger data-testid="manual-status-select">
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent>
                    <SelectItem value="up">{t("monitors.view.status.up")}</SelectItem>
                    <SelectItem value="down">{t("monitors.view.status.down")}</SelectItem>
                  </SelectContent>
                </Select>
                <FormDescription>{t("monitors.form.manual.description")}</FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </CardContent>
      </Card>

      <Card>
        <CardContent className="space-y-4">
          <Tags />
        </CardContent>
      </Card>

      <Card>
        <CardContent className="space-y-4">
          <Notifications onNewNotifier={() => setNotifierSheetOpen(true)} />
        </CardContent>
      </Card>

      <Card>
        <CardContent className="space-y-4">
          <Intervals noChecks />
        </CardContent>
      </Card>
    </>
  );
};

export default ManualForm;

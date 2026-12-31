import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";
import { useFieldArray, useWatch } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useMonitorFormContext } from "../../context/monitor-form-context";
import { MAX_STEPS, newStep, STEP_ACTIONS, stepFields } from "./steps";

const StepInputs = ({ index }: { index: number }) => {
  const { t } = useLocalizedTranslation();
  const { form } = useMonitorFormContext();
  const action = useWatch({ control: form.control, name: `steps.${index}.action` });
  const { selector, value } = stepFields(action);
  const isScript = action === "expect_script";
  const ValueInput = isScript ? Textarea : Input;

  return (
    <>
      <FormField
        control={form.control}
        name={`steps.${index}.action`}
        render={({ field }) => (
          <FormItem>
            <FormLabel className="sr-only">{t("monitors.form.browser.step", { number: index + 1 })}</FormLabel>
            <Select
              value={field.value}
              onValueChange={(next) => {
                // The select reports an empty value while the form resets
                if (next) field.onChange(next);
              }}
            >
              <FormControl>
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                {STEP_ACTIONS.map((name) => (
                  <SelectItem key={name} value={name}>
                    {t(`monitors.form.browser.actions.${name}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        )}
      />

      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(14rem,100%),1fr))] items-start gap-3">
        {selector !== "none" && (
          <FormField
            control={form.control}
            name={`steps.${index}.selector`}
            render={({ field }) => (
              <FormItem>
                <FormLabel>
                  {t(`monitors.form.browser.${selector === "optional" ? "element_optional" : "element"}`)}
                </FormLabel>
                <FormControl>
                  <Input placeholder="#login" autoCapitalize="off" spellCheck={false} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        )}

        {value !== "none" && (
          <FormField
            control={form.control}
            name={`steps.${index}.value`}
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("monitors.form.browser.value")}</FormLabel>
                <FormControl>
                  <ValueInput
                    placeholder={isScript ? 'document.title === "Shop"' : undefined}
                    className={isScript ? "font-mono" : undefined}
                    autoComplete="off"
                    spellCheck={false}
                    {...field}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        )}
      </div>
    </>
  );
};

// The steps of a browser monitor: what it does on the page, and the tests of what the page shows
const StepsField = () => {
  const { t } = useLocalizedTranslation();
  const { form } = useMonitorFormContext();
  const { fields, append, remove, move } = useFieldArray({ control: form.control, name: "steps" });

  return (
    <>
      {fields.length > 0 && (
        <>
          <FormDescription>{t("monitors.form.browser.element_description")}</FormDescription>
          <ol className="space-y-4">
            {fields.map(({ id }, index) => {
              const number = index + 1;
              return (
                <li key={id} data-testid="browser-step" className="space-y-3 rounded-lg border p-4">
                  <div className="flex items-center gap-1">
                    <span className="mr-auto text-sm font-medium">
                      {t("monitors.form.browser.step", { number })}
                    </span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      disabled={index === 0}
                      aria-label={t("monitors.form.browser.move_up", { number })}
                      onClick={() => move(index, index - 1)}
                    >
                      <ArrowUp aria-hidden />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      disabled={index === fields.length - 1}
                      aria-label={t("monitors.form.browser.move_down", { number })}
                      onClick={() => move(index, index + 1)}
                    >
                      <ArrowDown aria-hidden />
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={t("monitors.form.browser.remove_step", { number })}
                      onClick={() => remove(index)}
                    >
                      <Trash2 aria-hidden />
                    </Button>
                  </div>
                  <StepInputs index={index} />
                </li>
              );
            })}
          </ol>
        </>
      )}

      <Button type="button" variant="outline" disabled={fields.length >= MAX_STEPS} onClick={() => append(newStep)}>
        <Plus aria-hidden />
        {t("monitors.form.browser.add_step")}
      </Button>
    </>
  );
};

export default StepsField;

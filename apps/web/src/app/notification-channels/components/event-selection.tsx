import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import type { ChannelEvents } from "../channel-payload";

const choices: ChannelEvents = [
  "down",
  "up",
  "certificate_expiry",
  "domain_expiry",
  "monitor_stale",
  "monitor_stale_recovered",
  "slow_response",
  "slow_response_recovered",
  "probe_offline",
  "probe_online",
];

export function EventSelection({
  limited,
  onLimit,
  events,
  onChange,
}: {
  limited: boolean;
  onLimit: (limited: boolean) => void;
  events: ChannelEvents;
  onChange: (events: ChannelEvents) => void;
}) {
  const { t } = useLocalizedTranslation();
  return (
    <div className="space-y-3">
      <Label className="leading-snug">
        <Checkbox checked={limited} onCheckedChange={(checked) => onLimit(checked === true)} />
        {t("notifications.events.limit")}
      </Label>
      {limited && (
        <fieldset className="grid gap-3 pl-6 @lg:grid-cols-2">
          <legend className="sr-only">{t("notifications.events.limit")}</legend>
          {choices.map((event) => (
            <Label key={event} className="font-normal leading-snug">
              <Checkbox
                checked={events.includes(event)}
                onCheckedChange={(checked) =>
                  onChange(checked ? [...events, event] : events.filter((item) => item !== event))
                }
              />
              {event === "down" || event === "up"
                ? t("notifications.events.monitor_status", { status: t(`monitors.view.status.${event}`) })
                : t(`notifications.events.${event}`)}
            </Label>
          ))}
          {events.length === 0 && (
            <p role="status" className="col-span-full text-sm text-muted-foreground">
              {t("notifications.events.required")}
            </p>
          )}
        </fieldset>
      )}
    </div>
  );
}

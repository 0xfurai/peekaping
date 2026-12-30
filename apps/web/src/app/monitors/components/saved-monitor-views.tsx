import { useState } from "react";
import { Bookmark, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useCurrentWorkspace } from "@/hooks/useCurrentWorkspace";
import { useMe } from "@/hooks/useMe";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { readViews, writeViews, type MonitorView } from "./saved-views";

type Props = {
  filters: Omit<MonitorView, "name">;
  onApply: (view: MonitorView) => void;
};

export default function SavedMonitorViews({ filters, onApply }: Props) {
  const { t } = useLocalizedTranslation();
  const userId = useMe().data?.data?.user.id;
  const workspaceId = useCurrentWorkspace()?.id;
  const [open, setOpen] = useState(false);
  const [views, setViews] = useState<MonitorView[]>([]);
  const [input, setInput] = useState("");
  const [failed, setFailed] = useState(false);
  if (!userId || !workspaceId) return null;

  const name = input.trim();
  const updating = views.some((view) => view.name === name);
  const change = (target: string, replacement?: MonitorView) => {
    // Another tab may have saved a different view since the menu opened.
    const next = readViews(userId, workspaceId).filter((view) => view.name !== target);
    if (replacement) next.push(replacement);
    if (!writeViews(userId, workspaceId, next)) {
      setFailed(true);
      return;
    }
    setFailed(false);
    setViews(next);
    if (replacement) setOpen(false);
  };

  return (
    <Popover
      open={open}
      onOpenChange={(show) => {
        if (show) {
          setViews(readViews(userId, workspaceId));
          setInput("");
          setFailed(false);
        }
        setOpen(show);
      }}
    >
      <PopoverTrigger asChild>
        <Button variant="outline" className="font-normal">
          <Bookmark aria-hidden />
          {t("monitors.filters.saved_views")}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" aria-label={t("monitors.filters.saved_views")}>
        <div className="max-h-60 overflow-y-auto">
          {views.map((view) => (
            <div key={view.name} className="flex items-center">
              <Button
                variant="ghost"
                className="min-w-0 flex-1 justify-start px-2"
                onClick={() => {
                  onApply(view);
                  setOpen(false);
                }}
              >
                <span className="truncate">{view.name}</span>
              </Button>
              <Button
                variant="ghost"
                size="icon"
                aria-label={`${t("common.delete")} ${view.name}`}
                onClick={() => change(view.name)}
              >
                <Trash2 aria-hidden />
              </Button>
            </div>
          ))}
        </div>
        <form
          className="flex gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            if (name) change(name, { ...filters, name });
          }}
        >
          <Input
            aria-label={t("monitors.filters.view_name")}
            placeholder={t("monitors.filters.view_name")}
            value={input}
            onChange={(event) => setInput(event.target.value)}
          />
          <Button type="submit" disabled={!name}>{t(updating ? "common.update" : "common.save")}</Button>
        </form>
        <p className="mt-2 text-xs text-muted-foreground">{t("monitors.filters.browser_only")}</p>
        {failed && <p role="alert" className="mt-2 text-sm text-destructive">{t("messages.unexpected_error")}</p>}
      </PopoverContent>
    </Popover>
  );
}

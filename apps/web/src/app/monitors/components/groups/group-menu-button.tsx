import { MoreVertical } from "lucide-react";
import { useRef } from "react";
import type { MonitorGroupModel } from "@/api/types.gen";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { groupMenuItems, type GroupMenuItem } from "./group-menu";
import { useGroupList } from "./group-list-context";

const MenuEntry = ({ item, onChoose }: { item: GroupMenuItem; onChoose: (item: GroupMenuItem) => void }) =>
  item.children ? (
    <DropdownMenuSub>
      <DropdownMenuSubTrigger>{item.label}</DropdownMenuSubTrigger>
      <DropdownMenuSubContent className="max-h-72 max-w-[16rem] overflow-y-auto">
        {item.children.map((child) => (
          <MenuEntry key={child.key} item={child} onChoose={onChoose} />
        ))}
      </DropdownMenuSubContent>
    </DropdownMenuSub>
  ) : (
    <DropdownMenuItem
      disabled={item.disabled}
      variant={item.destructive ? "destructive" : "default"}
      onSelect={() => onChoose(item)}
    >
      <span className="flex flex-col">
        <span className="break-words">{item.label}</span>
        {item.hint && <span className="text-xs text-muted-foreground">{item.hint}</span>}
      </span>
    </DropdownMenuItem>
  );

const GroupMenuButton = ({ group }: { group: MonitorGroupModel }) => {
  const { t } = useLocalizedTranslation();
  const { groups, actions } = useGroupList();
  // An entry does its work once the menu has closed and given the focus back to the button, which
  // is where a dialog it opens then returns the focus.
  const chosen = useRef<GroupMenuItem | null>(null);
  const runChosen = () => {
    const item = chosen.current;
    chosen.current = null;
    item?.onSelect?.();
  };
  return (
    // Not modal, so that the dialog an entry opens gets the focus and the pointer
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="h-8 w-8 shrink-0"
          aria-label={t("monitor_groups.actions", { name: group.name })}
        >
          <MoreVertical aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-w-[16rem]" onCloseAutoFocus={runChosen}>
        {groupMenuItems(t, group, groups, actions).map((item) => (
          <MenuEntry key={item.key} item={item} onChoose={(entry) => (chosen.current = entry)} />
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
};

export default GroupMenuButton;

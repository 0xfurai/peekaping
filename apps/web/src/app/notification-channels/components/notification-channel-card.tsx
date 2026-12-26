import type { NotificationChannelModel } from "@/api";
import { Button } from "@/components/ui/button";
import { ListRow } from "@/components/list-panel";
import { Bell, Trash } from "lucide-react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const NotificationChannelCard = ({
  notifier,
  onClick,
  onDelete,
}: {
  notifier: NotificationChannelModel;
  onClick: () => void;
  onDelete?: () => void;
}) => {
  const { t } = useLocalizedTranslation();
  const handleDeleteClick = (e: React.MouseEvent) => {
    e.stopPropagation(); // Prevent card click when clicking delete button
    onDelete?.();
  };

  return (
    <ListRow
      icon={Bell}
      title={notifier.name}
      meta={notifier.type}
      onClick={onClick}
      actions={
        onDelete && (
          <Button
            variant="ghost"
            size="icon"
            onClick={handleDeleteClick}
            className="hover:text-destructive"
            aria-label={t("notifications.aria.delete", { name: notifier.name })}
          >
            <Trash />
          </Button>
        )
      }
    />
  );
};

export default NotificationChannelCard;

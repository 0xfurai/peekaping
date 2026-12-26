import type { ProxyModel } from "@/api";
import { Button } from "@/components/ui/button";
import { ListRow } from "@/components/list-panel";
import { Network, Trash } from "lucide-react";

const ProxyCard = ({
  proxy,
  onClick,
  onDelete,
}: {
  proxy: ProxyModel;
  onClick: () => void;
  onDelete: () => void;
}) => {
  const handleDeleteClick = (e: React.MouseEvent) => {
    e.stopPropagation(); // Prevent card click when clicking delete button
    onDelete();
  };

  return (
    <ListRow
      icon={Network}
      title={`${proxy.host}:${proxy.port}`}
      meta={
        <>
          {proxy.protocol?.toUpperCase()} {proxy.auth ? "(auth)" : ""}
        </>
      }
      onClick={onClick}
      actions={
        <Button
          variant="ghost"
          size="icon"
          onClick={handleDeleteClick}
          className="hover:text-destructive"
          aria-label={`Delete proxy ${proxy.host}`}
        >
          <Trash />
        </Button>
      }
    />
  );
};

export default ProxyCard;

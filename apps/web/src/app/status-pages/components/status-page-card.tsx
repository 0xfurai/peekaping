import { Button } from "@/components/ui/button";
import { ListRow } from "@/components/list-panel";
import { Globe, MoreHorizontal, ExternalLink, Trash } from "lucide-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { type StatusPageModel } from "@/api";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  deleteStatusPagesByIdMutation,
  getStatusPagesInfiniteQueryKey,
} from "@/api/@tanstack/react-query.gen";
import { toast } from "sonner";
import { useState } from "react";
import { cn, commonMutationErrorHandler } from "@/lib/utils";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

interface StatusPageCardProps {
  statusPage: StatusPageModel;
  onClick?: () => void;
}

const StatusPageCard = ({ statusPage, onClick }: StatusPageCardProps) => {
  const queryClient = useQueryClient();
  const [isDeleteDialogOpen, setIsDeleteDialogOpen] = useState(false);
  const { t } = useLocalizedTranslation();

  const deleteStatusPageMutation = useMutation({
    ...deleteStatusPagesByIdMutation({
      path: { id: statusPage.id! },
    }),
    onSuccess: () => {
      toast.success(t("status_pages.messages.deleted_successfully"));
      queryClient.invalidateQueries({
        queryKey: getStatusPagesInfiniteQueryKey(),
      });
      setIsDeleteDialogOpen(false);
    },
    onError: commonMutationErrorHandler(t("status_pages.messages.delete_failed")),
  });

  const handleView = (e: React.MouseEvent<HTMLDivElement>) => {
    e.stopPropagation();

    if (statusPage.slug) {
      window.open(`/status/${statusPage.slug}`, "_blank");
    }
  };

  const handleDelete = () => {
    if (statusPage.id) {
      deleteStatusPageMutation.mutate({
        path: { id: statusPage.id },
      });
    }
  };

  return (
    <>
      <ListRow
        icon={Globe}
        title={statusPage.title}
        badges={
          <span
            className={cn(
              "flex items-center gap-1.5 text-xs font-medium",
              statusPage.published ? "text-status-up" : "text-muted-foreground"
            )}
          >
            <span className="size-1.5 rounded-full bg-current" aria-hidden />
            {statusPage.published ? t("status_pages.published_status") : t("status_pages.draft_status")}
          </span>
        }
        meta={`/status/${statusPage.slug}`}
        onClick={() => onClick?.()}
        actions={
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon" aria-label={t("security.api_keys.table.headers.actions")}>
                  <MoreHorizontal className="h-4 w-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onClick={handleView}>
                  <ExternalLink className="mr-2 h-4 w-4" />
                  {t("status_pages.view_page")}
                </DropdownMenuItem>

                <DropdownMenuItem
                  onClick={(e) => {
                    e.stopPropagation();
                    setIsDeleteDialogOpen(true);
                  }}
                >
                  <Trash className="mr-2 h-4 w-4" />
                  {t("common.delete")}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
        }
      />

      <AlertDialog
        open={isDeleteDialogOpen}
        onOpenChange={setIsDeleteDialogOpen}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("status_pages.delete_dialog.title")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("status_pages.delete_dialog.description", {
                title: statusPage.title,
              })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleDelete}
              className="bg-destructive text-white hover:bg-destructive/90"
            >
              {t("common.delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
};

export default StatusPageCard;

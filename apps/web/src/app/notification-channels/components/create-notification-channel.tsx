import CreateEditNotificationChannel from "../components/create-edit-notification-channel";
import type { NotificationChannelFormValues } from "../channel-types/registry";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { postNotificationChannelsMutation } from "@/api/@tanstack/react-query.gen";
import { toast } from "sonner";
import { commonMutationErrorHandler } from "@/lib/utils";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import type { NotificationChannelModel } from "@/api";
import { channelCreateBody, type ChannelEvents } from "../channel-payload";
import { invalidateChannelLists } from "../channel-queries";

// The form that creates a channel. `isDefault` makes it a default channel for new monitors.
const CreateNotificationChannel = ({
  onSuccess,
  isDefault = false,
  hideTitle = false,
}: {
  onSuccess: (notifier: NotificationChannelModel) => void;
  isDefault?: boolean;
  // On a page whose header already says it
  hideTitle?: boolean;
}) => {
  const { t } = useLocalizedTranslation();
  const queryClient = useQueryClient();

  const createNotifierMutation = useMutation({
    ...postNotificationChannelsMutation(),
    onSuccess: (response) => {
      toast.success(t("notifications.messages.created_success"));

      invalidateChannelLists(queryClient);
      onSuccess(response.data);
    },
    onError: commonMutationErrorHandler(t("notifications.messages.create_failed")),
  });

  const handleSubmit = (data: NotificationChannelFormValues, events: ChannelEvents) => {
    createNotifierMutation.mutate({
      body: channelCreateBody(data, isDefault, events),
    });
  };

  return <CreateEditNotificationChannel onSubmit={handleSubmit} hideTitle={hideTitle} />;
};

export default CreateNotificationChannel;

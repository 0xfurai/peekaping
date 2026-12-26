import { z } from "zod";
import { withSavedSecret } from "../../secrets";

export const wxPusherSchema = z.object({
  type: z.literal("wxpusher"),
  spt: withSavedSecret(
    z.string().regex(/^SPT_[a-zA-Z0-9_-]+$/, "Enter one personal token starting with SPT_")
  ),
});

export const wxPusherDefaultValues: z.infer<typeof wxPusherSchema> = {
  type: "wxpusher",
  spt: "",
};

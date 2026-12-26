import { defineChannelType } from "../definition";
import { wxPusherSchema, wxPusherDefaultValues } from "./schema";
import WxPusherForm from "./form";

export const wxPusherChannelType = defineChannelType({
  type: "wxpusher",
  displayName: "WxPusher",
  schema: wxPusherSchema,
  defaultValues: wxPusherDefaultValues,
  Form: WxPusherForm,
});

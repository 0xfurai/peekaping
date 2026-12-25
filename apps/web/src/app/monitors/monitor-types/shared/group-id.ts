// The group_id an edit sends: only one the user chose. Omitted, the server leaves the monitor where
// it is, even if it was moved since the form opened; "" takes it out of its group.
export const chosenGroupId = (chosen: string | undefined, saved: string | undefined): string | undefined =>
  (chosen ?? "") === (saved ?? "") ? undefined : (chosen ?? "");

import { useState } from "react";

// For a dialog mounted only while open, without a trigger of its own: gives the focus back to what
// had it when the dialog opened, or to what instead finds, for when the opener is about to go. Pass
// the result as the content's onCloseAutoFocus.
export const useReturnFocus = (instead?: () => HTMLElement | null) => {
  const [opener] = useState(() => document.activeElement);
  return (event: Event) => {
    event.preventDefault();
    const target = instead?.() ?? opener;
    if (target instanceof HTMLElement) target.focus();
  };
};

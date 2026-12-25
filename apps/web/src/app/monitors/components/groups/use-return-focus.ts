import { useState } from "react";

// For a dialog mounted only while open, without a trigger of its own: gives the focus back to what
// had it when the dialog opened. Pass the result as the content's onCloseAutoFocus.
export const useReturnFocus = () => {
  const [opener] = useState(() => document.activeElement);
  return (event: Event) => {
    event.preventDefault();
    if (opener instanceof HTMLElement) opener.focus();
  };
};

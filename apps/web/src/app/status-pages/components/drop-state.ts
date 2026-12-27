import { createContext, useContext } from "react";
import type { Drop, DropPlace } from "./section-layout";

// Where the dragged monitor would land, or null. The list draws the drop line from it.
export const DropStateContext = createContext<{ place: DropPlace; side: Drop["side"] } | null>(null);

export const useDropState = () => useContext(DropStateContext);

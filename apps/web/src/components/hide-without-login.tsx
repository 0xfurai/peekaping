import type { ReactNode } from "react";
import { Navigate } from "react-router-dom";
import { useLoginOff } from "@/hooks/useLoginOff";

// A page about accounts and other people. An install without login (DISABLE_AUTH) has neither, so
// its address leads to another page there.
export function HideWithoutLogin({ to, children }: { to: string; children: ReactNode }) {
  return useLoginOff() ? <Navigate to={to} replace /> : children;
}

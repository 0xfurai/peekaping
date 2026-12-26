import type { ReactNode } from "react";
import { BrandMark } from "@/components/brand-mark";

// The centred card layout of the pages a visitor or a signed-in user opens from an emailed link
export function AuthPageShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col items-center justify-center gap-6 bg-background page-glow p-6 md:p-10">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <div className="flex items-center gap-2 self-center font-medium">
          <BrandMark />
          Peekaping
        </div>
        {children}
      </div>
    </div>
  );
}

import { BrandMark } from "@/components/brand-mark";
import { LoginForm } from "./components/login-form";

export default function SHLoginPage() {
  return (
    <div className="flex min-h-svh flex-col items-center justify-center gap-6 bg-background page-glow p-6 md:p-10">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <a href="#" className="flex items-center gap-2 self-center font-medium">
          <BrandMark />
          Peekaping
        </a>

        <LoginForm />
      </div>
    </div>
  );
}

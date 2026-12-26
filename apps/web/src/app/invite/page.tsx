import { BrandMark } from "@/components/brand-mark";
import { useParams } from "react-router-dom";
import { InviteLanding } from "./invite-landing";

const InvitePage = () => {
  const { token = "" } = useParams();
  return (
    <div className="flex min-h-svh flex-col items-center justify-center gap-6 bg-background page-glow p-6 md:p-10">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <div className="flex items-center gap-2 self-center font-medium">
          <BrandMark />
          Peekaping
        </div>

        <InviteLanding token={token} />
      </div>
    </div>
  );
};

export default InvitePage;

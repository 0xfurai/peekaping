import {
  SidebarInset,
  SidebarProvider,
  // SidebarTrigger
} from "@/components/ui/sidebar";
import { useLocation } from "react-router-dom";
import { AdminSidebar } from "@/components/admin-sidebar";
import { AppSidebar } from "@/components/app-sidebar";
import { isAdminPath } from "@/lib/workspace-path";
import { SiteHeader, type ParentPage } from "./components/app-header";
import { LoginOffBanner } from "./components/login-off-banner";
import { SuspendedWorkspaceBanner } from "./components/suspended-workspace-banner";
import { TelemetryNotice } from "./components/telemetry-notice";
import { VerificationBanner } from "./components/verification-banner";
import { WorkspaceDeletionBanner } from "./components/workspace-deletion-banner";
import { useLocalizedTranslation } from "./hooks/useTranslation";

export default function Layout({
  children,
  pageName,
  description,
  parent,
  ownHeading,
  error,
  isLoading,
  onCreate,
}: {
  children: React.ReactNode;
  pageName: string;
  description?: React.ReactNode;
  parent?: ParentPage;
  ownHeading?: boolean;
  onCreate?: () => void;
  error?: React.ReactNode;
  isLoading?: boolean;
  }) {
  const { t } = useLocalizedTranslation();
  // The admin area has a sidebar of its own, since it is outside every workspace
  const { pathname } = useLocation();

  return (
    <SidebarProvider>
      {isAdminPath(pathname) ? (
        <AdminSidebar />
      ) : (
        <AppSidebar />
      )}
      <SidebarInset className="page-glow">
        <SiteHeader
          pageName={pageName}
          description={description}
          parent={parent}
          ownHeading={ownHeading}
          onCreate={onCreate}
        />
        <div className="empty:hidden mx-auto w-full max-w-6xl px-4 pt-4 lg:px-8">
          <LoginOffBanner />
        </div>
        <div className="empty:hidden mx-auto w-full max-w-6xl px-4 pt-4 lg:px-8">
          <SuspendedWorkspaceBanner />
        </div>
        <div className="empty:hidden mx-auto w-full max-w-6xl px-4 pt-4 lg:px-8">
          <WorkspaceDeletionBanner />
        </div>
        <div className="empty:hidden mx-auto w-full max-w-6xl px-4 pt-4 lg:px-8">
          <VerificationBanner />
        </div>
        <div className="empty:hidden mx-auto w-full max-w-6xl px-4 pt-4 lg:px-8">
          <TelemetryNotice />
        </div>
        {isLoading ? (
          <div className="mx-auto w-full max-w-6xl px-4 pt-2 lg:px-8">{t("common.loading")}</div>
        ) : (
          error || <main className="mx-auto w-full max-w-6xl px-4 pt-3 pb-16 lg:px-8">{children}</main>
        )}
      </SidebarInset>
    </SidebarProvider>
  );
}

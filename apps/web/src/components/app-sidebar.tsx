import {
  ActivityIcon,
  Network,
  HelpCircleIcon,
  WrenchIcon,
  Vibrate,
  ListCheckIcon,
  Tag,
  ShieldIcon,
} from "lucide-react";

import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { BrandMark } from "./brand-mark";
import { NavUser } from "./nav-user";
import { NavMain } from "./nav-main";
import { NavSecondary } from "./nav-secondary";
import { WorkspaceSwitcher } from "./workspace-switcher";
import { useAuthStore } from "@/store/auth";
import { VersionLink } from "./version-link";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";
import { useCurrentAccess } from "@/hooks/useCurrentAccess";
import { Link } from "react-router-dom";

export function AppSidebar(props: React.ComponentProps<typeof Sidebar>) {
  const user = useAuthStore((state) => state.user);
  const { t } = useLocalizedTranslation();
  const workspacePath = useWorkspacePath();
  const { instanceAdmin } = useCurrentAccess();

  const data = {
    user: {
      name: "shadcn",
      email: "m@example.com",
      avatar: "/avatars/shadcn.jpg",
    },
    navMain: [
      {
        title: t("navigation.monitors"),
        url: "/monitors",
        icon: ActivityIcon,
      },
      {
        title: t("navigation.maintenance"),
        url: "/maintenances",
        icon: WrenchIcon,
      },
      {
        title: t("navigation.status_pages"),
        url: "/status-pages",
        icon: ListCheckIcon,
      },
    ],
    navSetup: [
      {
        title: t("navigation.notification_channels"),
        url: "/notification-channels",
        icon: Vibrate,
      },
      {
        title: t("navigation.tags"),
        url: "/tags",
        icon: Tag,
      },
      {
        title: t("navigation.proxies"),
        url: "/proxies",
        icon: Network,
      },
      // What belongs to the install (probes, users) lives in the admin area, outside the
      // workspace: only an instance admin is offered it
      ...(instanceAdmin
        ? [{ title: t("navigation.admin"), url: "/admin", icon: ShieldIcon, absolute: true }]
        : []),
    ],
    navSecondary: [
      {
        title: "Get Help",
        url: "https://docs.peekaping.com",
        icon: HelpCircleIcon,
        target: "_blank",
      },
    ],
  };

  return (
    <Sidebar collapsible="offcanvas" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              asChild
              className="data-[slot=sidebar-menu-button]:!p-1.5"
            >
              <Link to={workspacePath("/")}>
                <BrandMark />
                <span className="text-base font-semibold tracking-tight text-foreground">Peekaping</span>
              </Link>
            </SidebarMenuButton>
            <VersionLink />
          </SidebarMenuItem>
        </SidebarMenu>
        <WorkspaceSwitcher />
      </SidebarHeader>

      <SidebarContent>
        <NavMain items={data.navMain} />
        <NavMain items={data.navSetup} />
        <NavSecondary items={data.navSecondary} className="mt-auto" />
      </SidebarContent>

      <SidebarFooter>
        {user && (
          <NavUser
            user={{
              name: user.email!,
              email: user.email!,
            }}
          />
        )}
      </SidebarFooter>
    </Sidebar>
  );
}

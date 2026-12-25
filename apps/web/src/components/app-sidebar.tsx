import {
  Home,
  Network,
  // Vibrate,
  ArrowUpCircleIcon,
  HelpCircleIcon,
  SettingsIcon,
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
import { NavUser } from "./nav-user";
import { NavMain } from "./nav-main";
import { NavSecondary } from "./nav-secondary";
import { WorkspaceSwitcher } from "./workspace-switcher";
import { useAuthStore } from "@/store/auth";
import { VERSION } from "../version";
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
        icon: Home,
      },
      {
        title: t("navigation.maintenance"),
        url: "/maintenances",
        icon: SettingsIcon,
      },
      {
        title: t("navigation.status_pages"),
        url: "/status-pages",
        icon: ListCheckIcon,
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
      {
        title: t("navigation.notification_channels"),
        url: "/notification-channels",
        icon: Vibrate,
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
                <ArrowUpCircleIcon className="h-5 w-5" />
                <span className="text-base font-semibold">Peekaping</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
        <WorkspaceSwitcher />
      </SidebarHeader>

      <SidebarContent>
        <NavMain items={data.navMain} />
        <NavSecondary items={data.navSecondary} className="mt-auto" />
        <div className="text-xs text-muted-foreground w-full mb-2 select-none px-4">
          <a
            href={`https://github.com/0xfurai/peekaping/releases/tag/${VERSION}`}
            target="_blank"
            rel="noopener noreferrer"
            className="hover:underline focus-visible:underline"
          >
            v{VERSION}
          </a>
        </div>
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

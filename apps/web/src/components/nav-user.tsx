"use client";

import { LogOutIcon, MoreVerticalIcon, SettingsIcon, ShieldCheckIcon, ShieldOffIcon } from "lucide-react";

import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { useAuthStore } from "@/store/auth";
import { useNavigate } from "react-router-dom";
import { useLoginOff } from "@/hooks/useLoginOff";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";

export function NavUser({
  user,
}: {
  user: {
    name: string;
    email: string;
  };
}) {
  const { isMobile } = useSidebar();
  const clearTokens = useAuthStore((state) => state.clearTokens);
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const { t } = useLocalizedTranslation();

  const handleLogout = () => {
    clearTokens();
    navigate("/login");
  };

  // Without login nobody is signed in as anyone: the menu says so in place of the account's address
  const loginOff = useLoginOff();
  const initial = loginOff ? <ShieldOffIcon className="size-4" /> : user.email.charAt(0).toUpperCase();
  const identity = loginOff ? (
    <span className="truncate font-medium">{t("login_off.title")}</span>
  ) : (
    <>
      <span className="truncate font-medium">{user.name}</span>
      {/* The app has no name for a user but the address, which is enough to say once */}
      {user.email !== user.name && (
        <span className="truncate text-xs text-muted-foreground">{user.email}</span>
      )}
    </>
  );

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              size="lg"
              className="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
            >
              <Avatar className="h-8 w-8 rounded-lg">
                {/* <AvatarImage src={user.avatar} alt={user.name} /> */}
                <AvatarFallback className="rounded-lg">
                  {initial}
                </AvatarFallback>
              </Avatar>
              <div className="grid flex-1 text-left text-sm leading-tight">
                {identity}
              </div>
              <MoreVerticalIcon className="ml-auto size-4" />
            </SidebarMenuButton>
          </DropdownMenuTrigger>

          <DropdownMenuContent
            className="w-[--radix-dropdown-menu-trigger-width] min-w-56 rounded-lg"
            side={isMobile ? "bottom" : "right"}
            align="end"
            sideOffset={4}
          >
            <DropdownMenuLabel className="p-0 font-normal">
              <div className="flex items-center gap-2 px-1 py-1.5 text-left text-sm">
                <Avatar className="h-8 w-8 rounded-lg">
                  <AvatarFallback className="rounded-lg">
                    {initial}
                  </AvatarFallback>
                </Avatar>
                <div className="grid flex-1 text-left text-sm leading-tight">
                  {identity}
                </div>
              </div>
            </DropdownMenuLabel>

            <DropdownMenuSeparator />

            <DropdownMenuGroup>
              <DropdownMenuItem onClick={() => navigate(workspacePath("/security"))}>
                <ShieldCheckIcon />
                {t("common.security")}
              </DropdownMenuItem>

              <DropdownMenuItem onClick={() => navigate(workspacePath("/settings"))}>
                <SettingsIcon />
                {t("common.settings")}
              </DropdownMenuItem>
            </DropdownMenuGroup>

            {!loginOff && (
              <>
                <DropdownMenuSeparator />

                <DropdownMenuItem onClick={handleLogout}>
                  <LogOutIcon />
                  {t("common.logout")}
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

"use client";

import { type LucideIcon } from "lucide-react";

import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { Link, useLocation } from "react-router-dom";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";

export function NavMain({
  items,
}: {
  items: {
    title: string;
    url: string;
    icon?: LucideIcon;
    // An address outside every workspace, such as the admin area's, which is not put in one
    absolute?: boolean;
  }[];
}) {
  const workspacePath = useWorkspacePath();
  const { pathname } = useLocation();
  return (
    <SidebarGroup className="py-1.5">
      <SidebarGroupContent className="flex flex-col gap-2">
        <SidebarMenu className="gap-0.5">
          {items.map((item) => {
            const to = item.absolute ? item.url : workspacePath(item.url);
            const active = pathname === to || pathname.startsWith(`${to}/`);
            return (
              <SidebarMenuItem key={item.title}>
                <SidebarMenuButton
                  tooltip={item.title}
                  isActive={active}
                  className="data-[active=true]:shadow-panel data-[active=true]:[&>svg]:text-primary"
                  asChild
                >
                  <Link to={to} aria-current={active ? "page" : undefined}>
                    {item.icon && <item.icon />}
                    <span>{item.title}</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            );
          })}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}

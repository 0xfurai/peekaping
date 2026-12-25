"use client";

import * as React from "react";
import { type LucideIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { SidebarGroup, SidebarGroupContent } from "@/components/ui/sidebar";
import { ModeToggle } from "./mode-toggle";
import { Link } from "react-router-dom";
import { LanguageSelector } from "./LanguageSelector";

export function NavSecondary({
  items,
  ...props
}: {
  items: {
    title: string;
    url: string;
    icon: LucideIcon;
    target?: string;
  }[];
} & React.ComponentPropsWithoutRef<typeof SidebarGroup>) {
  return (
    <SidebarGroup {...props}>
      <SidebarGroupContent className="flex items-center gap-1">
        <LanguageSelector />
        {items.map((item) => (
          <Button key={item.title} variant="ghost" size="icon" className="shrink-0 text-muted-foreground" asChild>
            <Link to={item.url} target={item.target} title={item.title}>
              <item.icon aria-hidden />
              <span className="sr-only">{item.title}</span>
            </Link>
          </Button>
        ))}
        <ModeToggle />
      </SidebarGroupContent>
    </SidebarGroup>
  );
}

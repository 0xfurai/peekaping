import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Routes } from "react-router-dom";
import { renderToStaticMarkup } from "react-dom/server";
import SecurityPage from "@/app/security/page";
import { DangerZoneCard } from "@/app/settings/danger-zone-card";
import SettingsPage from "@/app/settings/page";
import { SidebarProvider } from "@/components/ui/sidebar";
import { protectedRoutes } from "@/routes/protected-routes";
import { renderAs, text, WORKSPACE_ID } from "@/test-support/render-with-me";
import { AdminSidebar } from "./admin-sidebar";
import { LoginOffBanner } from "./login-off-banner";
import { NavUser } from "./nav-user";
import { NoWorkspace } from "./no-workspace";
import { OpenSessionFailure } from "./open-session";

// PP-412: what the app hides, and says, on an install without login (DISABLE_AUTH)

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));
vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC", setTimezone: () => {} }),
}));
// A static render runs no effects, so a redirect would show nothing. Show where it goes.
vi.mock("react-router-dom", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-router-dom")>()),
  Navigate: ({ to }: { to: string }) => <span data-redirect={to} />,
}));
// A closed menu renders nothing: open it
vi.mock("@/components/ui/dropdown-menu", () => {
  const Open = ({ children }: { children?: ReactElement }) => <div>{children}</div>;
  return {
    DropdownMenu: Open,
    DropdownMenuContent: Open,
    DropdownMenuGroup: Open,
    DropdownMenuItem: Open,
    DropdownMenuLabel: Open,
    DropdownMenuSeparator: () => <hr />,
    DropdownMenuTrigger: Open,
  };
});

const storage = new Map<string, string>();
beforeEach(() => {
  vi.stubGlobal("localStorage", { getItem: (key: string) => storage.get(key) ?? null });
});
afterEach(() => {
  storage.clear();
  vi.unstubAllGlobals();
});

const show = (loginOff: boolean, ui: ReactElement, path?: string) =>
  renderAs({ instanceAdmin: true, role: "owner", loginOff }, ui, path);

const EMAIL = "someone@example.com";
const userMenu = (
  <SidebarProvider>
    <NavUser user={{ name: EMAIL, email: EMAIL }} />
  </SidebarProvider>
);

describe("without login", () => {
  it.each([
    ["the account cards on Security", <SecurityPage />, text("security.delete_account.title")],
    ["the members card on Settings", <SettingsPage />, text("members.settings_card.title")],
    ["the workspace's deletion", <DangerZoneCard />, text("settings.danger_zone.button")],
    ["the log out item", userMenu, text("common.logout")],
    ["the account's email in the menu", userMenu, EMAIL],
    ["making a workspace, which the server does then", <NoWorkspace />, text("workspaces.create_first")],
    ["the log out button of a user without a workspace", <NoWorkspace />, text("common.logout")],
    ["the admin area's Users link", <SidebarProvider><AdminSidebar /></SidebarProvider>, 'href="/admin/users"'],
  ])("hides %s, which an install with login shows", (_, ui, shown) => {
    expect(show(false, ui)).toContain(shown);
    expect(show(true, ui)).not.toContain(shown);
  });

  it("keeps the API keys on Security, with the warning once", () => {
    const html = show(true, <SecurityPage />, `/w/${WORKSPACE_ID}/security`);
    expect(html).toContain(text("security.api_keys.title"));
    expect(html.split(text("login_off.warning"))).toHaveLength(2);
    expect(html).not.toContain('type="password"');
    expect(html).not.toContain(text("security.sso_only"));
  });

  it.each([
    ["/admin/users", "/admin/workspaces"],
    [`/w/${WORKSPACE_ID}/settings/members`, "../settings"],
  ])("leads %s to %s", (path, target) => {
    expect(show(true, <Routes>{protectedRoutes}</Routes>, path)).toContain(`data-redirect="${target}"`);
    expect(show(false, <Routes>{protectedRoutes}</Routes>, path)).not.toContain("data-redirect");
  });
});

describe("LoginOffBanner", () => {
  it("warns on every page until this browser dismisses it", () => {
    expect(show(true, <LoginOffBanner />)).toContain(text("login_off.warning"));
    storage.set("login-off-warning-dismissed", "true");
    expect(show(true, <LoginOffBanner />)).toBe("");
  });

  it("says nothing on an install with login", () => {
    expect(show(false, <LoginOffBanner />)).toBe("");
  });
});

describe("OpenSessionFailure", () => {
  it("names the address that isn't allowed, and the setting that allows it", () => {
    vi.stubGlobal("window", { location: { origin: "https://peek.example.com" } });
    const html = renderToStaticMarkup(
      <OpenSessionFailure messageKey="login_off.address_not_allowed" onRetry={() => {}} />
    );
    expect(html).toContain("https://peek.example.com");
    expect(html).toContain("CLIENT_URL");
  });
});

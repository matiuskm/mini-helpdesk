import type { Role } from "./api";

export type NavItem = { href: string; key: "home" | "tickets" | "newTicket" | "canned" | "categories" | "storage" | "attachSettings" | "users" | "teams" | "departments" | "audit" | "security" };

/** Menu utama per peran. Satu sumber untuk bilah atas dan drawer mobile; menu admin tidak pernah ada untuk non-admin. */
export function navItems(role: Role | undefined): NavItem[] {
  const items: NavItem[] = [{ href: "/", key: "home" }, { href: "/tickets", key: "tickets" }, { href: "/tickets/new", key: "newTicket" }];
  if (role === "agent" || role === "team_lead" || role === "admin") items.push({ href: "/settings/canned", key: "canned" });
  if (role === "admin") {
    items.push({ href: "/admin/categories", key: "categories" }, { href: "/admin/storage", key: "storage" }, { href: "/admin/settings/attachments", key: "attachSettings" },
      { href: "/admin/users", key: "users" }, { href: "/admin/teams", key: "teams" }, { href: "/admin/departments", key: "departments" },
      { href: "/admin/audit", key: "audit" }, { href: "/admin/settings/security", key: "security" },
    );
  }
  return items;
}

export function isActive(pathname: string, href: string): boolean {
  if (href === "/") return pathname === "/";
  // "/tickets" tidak aktif saat di "/tickets/new" (menu terpisah).
  if (href === "/tickets" && pathname.startsWith("/tickets/new")) return false;
  return pathname === href || pathname.startsWith(href + "/");
}

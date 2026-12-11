import type { Role } from "./api";

export type NavItem = { href: string; key: "home" | "users" | "teams" | "departments" | "audit" | "security" };

/** Menu utama per peran. Satu sumber untuk bilah atas dan drawer mobile; menu admin tidak pernah ada untuk non-admin. */
export function navItems(role: Role | undefined): NavItem[] {
  const items: NavItem[] = [{ href: "/", key: "home" }];
  if (role === "admin") {
    items.push(
      { href: "/admin/users", key: "users" }, { href: "/admin/teams", key: "teams" }, { href: "/admin/departments", key: "departments" },
      { href: "/admin/audit", key: "audit" }, { href: "/admin/settings/security", key: "security" },
    );
  }
  return items;
}

export function isActive(pathname: string, href: string): boolean {
  return href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(href + "/");
}

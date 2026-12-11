import type { ReactNode } from "react";
import { RoleGate } from "@/components/Protected";

export default function Layout({ children }: { children: ReactNode }) {
  return <RoleGate roles={["admin"]}>{children}</RoleGate>;
}

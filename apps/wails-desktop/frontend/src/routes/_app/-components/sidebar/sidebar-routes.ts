/* Sidebar entries. Add a route under routes/_app and list it here; tab labels
   and icons are read from this list too (shell/tabs/tab-labels.ts). */
import type { LinkProps } from "@tanstack/react-router";
import { BookMarked, Boxes, type LucideIcon, Settings, Star, UserRound } from "lucide-react";

export type SidebarItem = {
  title: string;
  href: NonNullable<LinkProps["to"]>;
  icon: LucideIcon;
  sublinks?: SidebarItem[];
};

export const primaryRoutes = [
  { title: "Profile", href: "/profile", icon: UserRound },
  { title: "Repositories", href: "/repos", icon: BookMarked },
  { title: "Starred", href: "/stars", icon: Star },
  { title: "Embeddings", href: "/embeddings", icon: Boxes },
] satisfies SidebarItem[];

/** Pinned to the bottom of the sidebar, above the account menu. */
export const footerRoutes = [
  { title: "Settings", href: "/settings", icon: Settings },
] satisfies SidebarItem[];

/** Restores the collapsed/expanded state the shared SidebarProvider writes to a cookie. */
export function readSidebarOpen(): boolean {
  const match = document.cookie.match(/(?:^|;\s*)sidebar_state=(true|false)/);
  return match ? match[1] === "true" : true;
}

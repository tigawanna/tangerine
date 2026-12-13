/* A tab's label and icon, worked out from its location: the sidebar section's
   name and icon, and for a page below a section (e.g. /repos/<name>) the last
   path segment. */
import { File, type LucideIcon } from "lucide-react";
import { footerRoutes, primaryRoutes, type SidebarItem } from "../../sidebar/sidebar-routes";

export type TabDescription = {
  title: string;
  icon: LucideIcon;
};

function flatten(items: SidebarItem[]): SidebarItem[] {
  return items.flatMap((item) => [item, ...flatten(item.sublinks ?? [])]);
}

const sections = new Map<string, TabDescription>(
  flatten([...primaryRoutes, ...footerRoutes]).map((item) => [
    item.href,
    { title: item.title, icon: item.icon },
  ]),
);

/** Label and icon for the tab showing `path`. */
export function describeTab({ path }: { path: string }): TabDescription {
  const pathname = path.split(/[?#]/)[0] || "/";
  const parts = pathname.split("/").filter(Boolean);
  const section = sections.get(`/${parts[0] ?? ""}`);
  if (!section) return { title: decodeURIComponent(parts.at(-1) ?? "Page"), icon: File };
  if (parts.length < 2) return section;
  return { title: decodeURIComponent(parts.at(-1) ?? section.title), icon: section.icon };
}

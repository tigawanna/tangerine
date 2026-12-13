/* Sidebar links with collapsible groups; tooltips name each icon while the
   sidebar is collapsed to its icon rail. Ported from Crafted's packages/ui. */
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  useSidebar,
} from "@/components/ui/sidebar";
import { Link, useRouterState } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import type { SidebarItem } from "./sidebar-routes";

/** Pathname without search or trailing slash. */
function normalizePath(path: string): string {
  const base = path.split("?")[0] ?? "";
  if (base.length > 1 && base.endsWith("/")) return base.slice(0, -1);
  return base || "/";
}

/** A link is active on its own page and on any page below it. */
function matches(pathname: string, href: string): boolean {
  const p = normalizePath(pathname);
  const h = normalizePath(href);
  if (p === h) return true;
  return h !== "/" && p.startsWith(`${h}/`);
}

export function SidebarLinks({
  links,
  nested = false,
}: {
  links: SidebarItem[];
  nested?: boolean;
}) {
  const { state, toggleSidebar } = useSidebar();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const collapsed = state === "collapsed";
  const Container = nested ? SidebarMenuSub : SidebarMenu;

  return (
    <Container>
      {links.map((item) => {
        if (item.sublinks?.length) {
          const open = item.sublinks.some((sub) => matches(pathname, sub.href));
          return (
            <Collapsible
              key={item.title}
              asChild
              defaultOpen={open}
              className="group/collapsible"
              onOpenChange={() => {
                // Opening a group from the icon rail expands the sidebar.
                if (collapsed) toggleSidebar();
              }}
            >
              <SidebarMenuItem>
                <CollapsibleTrigger asChild>
                  <SidebarMenuButton
                    isActive={open}
                    tooltip={item.title}
                    className="data-[state=open]:bg-primary/40"
                  >
                    <item.icon />
                    <span>{item.title}</span>
                    <ChevronRight className="ml-auto transition-transform duration-200 group-data-[state=open]/collapsible:rotate-90" />
                  </SidebarMenuButton>
                </CollapsibleTrigger>
                <CollapsibleContent>
                  <SidebarLinks links={item.sublinks} nested />
                </CollapsibleContent>
              </SidebarMenuItem>
            </Collapsible>
          );
        }

        return (
          <SidebarMenuItem key={item.title}>
            <SidebarMenuButton asChild isActive={matches(pathname, item.href)} tooltip={item.title}>
              <Link to={item.href} data-test={`sidebar-${normalizePath(item.href).slice(1)}`}>
                <item.icon />
                <span>{item.title}</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        );
      })}
    </Container>
  );
}

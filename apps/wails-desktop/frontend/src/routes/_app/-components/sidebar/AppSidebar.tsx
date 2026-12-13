/* Collapsible sidebar in Crafted's style: primary-tinted panel, icon rail when
   collapsed (Ctrl/Cmd+B or the rail), account menu in the footer. */
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
} from "@/components/ui/sidebar";
import { Link } from "@tanstack/react-router";
import { Citrus } from "lucide-react";
import { SidebarLinks } from "./SidebarLinks";
import { footerRoutes, primaryRoutes } from "./sidebar-routes";
import { SidebarUser } from "./SidebarUser";

export function AppSidebar() {
  return (
    <Sidebar collapsible="icon" data-test="app-sidebar">
      <SidebarHeader className="bg-primary/15">
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild tooltip="Tangerine">
              <Link to="/profile">
                <span className="bg-primary text-primary-content grid size-8 shrink-0 place-items-center rounded-lg">
                  <Citrus className="size-4" aria-hidden />
                </span>
                <span className="font-serif text-lg font-semibold">Tangerine</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent className="bg-primary/10 pt-1">
        <SidebarGroup>
          <SidebarGroupLabel className="text-sm font-semibold tracking-wide">
            Menu
          </SidebarGroupLabel>
          <SidebarLinks links={primaryRoutes} />
        </SidebarGroup>
        <SidebarGroup className="mt-auto">
          <SidebarLinks links={footerRoutes} />
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter className="bg-primary/15 gap-3 pb-3">
        <SidebarUser />
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  );
}

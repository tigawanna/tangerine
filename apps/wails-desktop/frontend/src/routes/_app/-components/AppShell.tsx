/* Signed-in chrome, in Crafted's layout: collapsible sidebar on the left,
   editor-style tabs over the page, a status bar under it. */
import { SidebarInset, SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar";
import { TooltipProvider } from "@/components/ui/tooltip";
import { Outlet } from "@tanstack/react-router";
import { GlobalSearch } from "./search/GlobalSearch";
import { useShellCommands } from "./shell/hooks/use-shell-commands";
import { useShellShortcuts } from "./shell/hooks/use-shell-shortcuts";
import { useTabSync } from "./shell/hooks/use-tab-sync";
import { StatusBar } from "./shell/status-bar/StatusBar";
import { TabStrip } from "./shell/tabs/TabStrip";
import { AppSidebar } from "./sidebar/AppSidebar";
import { readSidebarOpen } from "./sidebar/sidebar-routes";

export function AppShell() {
  return (
    <TooltipProvider>
      <SidebarProvider defaultOpen={readSidebarOpen()} className="h-svh min-h-0 overflow-hidden">
        <AppSidebar />
        <SidebarInset className="min-h-0 min-w-0">
          <ShellBody />
        </SidebarInset>
      </SidebarProvider>
    </TooltipProvider>
  );
}

/** Inside SidebarProvider: the commands toggle the sidebar. */
function ShellBody() {
  const commands = useShellCommands();
  useTabSync();
  useShellShortcuts({ commands });

  return (
    <>
      <div className="border-base-content/10 bg-base-200 flex h-9 shrink-0 items-center border-b">
        <SidebarTrigger
          className="mx-1 size-7 shrink-0"
          title="Toggle sidebar (Ctrl+B)"
          data-test="sidebar-toggle"
        />
        <div className="h-full min-w-0 flex-1">
          <TabStrip commands={commands} />
        </div>
        <div className="mr-2 flex shrink-0 items-center">
          <GlobalSearch />
        </div>
      </div>
      <main
        id="app-scroll"
        className="@container/main flex min-h-0 w-full min-w-0 flex-1 flex-col overflow-auto p-4 md:p-6"
      >
        <Outlet />
      </main>
      <StatusBar />
    </>
  );
}

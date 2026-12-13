/* Sidebar footer account menu: avatar + name, sign out. Avatar only when collapsed. */
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { useAuthActions, useSession } from "@/data-access-layer/auth/session";
import { initials } from "@/lib/initials";
import { Link } from "@tanstack/react-router";
import { ChevronsUpDown, LogOut, Settings, UserRound } from "lucide-react";

export function SidebarUser() {
  const { data: session } = useSession();
  const { signOut } = useAuthActions();
  const { state, isMobile } = useSidebar();
  const user = session?.user;
  if (!user) return null;

  const expanded = state === "expanded" || isMobile;
  const login = user.githubUsername ? `@${user.githubUsername}` : user.email;

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              size="lg"
              tooltip={user.name}
              data-test="sidebar-account"
              className="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
            >
              <Avatar className="size-8 shrink-0 rounded-lg">
                <AvatarImage src={user.image ?? undefined} alt="" />
                <AvatarFallback className="rounded-lg text-xs">
                  {initials(user.name)}
                </AvatarFallback>
              </Avatar>
              {expanded ? (
                <>
                  <div className="grid flex-1 text-left text-sm leading-tight">
                    <span className="truncate font-medium">{user.name}</span>
                    <span className="truncate text-xs opacity-70">{login}</span>
                  </div>
                  <ChevronsUpDown className="ml-auto size-4" aria-hidden />
                </>
              ) : null}
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            className="min-w-56 rounded-lg"
            side={isMobile ? "bottom" : "right"}
            align="end"
          >
            <DropdownMenuLabel className="grid gap-1 font-normal">
              <span className="truncate text-sm font-medium">{user.email}</span>
              {session.persistent ? null : (
                <span className="text-warning text-xs text-pretty">
                  No system keychain found: you will be signed out when the app closes.
                </span>
              )}
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuItem asChild>
              <Link to="/profile">
                <UserRound /> Profile
              </Link>
            </DropdownMenuItem>
            <DropdownMenuItem asChild>
              <Link to="/settings" data-test="sidebar-user-settings">
                <Settings /> Settings
              </Link>
            </DropdownMenuItem>
            <DropdownMenuItem
              data-test="sign-out"
              disabled={signOut.isPending}
              onClick={() => signOut.mutate()}
            >
              <LogOut /> Sign out
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

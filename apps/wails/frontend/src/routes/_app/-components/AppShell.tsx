import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { initials } from "@/lib/initials";
import { type SessionUser, useAuthActions } from "@/data-access-layer/auth/session";
import { getRouteApi, Link, Outlet } from "@tanstack/react-router";
import { BookMarked, LogOut, type LucideIcon, Star, UserRound } from "lucide-react";

const appRoute = getRouteApi("/_app");

type NavItem = {
  to: "/profile" | "/repos" | "/stars";
  label: string;
  icon: LucideIcon;
};

/** Sidebar entries. Add a route under routes/_app and list it here. */
const NAV_ITEMS: readonly NavItem[] = [
  { to: "/profile", label: "Profile", icon: UserRound },
  { to: "/repos", label: "Repositories", icon: BookMarked },
  { to: "/stars", label: "Starred", icon: Star },
];

/** Signed-in layout: sidebar (top bar on small windows) + routed content. */
export function AppShell() {
  const { user } = appRoute.useRouteContext();

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <aside className="bg-base-200 border-base-content/10 flex shrink-0 flex-row items-center gap-2 border-b p-2 md:w-60 md:flex-col md:items-stretch md:border-r md:border-b-0 md:p-4">
        <span className="font-serif text-xl font-semibold md:mb-4 md:px-2">Tangerine</span>
        <nav className="flex grow flex-row gap-1 md:flex-col" aria-label="Main">
          {NAV_ITEMS.map((item) => (
            <SidebarLink key={item.to} item={item} />
          ))}
        </nav>
        <CurrentUser user={user} />
      </aside>
      <main className="min-w-0 grow p-4 md:p-8">
        <Outlet />
      </main>
    </div>
  );
}

function SidebarLink({ item }: { item: NavItem }) {
  const Icon = item.icon;
  return (
    <Link
      to={item.to}
      className="text-base-content/70 hover:bg-base-300 hover:text-base-content flex items-center gap-2 rounded-md px-2 py-1.5 text-sm"
      activeProps={{ className: "bg-base-300 text-base-content font-medium" }}
      data-test={`sidebar-${item.to.slice(1)}`}
    >
      <Icon className="size-4" aria-hidden />
      <span className="hidden sm:inline">{item.label}</span>
    </Link>
  );
}

function CurrentUser({ user }: { user: SessionUser }) {
  const { signOut } = useAuthActions();
  const login = user.githubUsername ?? user.email;

  return (
    <div className="flex items-center gap-2 md:border-base-content/10 md:border-t md:pt-4">
      <Avatar className="size-8">
        <AvatarImage src={user.image ?? undefined} alt="" />
        <AvatarFallback>{initials(user.name)}</AvatarFallback>
      </Avatar>
      <div className="hidden min-w-0 grow flex-col md:flex">
        <span className="truncate text-sm font-medium">{user.name}</span>
        <span className="text-base-content/60 truncate text-xs">{login}</span>
      </div>
      <Button
        variant="ghost"
        size="icon"
        onClick={() => signOut.mutate()}
        disabled={signOut.isPending}
        aria-label="Sign out"
        data-test="sign-out"
      >
        <LogOut />
      </Button>
    </div>
  );
}

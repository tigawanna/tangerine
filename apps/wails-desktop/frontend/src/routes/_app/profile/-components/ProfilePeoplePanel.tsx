import { DataPager } from "@/components/data-pager";
import { SearchPending } from "@/components/search-pending";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  GithubPageSize,
  githubPeopleQueryOptions,
  type GithubUserSummary,
  type PeopleRelation,
} from "@/data-access-layer/github/profile";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowUpRight } from "lucide-react";
import { useState } from "react";

const PeopleGridClass = "grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3";

/**
 * Followers/Following tab: the viewer's own lists (login omitted) or another
 * user's, one GitHub page at a time. The filter only searches the loaded page,
 * because GitHub's REST lists have no search parameter (the web version has
 * the same caveat). Each card opens that person's profile hub.
 */
export function ProfilePeoplePanel({
  login,
  relation,
}: {
  login?: string;
  relation: PeopleRelation;
}) {
  const [page, setPage] = useState(0);
  const [filter, setFilter] = useState("");
  const query = useQuery(githubPeopleQueryOptions(relation, login, page));
  const people = query.data?.items ?? [];
  const needle = filter.trim().toLowerCase();
  const visible = needle
    ? people.filter((person) => person.login.toLowerCase().includes(needle))
    : people;

  return (
    <div className="flex flex-col gap-4" data-test={`profile-people-${relation}`}>
      <div className="relative max-w-xs">
        <Input
          type="search"
          value={filter}
          onChange={(event) => setFilter(event.target.value)}
          placeholder="Filter this page by login…"
          className="pr-9"
          data-test="profile-people-filter"
        />
        {/* Page changes keep the old cards visible: spinner while the next page lands. */}
        <SearchPending
          active={query.isFetching}
          className="absolute top-1/2 right-3 -translate-y-1/2"
        />
      </div>

      {query.isPending ? (
        <div className={PeopleGridClass} data-test="profile-people-loading">
          {[0, 1, 2, 3, 4, 5].map((cell) => (
            <div
              key={cell}
              className="border-base-300 flex items-center gap-3 rounded-xl border p-3"
              aria-hidden
            >
              <Skeleton className="size-12 shrink-0 rounded-full" />
              <div className="flex flex-1 flex-col gap-2">
                <Skeleton className="h-4 w-1/2" />
                <Skeleton className="h-3 w-1/3" />
              </div>
            </div>
          ))}
        </div>
      ) : query.error ? (
        <div className="border-base-300 flex flex-col items-start gap-3 rounded-xl border border-dashed p-6">
          <p className="text-sm text-error" data-test="profile-people-error">
            Could not load {relation}: {String(query.error)}
          </p>
          <Button type="button" variant="outline" size="sm" onClick={() => void query.refetch()}>
            Retry
          </Button>
        </div>
      ) : people.length === 0 ? (
        <p className="border-base-300 text-base-content/70 rounded-xl border border-dashed p-8 text-sm">
          {relation === "followers" ? "No followers yet." : "Not following anyone yet."}
        </p>
      ) : visible.length === 0 ? (
        <p className="border-base-300 text-base-content/70 rounded-xl border border-dashed p-8 text-sm">
          No one on this page matches “{filter.trim()}”. Clear the filter or load another page.
        </p>
      ) : (
        <ul className={PeopleGridClass} data-test="profile-people-list">
          {visible.map((person) => (
            <li key={person.id}>
              <PersonCard person={person} />
            </li>
          ))}
        </ul>
      )}

      {query.data && (people.length > 0 || page > 0) ? (
        <DataPager
          page={page}
          pageSize={GithubPageSize}
          hasNext={query.data.hasNext}
          onPageChange={setPage}
          label={relation}
          testId={`profile-pager-${relation}`}
        />
      ) : null}
    </div>
  );
}

/** One follower/following entry: avatar, login, account type, opens the profile hub. */
function PersonCard({ person }: { person: GithubUserSummary }) {
  return (
    <Link
      to="/profile/$login"
      params={{ login: person.login }}
      className="border-base-300 bg-base-200 hover:bg-primary/20 flex items-center gap-3 rounded-xl border p-3 transition-colors"
      data-test={`person-card-${person.login}`}
    >
      <img
        src={person.avatar_url}
        alt=""
        loading="lazy"
        className="border-base-300 size-12 shrink-0 rounded-full border object-cover"
      />
      <div className="min-w-0 flex-1">
        <p className="truncate font-medium">{person.login}</p>
        <p className="text-base-content/50 truncate text-xs">{person.type}</p>
      </div>
      <ArrowUpRight className="text-base-content/40 size-4 shrink-0" aria-hidden />
    </Link>
  );
}

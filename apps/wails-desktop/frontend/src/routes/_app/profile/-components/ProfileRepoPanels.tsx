import { DataPager } from "@/components/data-pager";
import {
  GithubPageSize,
  githubRepoToListed,
  githubUserRepoQueryOptions,
  type UserRepoRelation,
} from "@/data-access-layer/github/profile";
import {
  RepoPageSize,
  repoListQueryOptions,
  useIngestStatus,
  type RepoRelation,
} from "@/data-access-layer/github/repos";
import { useQuery } from "@tanstack/react-query";
import { Browser } from "@wailsio/runtime";
import { useState } from "react";
import { RepoListBody } from "@/routes/_app/-components/RepoListBody";
import { RepoSelectToggle } from "@/routes/_app/-components/RepoSelectToggle";
import { useRepoSelection } from "@/routes/_app/-components/repo-selection";
import { useRepoListPage } from "@/routes/_app/-components/use-repo-list-page";

/**
 * Repos/Starred tab for the signed-in viewer: the same local-store lists as
 * /repos and /stars, without their page headers, inside the profile hub.
 */
export function ProfileRepoPanel({ relation }: { relation: RepoRelation }) {
  const status = useIngestStatus();
  const total =
    relation === "owner" ? (status.data?.counts.owned ?? 0) : (status.data?.counts.starred ?? 0);
  const [page, setPage] = useRepoListPage(total);
  const repos = useQuery(repoListQueryOptions(relation, page * RepoPageSize));
  const selection = useRepoSelection();

  return (
    <div className="flex flex-col gap-4" data-test={`profile-repos-${relation}`}>
      <div className="flex justify-end">
        <RepoSelectToggle selection={selection} />
      </div>
      <RepoListBody
        selection={selection}
        repos={repos.data ?? []}
        isPending={repos.isPending}
        error={repos.error ? String(repos.error) : null}
        emptyTitle={relation === "owner" ? "No repositories stored" : "Nothing starred yet"}
        emptyDescription={
          relation === "owner"
            ? "Run an ingest to load your repositories."
            : "Run an ingest to load the repositories you starred."
        }
      />
      <DataPager
        page={page}
        pageSize={RepoPageSize}
        total={total}
        onPageChange={setPage}
        label={relation === "owner" ? "repositories" : "starred repositories"}
        testId={`profile-pager-${relation}`}
      />
    </div>
  );
}

/**
 * Repos/Starred tab for another GitHub user: their public repos from the REST
 * API. These are not in the local store, so a card opens GitHub instead of the
 * in-app detail page.
 */
export function ProfileUserRepoPanel({
  login,
  relation,
}: {
  login: string;
  relation: UserRepoRelation;
}) {
  const [page, setPage] = useState(0);
  const query = useQuery(githubUserRepoQueryOptions(relation, login, page));
  const repos = (query.data?.items ?? []).map(githubRepoToListed);

  return (
    <div className="flex flex-col gap-4" data-test={`profile-user-repos-${relation}`}>
      <RepoListBody
        repos={repos}
        isPending={query.isPending}
        error={query.error ? String(query.error) : null}
        emptyTitle={relation === "repos" ? "No public repositories" : "No public stars"}
        emptyDescription={
          relation === "repos"
            ? `@${login} has no public repositories.`
            : `@${login} has not starred any public repositories.`
        }
        onOpenRepo={(repo) => void Browser.OpenURL(repo.htmlUrl)}
      />
      <DataPager
        page={page}
        pageSize={GithubPageSize}
        hasNext={query.data?.hasNext ?? false}
        onPageChange={setPage}
        label={relation === "repos" ? "repositories" : "starred repositories"}
        testId={`profile-pager-${relation}`}
      />
    </div>
  );
}

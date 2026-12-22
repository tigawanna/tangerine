import { DataPager } from "@/components/data-pager";
import {
  RepoPageSize,
  repoListQueryOptions,
  useIngestStatus,
  useRefreshLatest,
  useStartIngest,
} from "@/data-access-layer/github/repos";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { RepoIngestActions } from "./RepoIngestActions";
import { RepoIngestBanner } from "./RepoIngestBanner";
import { RepoListBody } from "./RepoListBody";
import { RepoSelectToggle } from "./RepoSelectToggle";
import { useRepoSelection } from "./repo-selection";
import { RepoSearch } from "./search/RepoSearch";
import { repoDetailTarget } from "./search/repo-detail-target";
import { useRepoListPage } from "./use-repo-list-page";

/**
 * /repos: the viewer's owned repositories from the local store, one page at a
 * time. Owned-only on purpose: /stars has its own component, so neither has
 * to carry the other's variants.
 */
export function RepoList({
  query,
  onQueryChange,
}: {
  query: string;
  onQueryChange: (query: string) => void;
}) {
  const status = useIngestStatus();
  const total = status.data?.counts.owned ?? 0;
  const [page, setPage] = useRepoListPage(total);
  const navigate = useNavigate();
  const repos = useQuery(repoListQueryOptions("owner", page * RepoPageSize));
  const selection = useRepoSelection();

  const ingest = useStartIngest();
  const refresh = useRefreshLatest();
  const busy = ingest.isPending || refresh.isPending || (status.data?.running ?? false);

  return (
    <div className="mx-auto flex w-full max-w-7xl flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-base-content/10 pb-5">
        <div className="flex flex-col gap-1.5">
          <h1 className="font-serif text-3xl tracking-tight">Repositories</h1>
          <p className="max-w-prose text-sm text-base-content/60">
            Your repositories, kept locally with their READMEs and embeddings.
          </p>
        </div>
        <RepoIngestActions
          busy={busy}
          onRefresh={() => refresh.mutate()}
          onIngest={() => ingest.mutate()}
        />
      </header>

      <RepoSearch
        relation="owner"
        query={query}
        onQueryChange={onQueryChange}
        placeholder="Search your repositories by meaning…"
        onSelect={(hit) => void navigate(repoDetailTarget(hit.repo))}
        header={
          <RepoIngestBanner
            status={status.data}
            error={status.error ? String(status.error) : null}
            ingestError={
              refresh.error ? String(refresh.error) : ingest.error ? String(ingest.error) : null
            }
          />
        }
        actions={<RepoSelectToggle selection={selection} />}
      >
        <RepoListBody
          selection={selection}
          repos={repos.data ?? []}
          isPending={repos.isPending}
          error={repos.error ? String(repos.error) : null}
          emptyTitle="Nothing stored yet"
          emptyDescription="Run an ingest to load your repositories."
        />
        {status.data ? (
          <DataPager
            page={page}
            pageSize={RepoPageSize}
            total={total}
            onPageChange={setPage}
            label="repositories"
            testId="repos-pager-owner"
          />
        ) : null}
      </RepoSearch>
    </div>
  );
}

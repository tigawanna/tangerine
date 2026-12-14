import { RepoPageSize } from "@/data-access-layer/github/repos";
import { useEffect, useState } from "react";

/**
 * Current page for a repo list, clamped when a prune or purge shrinks the list
 * under it. The total comes from ingest status, not from the page's own rows.
 */
export function useRepoListPage(total: number) {
  const [page, setPage] = useState(0);

  useEffect(() => {
    if (page > 0 && page * RepoPageSize >= total) {
      setPage(Math.max(0, Math.ceil(total / RepoPageSize) - 1));
    }
  }, [page, total]);

  return [page, setPage] as const;
}

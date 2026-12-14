import { Input } from "@/components/ui/input";
import { type SearchRelation, useSearchRepos } from "@/data-access-layer/github/repos";
import { useNavigate } from "@tanstack/react-router";
import { Search } from "lucide-react";
import { useState } from "react";
import { RelationFilter } from "../../-components/search/RelationFilter";
import { RepoSearchResults } from "../../-components/search/RepoSearchResults";
import { repoDetailTarget } from "../../-components/search/repo-detail-target";
import { useDebouncedValue } from "../../-components/search/use-debounced-value";

/**
 * Search the stored embeddings in plain language: the query is embedded
 * on-device and every stored repo is ranked by cosine similarity.
 */
export function EmbeddingsSearchSection() {
  const [query, setQuery] = useState("");
  const [relation, setRelation] = useState<SearchRelation>("");
  const debouncedQuery = useDebouncedValue(query, 300);
  const results = useSearchRepos(debouncedQuery, relation, 50);
  const navigate = useNavigate();

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2 rounded-lg border border-base-content/10 px-3">
        <Search className="size-4 shrink-0 text-base-content/40" aria-hidden />
        <Input
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Ask for a repo in plain English…"
          aria-label="Search stored embeddings"
          className="h-10 flex-1 border-0 bg-transparent px-0 shadow-none focus-visible:ring-0"
          data-test="embeddings-search-input"
        />
        <RelationFilter value={relation} onChange={setRelation} testId="embeddings-search-filter" />
      </div>
      <RepoSearchResults
        hits={results.data ?? []}
        isPending={results.isPending || results.isFetching}
        error={results.error ? String(results.error) : null}
        query={query}
        onSelect={(hit) => void navigate(repoDetailTarget(hit))}
      />
    </div>
  );
}

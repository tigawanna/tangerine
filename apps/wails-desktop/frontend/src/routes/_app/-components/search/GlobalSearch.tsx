import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { SearchPending } from "@/components/search-pending";
import {
  type SearchRelation,
  type SearchedRepo,
  useSearchRepos,
} from "@/data-access-layer/github/repos";
import { useHotkeys } from "@tanstack/react-hotkeys";
import { useNavigate } from "@tanstack/react-router";
import { Search } from "lucide-react";
import { useEffect, useState, type KeyboardEvent } from "react";
import { RelationFilter } from "./RelationFilter";
import { RepoSearchResults } from "./RepoSearchResults";
import { repoDetailTarget } from "./repo-detail-target";
import { useDebouncedValue } from "./use-debounced-value";

/** Ctrl+K everywhere except macOS, where the shell reports the Cmd glyph. */
function shortcutLabel(): string {
  return /mac/i.test(navigator.platform) ? "⌘K" : "Ctrl K";
}

/**
 * Global semantic search: a top-bar trigger plus Ctrl/Cmd+K, searching every
 * stored repo (owned and starred) by meaning. Selecting a hit opens the repo's
 * detail page.
 */
export function GlobalSearch() {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [relation, setRelation] = useState<SearchRelation>("");
  const [activeIndex, setActiveIndex] = useState(0);
  const debouncedQuery = useDebouncedValue(query, 300);
  const results = useSearchRepos(debouncedQuery, relation);
  const hits = results.data ?? [];
  const navigate = useNavigate();
  // Keep the previous hits on screen while the next query embeds: the spinner
  // is what tells the user those hits are not the latest yet.
  const pending = query.trim() !== "" && (query !== debouncedQuery || results.isFetching);

  useHotkeys([{ hotkey: "Mod+K", callback: () => setOpen(true) }], {
    ignoreDefaultPrevented: true,
  });

  // A new query or filter starts at its best hit.
  useEffect(() => {
    setActiveIndex(0);
  }, [debouncedQuery, relation]);

  function changeOpen(next: boolean) {
    setOpen(next);
    if (!next) {
      setQuery("");
      setRelation("");
      setActiveIndex(0);
    }
  }

  function choose(hit: SearchedRepo) {
    changeOpen(false);
    void navigate(repoDetailTarget(hit.repo));
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setActiveIndex((index) => Math.max(0, Math.min(index + 1, hits.length - 1)));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setActiveIndex((index) => Math.max(0, index - 1));
    } else if (event.key === "Enter") {
      const hit = hits[activeIndex];
      if (hit) choose(hit);
    }
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex h-7 items-center gap-2 rounded-md border border-base-content/10 px-2 text-xs text-base-content/50 transition-colors hover:bg-base-content/5 hover:text-base-content/70"
        aria-label="Search repositories"
        data-test="global-search-trigger"
      >
        <Search className="size-3.5" aria-hidden />
        <span className="hidden md:inline">Search…</span>
        <kbd className="hidden rounded border border-base-content/10 px-1 font-sans text-[10px] md:inline">
          {shortcutLabel()}
        </kbd>
      </button>

      <Dialog open={open} onOpenChange={changeOpen}>
        <DialogContent showCloseButton={false} className="max-w-xl gap-0 overflow-hidden p-0">
          <DialogTitle className="sr-only">Search repositories</DialogTitle>
          <DialogDescription className="sr-only">
            Semantic search across every repository stored on this machine.
          </DialogDescription>
          <div className="flex items-center gap-2 border-b border-base-content/10 px-3">
            <Search className="size-4 shrink-0 text-base-content/40" aria-hidden />
            <Input
              autoFocus
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              onKeyDown={onKeyDown}
              placeholder="Search repositories by meaning…"
              aria-label="Search query"
              className="h-10 flex-1 border-0 bg-transparent px-0 shadow-none focus-visible:ring-0"
              data-test="global-search-input"
            />
            <RelationFilter value={relation} onChange={setRelation} testId="global-search-filter" />
            <SearchPending active={pending} />
          </div>
          <RepoSearchResults
            hits={hits}
            isPending={results.isPending}
            isFetching={results.isFetching}
            error={results.error ? String(results.error) : null}
            query={query}
            activeIndex={activeIndex}
            onActiveIndexChange={setActiveIndex}
            onSelect={choose}
            className="max-h-80 overflow-y-auto py-1"
          />
          <div className="flex items-center gap-3 border-t border-base-content/10 px-3 py-1.5 text-[10px] text-base-content/40">
            <span>↑↓ navigate</span>
            <span>↵ open</span>
            <span>esc close</span>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}

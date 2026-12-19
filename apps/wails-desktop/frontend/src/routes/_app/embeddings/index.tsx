import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { SearchRelation } from "@/data-access-layer/github/repos";
import { createFileRoute } from "@tanstack/react-router";
import { Activity, type ReactNode } from "react";
import { ActivitySection } from "./-components/activity/ActivitySection";
import { ModelCatalogSection } from "./-components/ModelCatalogSection";
import { StoredVectorsSection } from "./-components/StoredVectorsSection";

const EmbeddingsTabs = ["models", "activity", "vectors"] as const;

export type EmbeddingsTab = (typeof EmbeddingsTabs)[number];

/** URL shape of this page: the open sub-tab and the Stored vectors search. */
type EmbeddingsSearch = {
  tab?: EmbeddingsTab;
  /** Search keyword, kept so a repo visit and Back land on the same results. */
  q?: string;
  /** Relation filter for the stored-embeddings search; absent means all. */
  filter?: Exclude<SearchRelation, "">;
};

const TabLabels: Record<EmbeddingsTab, string> = {
  models: "Models",
  activity: "Activity",
  vectors: "Stored vectors",
};

function isEmbeddingsTab(value: unknown): value is EmbeddingsTab {
  return typeof value === "string" && (EmbeddingsTabs as readonly string[]).includes(value);
}

/** "index" was its own tab before it merged into Activity; old links land there. */
function parseTab(value: unknown): EmbeddingsTab | undefined {
  if (value === "index") return "activity";
  return isEmbeddingsTab(value) ? value : undefined;
}

function isSearchFilter(value: unknown): value is Exclude<SearchRelation, ""> {
  return value === "owner" || value === "star";
}

export const Route = createFileRoute("/_app/embeddings/")({
  // The URL owns the tab and the stored-embeddings search: the ingest activity
  // chip can deep-link in, and going to a repo and back restores everything.
  validateSearch: (search: Record<string, unknown>): EmbeddingsSearch => ({
    tab: parseTab(search.tab),
    q: typeof search.q === "string" && search.q.trim() !== "" ? search.q : undefined,
    filter: isSearchFilter(search.filter) ? search.filter : undefined,
  }),
  component: EmbeddingsPage,
});

/** Model choice plus the storage it fills: one page for "what is embedding, and with what". */
function EmbeddingsPage() {
  const { tab, q, filter } = Route.useSearch();
  // Route-scoped navigate: the search reducer is typed to this page, not to
  // the union of every route's search params.
  const navigate = Route.useNavigate();
  const activeTab = tab ?? "models";

  const updateSearch = (next: Partial<EmbeddingsSearch>, replace = false) =>
    void navigate({
      to: "/embeddings",
      search: (previous) => ({ ...previous, ...next }),
      replace,
    });

  const panels: { value: EmbeddingsTab; content: ReactNode }[] = [
    { value: "models", content: <ModelCatalogSection /> },
    { value: "activity", content: <ActivitySection /> },
    {
      value: "vectors",
      content: (
        <StoredVectorsSection
          query={q ?? ""}
          filter={filter ?? ""}
          onQueryChange={(value) => updateSearch({ q: value || undefined }, true)}
          onFilterChange={(value) => updateSearch({ filter: value || undefined }, true)}
        />
      ),
    },
  ];

  return (
    <div className="flex max-w-5xl flex-col gap-6">
      <header className="flex flex-col gap-1">
        <h1 className="font-serif text-2xl">Embeddings</h1>
        <p className="text-sm text-base-content/60">
          Choose the model that turns repositories into vectors, then inspect, search or purge what
          it has stored.
        </p>
      </header>

      <Tabs
        value={activeTab}
        onValueChange={(value) => {
          if (isEmbeddingsTab(value)) updateSearch({ tab: value });
        }}
        className="gap-6"
        data-test="embeddings-tabs"
      >
        <TabsList className="w-full justify-start overflow-x-auto sm:w-fit">
          {EmbeddingsTabs.map((value) => (
            <TabsTrigger key={value} value={value} data-test={`embeddings-tab-${value}`}>
              {TabLabels[value]}
            </TabsTrigger>
          ))}
        </TabsList>

        {/*
          Every panel mounts once and is kept: Activity parks the ones off
          screen, which hides them, defers their updates and unmounts their
          effects (so the queue tab's polling pauses while another tab is open).
        */}
        {panels.map(({ value, content }) => (
          <Activity key={value} mode={activeTab === value ? "visible" : "hidden"}>
            <TabsContent value={value} forceMount>
              {content}
            </TabsContent>
          </Activity>
        ))}
      </Tabs>
    </div>
  );
}

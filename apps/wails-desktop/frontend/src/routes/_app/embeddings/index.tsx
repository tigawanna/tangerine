import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Activity, type ComponentType } from "react";
import { EmbeddingsActivitySection } from "./-components/EmbeddingsActivitySection";
import { EmbeddingsSearchSection } from "./-components/EmbeddingsSearchSection";
import { ModelCatalogSection } from "./-components/ModelCatalogSection";
import { StoredVectorsSection } from "./-components/StoredVectorsSection";

const EmbeddingsTabs = ["models", "vectors", "search", "activity"] as const;

export type EmbeddingsTab = (typeof EmbeddingsTabs)[number];

function isEmbeddingsTab(value: unknown): value is EmbeddingsTab {
  return typeof value === "string" && (EmbeddingsTabs as readonly string[]).includes(value);
}

export const Route = createFileRoute("/_app/embeddings/")({
  // ?tab=... lets the ingest activity chip deep-link into one panel.
  validateSearch: (search: Record<string, unknown>): { tab?: EmbeddingsTab } => ({
    tab: isEmbeddingsTab(search.tab) ? search.tab : undefined,
  }),
  component: EmbeddingsPage,
});

/**
 * Every panel is mounted once and then kept: Activity parks the ones off
 * screen, which hides them, defers their updates and unmounts their effects
 * (so the queue tab's polling pauses while another tab is open).
 */
const Panels = [
  { value: "models", label: "Models", Section: ModelCatalogSection },
  { value: "vectors", label: "Stored vectors", Section: StoredVectorsSection },
  { value: "search", label: "Search", Section: EmbeddingsSearchSection },
  { value: "activity", label: "Activity", Section: EmbeddingsActivitySection },
] satisfies { value: EmbeddingsTab; label: string; Section: ComponentType }[];

/** Model choice plus the storage it fills: one page for "what is embedding, and with what". */
function EmbeddingsPage() {
  const { tab } = Route.useSearch();
  const navigate = useNavigate();
  const activeTab = tab ?? "models";

  return (
    <div className="flex max-w-5xl flex-col gap-6">
      <header className="flex flex-col gap-1">
        <h1 className="font-serif text-2xl">Embeddings</h1>
        <p className="text-sm text-base-content/60">
          Choose the model that turns repositories into vectors, and inspect or purge what it has
          stored.
        </p>
      </header>

      <Tabs
        value={activeTab}
        onValueChange={(value) => {
          if (isEmbeddingsTab(value)) void navigate({ to: "/embeddings", search: { tab: value } });
        }}
        className="gap-4"
        data-test="embeddings-tabs"
      >
        <TabsList className="w-full justify-start overflow-x-auto sm:w-fit">
          {Panels.map((panel) => (
            <TabsTrigger
              key={panel.value}
              value={panel.value}
              data-test={`embeddings-tab-${panel.value}`}
            >
              {panel.label}
            </TabsTrigger>
          ))}
        </TabsList>

        {Panels.map(({ value, Section }) => (
          <Activity key={value} mode={activeTab === value ? "visible" : "hidden"}>
            <TabsContent value={value} forceMount>
              <Section />
            </TabsContent>
          </Activity>
        ))}
      </Tabs>
    </div>
  );
}

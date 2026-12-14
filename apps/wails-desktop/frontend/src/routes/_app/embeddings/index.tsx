import { createFileRoute } from "@tanstack/react-router";
import { ModelCatalogSection } from "./-components/ModelCatalogSection";
import { StoredVectorsSection } from "./-components/StoredVectorsSection";

export const Route = createFileRoute("/_app/embeddings/")({
  component: EmbeddingsPage,
});

/** Model choice plus the storage it fills: one page for "what is embedding, and with what". */
function EmbeddingsPage() {
  return (
    <div className="flex max-w-5xl flex-col gap-8">
      <header className="flex flex-col gap-1">
        <h1 className="font-serif text-2xl">Embeddings</h1>
        <p className="text-sm text-base-content/60">
          Choose the model that turns repositories into vectors, and inspect or purge what it has
          stored.
        </p>
      </header>
      <ModelCatalogSection />
      <StoredVectorsSection />
    </div>
  );
}

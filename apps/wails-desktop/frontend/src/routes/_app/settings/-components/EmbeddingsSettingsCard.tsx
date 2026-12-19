/* Settings → Embeddings: only switches. Whether background embedding runs,
   which model, how hard it may work. Watching the work (queue, coverage, dead
   letters) is on the Embeddings page, linked at the bottom. */
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  useActiveEmbeddingModel,
  useEmbeddingModels,
  useSelectEmbeddingModel,
} from "@/data-access-layer/embeddings/models";
import { useEmbeddingSettings } from "@/data-access-layer/embeddings/settings";
import { Link } from "@tanstack/react-router";
import { EmbeddingSwitch } from "../../embeddings/-components/controls/EmbeddingSwitch";
import { SpeedControls } from "../../embeddings/-components/controls/SpeedControls";
import { SettingsCard } from "./SettingsCard";

export function EmbeddingsSettingsCard() {
  const { active } = useEmbeddingSettings();
  return (
    <SettingsCard
      id="embedding-settings"
      title="Embeddings"
      description="Turns repositories into vectors on this computer so search finds related ideas. Nothing leaves your device."
    >
      <EmbeddingSwitch />
      <div
        className={
          active ? "flex flex-col gap-4" : "pointer-events-none flex flex-col gap-4 opacity-50"
        }
      >
        <ModelPicker />
        <SpeedControls />
      </div>
      <p className="text-xs text-muted-foreground">
        The queue, coverage and dead letters are on the{" "}
        <Link
          to="/embeddings"
          search={{ tab: "activity" }}
          className="underline hover:text-base-content"
        >
          Embeddings page
        </Link>
        .
      </p>
    </SettingsCard>
  );
}

function ModelPicker() {
  const models = useEmbeddingModels();
  const activeModel = useActiveEmbeddingModel();
  const select = useSelectEmbeddingModel();
  const downloaded = (models.data ?? []).filter((model) => model.downloaded);
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-base-content/10 p-3">
      <div className="flex flex-col gap-0.5 text-sm">
        <span>Model</span>
        <span className="text-xs text-muted-foreground">
          EmbeddingGemma 2 models share one text tower, so switching between them keeps the vectors.{" "}
          <Link
            to="/embeddings"
            search={{ tab: "models" }}
            className="underline hover:text-base-content"
          >
            Download or delete models
          </Link>
        </span>
      </div>
      {downloaded.length === 0 ? (
        <Link
          to="/embeddings"
          search={{ tab: "models" }}
          className="text-sm text-primary hover:underline"
          data-test="embedding-settings-get-model"
        >
          Download a model
        </Link>
      ) : (
        <Select
          value={activeModel.data ?? ""}
          onValueChange={(id) => select.mutate(id)}
          disabled={select.isPending}
        >
          <SelectTrigger className="w-60" data-test="embedding-settings-model">
            <SelectValue placeholder="Pick a model" />
          </SelectTrigger>
          <SelectContent>
            {downloaded.map((model) => (
              <SelectItem key={model.id} value={model.id}>
                {model.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </div>
  );
}

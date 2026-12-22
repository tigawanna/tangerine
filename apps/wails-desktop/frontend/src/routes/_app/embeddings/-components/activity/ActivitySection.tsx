/* Embeddings → Activity: the work, top to bottom. What runs now (searchable
   count with Stop/Pause/Resume/Restart, the queue), how the computer is
   coping, how hard embedding may work, how far the pipeline has got, and the
   jobs that gave up. One tab, so watching the work and tuning it happen in
   one place. */
import {
  embeddingThrottledQueryOptions,
  useEmbeddingSettings,
} from "@/data-access-layer/embeddings/settings";
import { useQuery } from "@tanstack/react-query";
import { EmbeddingSwitch } from "../controls/EmbeddingSwitch";
import { MachineWidgets } from "../controls/MachineWidgets";
import { SpeedControls } from "../controls/SpeedControls";
import { DeadLetters } from "./DeadLetters";
import { IndexControls, IndexCoverage } from "./IndexControls";
import { QueueSection } from "./QueueSection";

export function ActivitySection() {
  const { active } = useEmbeddingSettings();
  const { data: throttled } = useQuery(embeddingThrottledQueryOptions);
  return (
    <div className="flex flex-col gap-6" data-test="embeddings-activity">
      {active ? null : <EmbeddingSwitch />}
      <IndexControls />
      <QueueSection />
      <Block title="This computer">
        <MachineWidgets />
        {/* The status line keeps its slot, so the throttle toggling on and off
            does not shove Speed and everything below it up and down. */}
        <p
          className="min-h-4 truncate text-xs text-warning"
          role="status"
          data-test="embedding-throttled"
        >
          {throttled && active
            ? "The computer is busy, so embedding is resting longer between items until it calms down."
            : null}
        </p>
      </Block>
      <Block title="Speed">
        <SpeedControls disabled={!active} />
      </Block>
      <IndexCoverage />
      <DeadLetters />
    </div>
  );
}

function Block({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-xs font-medium tracking-wide text-base-content/50 uppercase">{title}</h3>
      {children}
    </div>
  );
}

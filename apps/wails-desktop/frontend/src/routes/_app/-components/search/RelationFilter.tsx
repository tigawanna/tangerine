import type { SearchRelation } from "@/data-access-layer/github/repos";
import { cn } from "@/lib/utils";

/** The relation filter shared by every search surface. */
const RelationFilters = [
  { value: "", label: "All" },
  { value: "owner", label: "Mine" },
  { value: "star", label: "Starred" },
] satisfies { value: SearchRelation; label: string }[];

/** All / Mine / Starred toggle for a semantic search. */
export function RelationFilter({
  value,
  onChange,
  testId = "search-filter",
}: {
  value: SearchRelation;
  onChange: (value: SearchRelation) => void;
  testId?: string;
}) {
  return (
    <div className="flex shrink-0 items-center gap-1" role="group" aria-label="Filter">
      {RelationFilters.map((filter) => (
        <button
          key={filter.value || "all"}
          type="button"
          onClick={() => onChange(filter.value)}
          aria-pressed={value === filter.value}
          className={cn(
            "rounded px-1.5 py-0.5 text-[11px] transition-colors",
            value === filter.value
              ? "bg-primary/10 text-primary"
              : "text-base-content/50 hover:bg-base-content/5",
          )}
          data-test={`${testId}-${filter.value || "all"}`}
        >
          {filter.label}
        </button>
      ))}
    </div>
  );
}

import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Check, ListChecks } from "lucide-react";
import type { RepoSelection } from "./repo-selection";

/**
 * The entry/exit control for a repo list's select mode. It lives next to the
 * search box so the mode is discoverable without taking a row of its own; the
 * toolbar below the search only appears once the mode is on.
 */
export function RepoSelectToggle({ selection }: { selection: RepoSelection }) {
  const { editing, toggleEditing } = selection;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          type="button"
          variant={editing ? "secondary" : "ghost"}
          size="icon-sm"
          aria-pressed={editing}
          aria-label={editing ? "Exit select mode" : "Select repositories"}
          onClick={toggleEditing}
          data-test="repo-bulk-edit-toggle"
        >
          {editing ? (
            <Check className="size-4" aria-hidden />
          ) : (
            <ListChecks className="size-4" aria-hidden />
          )}
        </Button>
      </TooltipTrigger>
      <TooltipContent side="bottom">
        {editing ? "Done selecting" : "Select repositories"}
      </TooltipContent>
    </Tooltip>
  );
}

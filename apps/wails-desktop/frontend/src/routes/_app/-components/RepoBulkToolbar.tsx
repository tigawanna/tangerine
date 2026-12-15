import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  useBulkRepoMutation,
  type BulkRepoAction,
  type ListedRepo,
} from "@/data-access-layer/github/repos";
import { Check, Lock, StarOff, Trash2, Unlock } from "lucide-react";
import { useState } from "react";
import { useSelectedRepoKeys, type RepoSelection } from "./repo-selection";

type RepoBulkActionCopy = {
  title: (count: number) => string;
  description: string;
  confirm: string;
  progress: string;
  destructive?: boolean;
};

const bulkActionCopy: Record<BulkRepoAction, RepoBulkActionCopy> = {
  unstar: {
    title: (count) => `Unstar ${count} repositor${count === 1 ? "y" : "ies"}?`,
    description:
      "They leave your GitHub stars. The repositories themselves are not deleted, and the app keeps them until the next full ingest.",
    confirm: "Unstar",
    progress: "Unstarring",
  },
  "make-private": {
    title: (count) => `Make ${count} repositor${count === 1 ? "y" : "ies"} private?`,
    description: "They become hidden from everyone except you and their collaborators.",
    confirm: "Make private",
    progress: "Making private",
  },
  "make-public": {
    title: (count) => `Make ${count} repositor${count === 1 ? "y" : "ies"} public?`,
    description: "They become visible to everyone on GitHub.",
    confirm: "Make public",
    progress: "Making public",
  },
  delete: {
    title: (count) => `Delete ${count} repositor${count === 1 ? "y" : "ies"}?`,
    description:
      "This permanently deletes them on GitHub and removes them from this app. It cannot be undone.",
    confirm: "Delete forever",
    progress: "Deleting",
    destructive: true,
  },
};

/** The selected repos an action can actually touch (ownership/starred/visibility). */
function actionTargets(action: BulkRepoAction, repos: ListedRepo[]): ListedRepo[] {
  if (action === "unstar") return repos.filter((repo) => repo.viewerStarred);
  if (action === "delete") return repos.filter((repo) => repo.viewerOwns);
  if (action === "make-private") return repos.filter((repo) => repo.viewerOwns && !repo.private);
  return repos.filter((repo) => repo.viewerOwns && repo.private);
}

/**
 * Multi-select chrome above a repo grid: enter select mode, select all on the
 * page, then unstar / private / public / delete the selection in one run.
 *
 * Cards subscribe to the selection store themselves (see repo-selection.ts),
 * so this toolbar and the one card that changed are the only components that
 * re-render when a box is checked. Counts are per action because a selection
 * can mix owned and merely starred repos.
 */
export function RepoBulkToolbar({
  selection,
  repos,
}: {
  selection: RepoSelection;
  repos: ListedRepo[];
}) {
  const { store } = selection;
  const selectedKeys = useSelectedRepoKeys(store);
  const selected = new Set(selectedKeys);
  const selectedRepos = repos.filter((repo) => selected.has(repo.fullName));
  const actionableRepos = repos.filter((repo) => repo.viewerOwns || repo.viewerStarred);
  const allSelected =
    actionableRepos.length > 0 && actionableRepos.every((repo) => selected.has(repo.fullName));
  const someSelected = actionableRepos.some((repo) => selected.has(repo.fullName));

  const counts = {
    unstar: actionTargets("unstar", selectedRepos).length,
    "make-private": actionTargets("make-private", selectedRepos).length,
    "make-public": actionTargets("make-public", selectedRepos).length,
    delete: actionTargets("delete", selectedRepos).length,
  };

  const [action, setAction] = useState<BulkRepoAction | null>(null);
  const [targets, setTargets] = useState<ListedRepo[]>([]);
  const [completed, setCompleted] = useState(0);
  const [scopeOpen, setScopeOpen] = useState(false);
  const bulk = useBulkRepoMutation();

  function openAction(next: BulkRepoAction) {
    const nextTargets = actionTargets(next, selectedRepos);
    if (nextTargets.length === 0) return;
    bulk.reset();
    setCompleted(0);
    setTargets(nextTargets);
    setAction(next);
  }

  function closeAction() {
    if (bulk.isPending) return;
    setAction(null);
    bulk.reset();
  }

  function runAction() {
    if (!action) return;
    bulk.mutate(
      {
        action,
        fullNames: targets.map((repo) => repo.fullName),
        onProgress: (done) => setCompleted(done),
      },
      {
        onSuccess: (result) => {
          store.deselect(result.succeeded);
          if (result.needsDeleteRepoScope) {
            setAction(null);
            bulk.reset();
            setScopeOpen(true);
          }
        },
      },
    );
  }

  const copy = action ? bulkActionCopy[action] : null;
  const result = bulk.data;

  return (
    <>
      <div className="flex flex-wrap items-center gap-2" data-test="repo-bulk-toolbar">
        <span className="text-base-content/60 flex items-center gap-2 text-xs">
          <Checkbox
            checked={allSelected ? true : someSelected ? "indeterminate" : false}
            disabled={actionableRepos.length === 0}
            onCheckedChange={(checked) => {
              const fullNames = actionableRepos.map((repo) => repo.fullName);
              if (checked === true) store.select(fullNames);
              else store.deselect(fullNames);
            }}
            data-test="repo-bulk-select-all"
          />
          Select all
        </span>
        <span className="text-base-content/55 text-xs tabular-nums" data-test="repo-bulk-count">
          {selectedRepos.length} selected
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={counts.unstar === 0}
            onClick={() => openAction("unstar")}
            data-test="repo-bulk-unstar"
          >
            <StarOff aria-hidden />
            Unstar ({counts.unstar})
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={counts["make-private"] === 0}
            onClick={() => openAction("make-private")}
            data-test="repo-bulk-private"
          >
            <Lock aria-hidden />
            Private ({counts["make-private"]})
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={counts["make-public"] === 0}
            onClick={() => openAction("make-public")}
            data-test="repo-bulk-public"
          >
            <Unlock aria-hidden />
            Public ({counts["make-public"]})
          </Button>
          <Button
            type="button"
            variant="destructive"
            size="sm"
            disabled={counts.delete === 0}
            onClick={() => openAction("delete")}
            data-test="repo-bulk-delete"
          >
            <Trash2 aria-hidden />
            Delete ({counts.delete})
          </Button>
        </div>
      </div>

      {copy ? (
        <Dialog
          open={action != null}
          onOpenChange={(open) => {
            if (!open) closeAction();
          }}
        >
          <DialogContent className="max-h-[90vh] overflow-auto">
            <DialogHeader>
              <DialogTitle>
                {result
                  ? `${result.succeeded.length} of ${targets.length} finished`
                  : copy.title(targets.length)}
              </DialogTitle>
              <DialogDescription>
                {result
                  ? result.failed.length > 0
                    ? "Some repositories could not be changed:"
                    : "All done."
                  : copy.description}
              </DialogDescription>
            </DialogHeader>

            <ul className="max-h-60 space-y-1 overflow-auto text-sm" data-test="repo-bulk-targets">
              {targets.map((repo) => {
                const failure = result?.failed.find((item) => item.fullName === repo.fullName);
                const succeeded = result?.succeeded.includes(repo.fullName) ?? false;
                return (
                  <li key={repo.fullName} className="flex items-start gap-2">
                    <span className="truncate font-mono">{repo.fullName}</span>
                    {failure ? (
                      <span className="text-error ml-auto shrink-0 text-xs">{failure.message}</span>
                    ) : succeeded ? (
                      <Check className="text-success ml-auto size-4 shrink-0" aria-hidden />
                    ) : null}
                  </li>
                );
              })}
            </ul>

            {bulk.error ? (
              <p className="text-error text-sm" data-test="repo-bulk-error">
                {String(bulk.error)}
              </p>
            ) : null}

            <DialogFooter>
              {result ? (
                <Button type="button" onClick={closeAction}>
                  Close
                </Button>
              ) : (
                <>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={bulk.isPending}
                    onClick={closeAction}
                  >
                    Cancel
                  </Button>
                  <Button
                    type="button"
                    variant={copy.destructive ? "destructive" : "default"}
                    disabled={bulk.isPending}
                    onClick={runAction}
                    data-test="repo-bulk-confirm"
                  >
                    {bulk.isPending
                      ? `${copy.progress} ${completed} of ${targets.length}…`
                      : copy.confirm}
                  </Button>
                </>
              )}
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ) : null}

      <Dialog open={scopeOpen} onOpenChange={setScopeOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete permission needed</DialogTitle>
            <DialogDescription>
              Your GitHub sign-in did not include the <code>delete_repo</code> permission. Sign out
              and back in, and approve delete access when GitHub asks. Nothing after that point was
              deleted.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" onClick={() => setScopeOpen(false)}>
              Got it
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

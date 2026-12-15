import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  useDeleteRepo,
  useSetRepoPrivate,
  useSetRepoStarred,
  type ListedRepo,
} from "@/data-access-layer/github/repos";
import { cn } from "@/lib/utils";
import { Lock, Star, Trash2, Unlock } from "lucide-react";
import { useState } from "react";
import { formatRepoCount } from "./repo-format";

/**
 * Star toggle for a card footer. Go makes the GitHub call and mirrors it in
 * the local store; invalidating the repo queries brings back the new state.
 * Only rendered for repos in the viewer's library (owned or already starred).
 */
export function RepoStarButton({ repo }: { repo: ListedRepo }) {
  const star = useSetRepoStarred();
  const [errorOpen, setErrorOpen] = useState(false);
  const starred = repo.viewerStarred;

  return (
    <>
      <button
        type="button"
        disabled={star.isPending}
        aria-pressed={starred}
        aria-label={starred ? `Unstar ${repo.fullName}` : `Star ${repo.fullName}`}
        className={cn(
          "relative z-20 inline-flex items-center gap-1 rounded-md px-1 py-0.5 transition-colors disabled:opacity-50",
          starred
            ? "text-warning hover:bg-warning/10"
            : "text-base-content/45 hover:bg-base-300/60 hover:text-base-content/70",
        )}
        onClick={() =>
          star.mutate(
            { fullName: repo.fullName, starred: !starred },
            { onError: () => setErrorOpen(true) },
          )
        }
        data-test={starred ? `repo-unstar-${repo.fullName}` : `repo-star-${repo.fullName}`}
      >
        <Star
          className={cn(
            "size-3.5",
            starred && "fill-current",
            star.isPending && "motion-safe:animate-spin",
          )}
          aria-hidden
        />
        <span className="tabular-nums">{formatRepoCount(repo.stars)}</span>
      </button>
      <ActionErrorDialog
        open={errorOpen}
        onOpenChange={setErrorOpen}
        title="Could not update star"
        error={star.error}
      />
    </>
  );
}

/**
 * Visibility toggle for a card: lock when public (make private), unlock when
 * private (make public). It confirms first, because flipping visibility
 * changes who can see the code.
 */
export function RepoPrivacyButton({ repo }: { repo: ListedRepo }) {
  const setPrivate = useSetRepoPrivate();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [errorOpen, setErrorOpen] = useState(false);
  const nextPrivate = !repo.private;

  return (
    <>
      <button
        type="button"
        onClick={() => setConfirmOpen(true)}
        className="bg-base-100/90 text-base-content/70 hover:text-base-content border-base-300 inline-flex size-8 items-center justify-center rounded-lg border backdrop-blur-sm transition-colors"
        aria-label={nextPrivate ? `Make ${repo.fullName} private` : `Make ${repo.fullName} public`}
        title={nextPrivate ? "Make private" : "Make public"}
        data-test={`repo-privacy-${repo.fullName}`}
      >
        {repo.private ? (
          <Unlock className="size-4" aria-hidden />
        ) : (
          <Lock className="size-4" aria-hidden />
        )}
      </button>

      <Dialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{nextPrivate ? "Make private" : "Make public"}?</DialogTitle>
            <DialogDescription>
              <span className="font-mono">{repo.fullName}</span> will{" "}
              {nextPrivate
                ? "be hidden from everyone except you and its collaborators."
                : "become visible to everyone on GitHub."}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={setPrivate.isPending}
              onClick={() => setConfirmOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              disabled={setPrivate.isPending}
              onClick={() =>
                setPrivate.mutate(
                  { fullName: repo.fullName, private: nextPrivate },
                  {
                    onSuccess: () => setConfirmOpen(false),
                    onError: () => {
                      setConfirmOpen(false);
                      setErrorOpen(true);
                    },
                  },
                )
              }
              data-test="repo-privacy-confirm"
            >
              {setPrivate.isPending ? "Saving…" : nextPrivate ? "Make private" : "Make public"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ActionErrorDialog
        open={errorOpen}
        onOpenChange={setErrorOpen}
        title="Could not change visibility"
        error={setPrivate.error}
      />
    </>
  );
}

/**
 * Quick delete for one of the viewer's own repos. A token without delete_repo
 * comes back as needsDeleteRepoScope, so the user is told to sign out and back
 * in instead of seeing a raw 403.
 */
export function RepoDeleteButton({ repo }: { repo: ListedRepo }) {
  const remove = useDeleteRepo();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [scopeOpen, setScopeOpen] = useState(false);
  const [errorOpen, setErrorOpen] = useState(false);

  return (
    <>
      <button
        type="button"
        onClick={() => setConfirmOpen(true)}
        className="bg-base-100/90 text-base-content/70 hover:text-error border-base-300 inline-flex size-8 items-center justify-center rounded-lg border backdrop-blur-sm transition-colors"
        aria-label={`Delete ${repo.fullName}`}
        title="Delete repository"
        data-test={`repo-delete-${repo.fullName}`}
      >
        <Trash2 className="size-4" aria-hidden />
      </button>

      <Dialog
        open={confirmOpen}
        onOpenChange={(open) => {
          if (!remove.isPending) setConfirmOpen(open);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete {repo.fullName}?</DialogTitle>
            <DialogDescription>
              This permanently deletes the repository on GitHub and removes it from this app. It
              cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={remove.isPending}
              onClick={() => setConfirmOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={remove.isPending}
              data-test="repo-delete-confirm"
              onClick={() =>
                remove.mutate(repo.fullName, {
                  onSuccess: (result) => {
                    setConfirmOpen(false);
                    if (result.needsDeleteRepoScope) setScopeOpen(true);
                  },
                  onError: () => {
                    setConfirmOpen(false);
                    setErrorOpen(true);
                  },
                })
              }
            >
              {remove.isPending ? "Deleting…" : "Delete forever"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={scopeOpen} onOpenChange={setScopeOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete permission needed</DialogTitle>
            <DialogDescription>
              Your GitHub sign-in did not include the <code>delete_repo</code> permission. Sign out
              and back in, and approve delete access when GitHub asks.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button type="button" onClick={() => setScopeOpen(false)}>
              Got it
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ActionErrorDialog
        open={errorOpen}
        onOpenChange={setErrorOpen}
        title="Could not delete repository"
        error={remove.error}
      />
    </>
  );
}

/** Shared failure dialog: the Go/Wails error string is the only detail we have. */
function ActionErrorDialog({
  open,
  onOpenChange,
  title,
  error,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  error: Error | null;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{error ? String(error) : "The request failed."}</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

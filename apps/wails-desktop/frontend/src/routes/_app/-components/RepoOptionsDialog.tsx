import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  useDeleteRepo,
  useSetRepoPrivate,
  useSetRepoStarred,
  useUpdateRepo,
  type RepoDetail,
} from "@/data-access-layer/github/repos";
import { Lock, Star, Trash2, Unlock } from "lucide-react";
import { useState } from "react";

/**
 * The repository's one options surface, opened from the "…" button on its
 * detail page: edit description/homepage/topics, star or delete. Actions apply
 * immediately (star/delete), fields apply on Save. Radix unmounts the content
 * when closed, so the form's edits reset every time it reopens.
 */
export function RepoOptionsDialog({
  repo,
  open,
  onOpenChange,
  onDeleted,
}: {
  repo: RepoDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** After a successful delete: the repo is gone, so its tab closes. */
  onDeleted: () => void;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl">
        <OptionsForm repo={repo} onClose={() => onOpenChange(false)} onDeleted={onDeleted} />
      </DialogContent>
    </Dialog>
  );
}

function OptionsForm({
  repo,
  onClose,
  onDeleted,
}: {
  repo: RepoDetail;
  onClose: () => void;
  onDeleted: () => void;
}) {
  const update = useUpdateRepo();
  const star = useSetRepoStarred();
  const privacy = useSetRepoPrivate();
  const remove = useDeleteRepo();
  const [description, setDescription] = useState(repo.description ?? "");
  const [homepage, setHomepage] = useState(repo.homepage ?? "");
  const [topics, setTopics] = useState((repo.topics ?? []).join(", "));
  // One inline confirm at a time: deleting or exposing the repo.
  const [confirmAction, setConfirmAction] = useState<"delete" | "public" | null>(null);
  const [needsScope, setNeedsScope] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const starred = repo.starredAt != null;
  // Editing and deleting need push access; starring works for any repo.
  const canEdit = repo.viewerOwns;
  const parsedTopics = topics
    .split(",")
    .map((topic) => topic.trim())
    .filter(Boolean);
  const dirty =
    description !== (repo.description ?? "") ||
    homepage !== (repo.homepage ?? "") ||
    topics !== (repo.topics ?? []).join(", ");

  function save() {
    setError(null);
    update.mutate(
      { fullName: repo.fullName, description, homepage, topics: parsedTopics },
      { onSuccess: onClose, onError: (cause) => setError(String(cause)) },
    );
  }

  function toggleStar() {
    setError(null);
    star.mutate(
      { fullName: repo.fullName, starred: !starred },
      { onError: (cause) => setError(String(cause)) },
    );
  }

  function deleteRepo() {
    setError(null);
    remove.mutate(repo.fullName, {
      onSuccess: (result) => {
        if (result.needsDeleteRepoScope) {
          setNeedsScope(true);
          setConfirmAction(null);
          return;
        }
        onClose();
        onDeleted();
      },
      onError: (cause) => {
        setError(String(cause));
        setConfirmAction(null);
      },
    });
  }

  /** Immediate for hiding; exposing asks first (see the public confirm below). */
  function setVisibility(isPrivate: boolean) {
    setError(null);
    privacy.mutate(
      { fullName: repo.fullName, private: isPrivate },
      {
        onSuccess: () => setConfirmAction(null),
        onError: (cause) => setError(String(cause)),
      },
    );
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle>Repository options</DialogTitle>
        <DialogDescription className="font-mono">{repo.fullName}</DialogDescription>
      </DialogHeader>

      <div className="flex flex-col gap-3">
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="text-base-content/70 font-medium">Description</span>
          <Textarea
            value={description}
            onChange={(event) => setDescription(event.target.value)}
            maxLength={350}
            rows={3}
            disabled={!canEdit}
            placeholder="What is this repository for?"
            data-test="repo-options-description"
          />
        </label>
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="text-base-content/70 font-medium">Homepage</span>
          <Input
            value={homepage}
            onChange={(event) => setHomepage(event.target.value)}
            maxLength={255}
            disabled={!canEdit}
            placeholder="https://example.com"
            data-test="repo-options-homepage"
          />
        </label>
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="text-base-content/70 font-medium">Topics</span>
          <Input
            value={topics}
            onChange={(event) => setTopics(event.target.value)}
            disabled={!canEdit}
            placeholder="typescript, sqlite, desktop"
            data-test="repo-options-topics"
          />
          {parsedTopics.length > 0 ? (
            <span className="flex flex-wrap gap-1">
              {parsedTopics.map((topic) => (
                <Badge key={topic} variant="outline">
                  {topic}
                </Badge>
              ))}
            </span>
          ) : (
            <span className="text-base-content/45 text-xs">
              Comma-separated; GitHub lowercases them.
            </span>
          )}
        </label>
        {!canEdit ? (
          <p className="text-base-content/50 text-xs">
            Only the repository's owner can edit these fields. You can still star it.
          </p>
        ) : null}
      </div>

      <div className="flex flex-col gap-3 border-t border-base-content/10 pt-3">
        {confirmAction === "delete" ? (
          <div className="border-error/30 bg-error/5 flex flex-col gap-2 rounded-lg border p-3">
            <p className="text-sm">
              Delete <span className="font-mono">{repo.fullName}</span> on GitHub? This cannot be
              undone.
            </p>
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                variant="destructive"
                size="sm"
                disabled={remove.isPending}
                onClick={deleteRepo}
                data-test="repo-options-delete-confirm"
              >
                {remove.isPending ? "Deleting…" : "Delete forever"}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={remove.isPending}
                onClick={() => setConfirmAction(null)}
              >
                Cancel
              </Button>
            </div>
          </div>
        ) : confirmAction === "public" ? (
          <div className="border-warning/40 bg-warning/10 flex flex-col gap-2 rounded-lg border p-3">
            <p className="text-sm">
              Make <span className="font-mono">{repo.fullName}</span> public? Its code becomes
              visible to everyone on GitHub.
            </p>
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                size="sm"
                disabled={privacy.isPending}
                onClick={() => setVisibility(false)}
                data-test="repo-options-privacy-confirm"
              >
                {privacy.isPending ? "Saving…" : "Yes, make public"}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={privacy.isPending}
                onClick={() => setConfirmAction(null)}
              >
                Cancel
              </Button>
            </div>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={star.isPending}
              onClick={toggleStar}
              data-test="repo-options-star"
            >
              <Star
                className={starred ? "size-4 fill-current text-warning" : "size-4"}
                aria-hidden
              />
              {starred ? "Unstar" : "Star"}
            </Button>
            {canEdit ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={privacy.isPending}
                onClick={() => {
                  // Hiding is the safe direction; exposing asks first.
                  if (!repo.private) {
                    setVisibility(true);
                    return;
                  }
                  setConfirmAction("public");
                }}
                data-test="repo-options-privacy"
              >
                {repo.private ? (
                  <Unlock className="size-4" aria-hidden />
                ) : (
                  <Lock className="size-4" aria-hidden />
                )}
                {repo.private ? "Make public" : "Make private"}
              </Button>
            ) : null}
            {canEdit ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="text-error hover:text-error"
                onClick={() => setConfirmAction("delete")}
                data-test="repo-options-delete"
              >
                <Trash2 className="size-4" aria-hidden />
                Delete
              </Button>
            ) : null}
          </div>
        )}

        {needsScope ? (
          <p
            className="border-warning/40 bg-warning/10 text-warning rounded-lg border p-3 text-xs leading-relaxed"
            data-test="repo-options-scope"
          >
            Delete permission needed: your GitHub sign-in did not include <code>delete_repo</code>.
            Sign out and back in, and approve delete access when GitHub asks.
          </p>
        ) : null}
        {error ? (
          <p className="text-error text-xs" data-test="repo-options-error">
            {error}
          </p>
        ) : null}
      </div>

      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose}>
          Close
        </Button>
        <Button
          type="button"
          disabled={!canEdit || !dirty || update.isPending}
          onClick={save}
          data-test="repo-options-save"
        >
          {update.isPending ? "Saving…" : "Save changes"}
        </Button>
      </DialogFooter>
    </>
  );
}

import type { ListedRepo } from "@/data-access-layer/github/repos";
import { cn } from "@/lib/utils";
import { Browser } from "@wailsio/runtime";
import { Check, GitFork, Github, Lock, Star } from "lucide-react";
import { useState, type ReactNode } from "react";
import { RepoDeleteButton, RepoPrivacyButton, RepoStarButton } from "./RepoCardActions";
import { useRepoSelected, type RepoSelectionStore } from "./repo-selection";
import {
  formatRepoCount,
  formatRepoDate,
  formatRepoRelativeDate,
  splitRepoFullName,
} from "./repo-format";
import { repoSocialPreviewUrl } from "./repo-preview";

/**
 * One repository as a card, matching the web dashboard's RepoCard: social
 * preview on top, then name, owner, description, language and a stats footer.
 * The whole card opens the in-app detail page; GitHub stays an explicit
 * action. Wrap it in a grid cell (`<li>`) when it lives in a list.
 */
export function RepoCard({
  repo,
  onOpenDetails,
  selectionStore,
  selectionMode = false,
  testId,
}: {
  repo: ListedRepo;
  onOpenDetails: () => void;
  /** Set by a selectable list: the store this card's checkbox reads and writes. */
  selectionStore?: RepoSelectionStore;
  /** Select mode is on: the card becomes a checkbox target instead of a link. */
  selectionMode?: boolean;
  testId?: string;
}) {
  const { owner, name } = splitRepoFullName(repo.fullName);
  const selecting = selectionMode && selectionStore != null;
  return (
    <article
      className="group border-base-300 bg-base-200 hover:bg-primary/20 isolate relative flex h-full flex-col overflow-hidden rounded-xl border transition-colors duration-200 ease-out"
      data-test={testId ?? "repo-card"}
    >
      {/* One overlay control makes the whole card clickable and focusable;
          the GitHub action below sits on a higher layer to stay clickable.
          In select mode the overlay toggles selection instead. */}
      {selecting ? (
        <RepoSelectLayer store={selectionStore} fullName={repo.fullName} />
      ) : (
        <button
          type="button"
          onClick={onOpenDetails}
          aria-label={`Open ${repo.fullName}`}
          className="focus-visible:ring-primary/60 absolute inset-0 z-10 rounded-xl outline-none focus-visible:ring-2"
          data-test="repo-open"
        />
      )}

      <RepoPreview repo={repo} name={name} selecting={selecting} />

      <div className="flex flex-1 flex-col gap-3 p-4 pt-3">
        <div className="min-w-0 space-y-1.5">
          <div className="flex items-start gap-2">
            <h3 className="group-hover:text-primary min-w-0 flex-1 truncate text-sm font-semibold tracking-tight transition-colors">
              {name}
            </h3>
            {repo.private ? (
              <Lock
                className="text-base-content/40 mt-0.5 size-3.5 shrink-0"
                aria-label="Private"
              />
            ) : null}
            {repo.fork ? <RepoCardBadge>Fork</RepoCardBadge> : null}
            {repo.archived ? <RepoCardBadge>Archived</RepoCardBadge> : null}
          </div>
          {owner ? <p className="text-base-content/45 truncate text-xs">@{owner}</p> : null}
          <p className="text-base-content/70 line-clamp-2 text-sm leading-5">
            {repo.description ?? "No description"}
          </p>
        </div>

        {repo.language ? (
          <p className="text-base-content/55 inline-flex items-center gap-1.5 text-xs">
            <span className="bg-primary/70 size-2 shrink-0 rounded-full" aria-hidden />
            {repo.language}
          </p>
        ) : null}

        <div className="border-base-300/80 text-base-content/45 mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 border-t pt-3 text-xs">
          {repo.viewerOwns || repo.viewerStarred ? (
            <RepoStarButton repo={repo} />
          ) : (
            <span className="inline-flex items-center gap-1">
              <Star className="size-3.5" aria-hidden />
              {formatRepoCount(repo.stars)}
            </span>
          )}
          <span className="inline-flex items-center gap-1" title="Forks">
            <GitFork className="size-3.5" aria-hidden />
            {formatRepoCount(repo.forks)}
          </span>
          {repo.pushedAt ? (
            <span className="ml-auto truncate" title={formatRepoDate(repo.pushedAt)}>
              {formatRepoRelativeDate(repo.pushedAt)}
            </span>
          ) : null}
        </div>
      </div>
    </article>
  );
}

function RepoCardBadge({ children }: { children: ReactNode }) {
  return (
    <span className="bg-base-300 text-base-content/60 shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium tracking-wide uppercase">
      {children}
    </span>
  );
}

/**
 * Select-mode overlay for one card. It subscribes to its own repo key, so
 * checking this box re-renders this layer only — never the rest of the grid.
 */
function RepoSelectLayer({ store, fullName }: { store: RepoSelectionStore; fullName: string }) {
  const selected = useRepoSelected(store, fullName);
  return (
    <>
      <button
        type="button"
        onClick={() => store.toggle(fullName)}
        aria-pressed={selected}
        aria-label={`${selected ? "Deselect" : "Select"} ${fullName}`}
        className={cn(
          "focus-visible:ring-primary/60 absolute inset-0 z-30 rounded-xl ring-inset outline-none transition-shadow focus-visible:ring-2",
          selected ? "ring-primary ring-2" : "hover:ring-base-content/25 hover:ring-1",
        )}
        data-test={`repo-select-${fullName}`}
      />
      <span
        aria-hidden
        className={cn(
          "pointer-events-none absolute top-3 left-3 z-40 inline-flex size-5 items-center justify-center rounded-md border transition-colors",
          selected
            ? "border-primary bg-primary text-primary-foreground"
            : "border-base-300 bg-base-100/90 text-transparent",
        )}
      >
        <Check className="size-3.5" />
      </span>
    </>
  );
}

/**
 * The 2:1 social preview, lazily loaded and faded to a plain tile when it
 * cannot load. Private repos are skipped up front: GitHub serves no public
 * preview for them, so requesting one would only waste a request.
 */
function RepoPreview({
  repo,
  name,
  selecting,
}: {
  repo: ListedRepo;
  name: string;
  selecting: boolean;
}) {
  const [imageFailed, setImageFailed] = useState(false);
  const showImage = !repo.private && !imageFailed;

  return (
    <div className="bg-base-300 relative aspect-2/1 w-full overflow-hidden">
      {showImage ? (
        <img
          src={repoSocialPreviewUrl(repo.fullName)}
          alt=""
          loading="lazy"
          decoding="async"
          className="size-full object-cover transition-transform duration-300 ease-out group-hover:scale-[1.03]"
          onError={() => setImageFailed(true)}
        />
      ) : (
        <div className="text-base-content/35 flex size-full items-center justify-center p-6 text-center">
          <span className="font-serif text-lg leading-tight">{name}</span>
        </div>
      )}
      <div className="absolute top-3 right-3 z-20 flex gap-1.5 opacity-0 transition-opacity duration-200 group-hover:opacity-100 focus-within:opacity-100">
        {selecting ? null : (
          <>
            <button
              type="button"
              onClick={() => void Browser.OpenURL(repo.htmlUrl)}
              className="bg-base-100/90 text-base-content/70 hover:text-base-content border-base-300 inline-flex size-8 items-center justify-center rounded-lg border backdrop-blur-sm transition-colors"
              aria-label={`Open ${repo.fullName} on GitHub`}
              title="Open on GitHub"
              data-test="repo-open-github"
            >
              <Github className="size-4" aria-hidden />
            </button>
            {repo.viewerOwns ? <RepoPrivacyButton repo={repo} /> : null}
            {repo.viewerOwns ? <RepoDeleteButton repo={repo} /> : null}
          </>
        )}
      </div>
    </div>
  );
}

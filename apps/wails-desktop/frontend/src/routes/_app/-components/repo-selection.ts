import { useEffect, useState, useSyncExternalStore } from "react";

type RepoSelectionListener = () => void;

/**
 * A tiny subscription pair for `useSyncExternalStore`: `subscribe` registers a
 * listener, `getSnapshot` returns the current value. Both must keep a stable
 * identity per channel, or React unsubscribes and resubscribes every render.
 */
type RepoSelectionChannel<Snapshot> = {
  subscribe: (listener: RepoSelectionListener) => () => void;
  getSnapshot: () => Snapshot;
};

/**
 * Selection state for a repo list, kept outside React on purpose.
 *
 * The naive version (a `selected` array in the list, passed down to every card)
 * re-renders all 50 cards on every checkbox click, and each card's props get a
 * new array identity. That is the usual source of scroll jank in selectable
 * lists. Here each card subscribes to its own key only, so toggling a box
 * re-renders that one card plus the toolbar, never the whole grid.
 *
 * Keys are repo full names (stable across pages and refetches).
 */
export function createRepoSelectionStore() {
  const selected = new Set<string>();
  // One listener set per repo, created only when a card subscribes.
  const itemListeners = new Map<string, Set<RepoSelectionListener>>();
  const summaryListeners = new Set<RepoSelectionListener>();
  // Cached channel objects: `useSyncExternalStore` needs stable identities.
  const itemChannels = new Map<string, RepoSelectionChannel<boolean>>();
  // Replaced only when the selection changes, never mutated in place.
  let selectedSnapshot: readonly string[] = [];

  const summaryChannel: RepoSelectionChannel<readonly string[]> = {
    subscribe: (listener) => {
      summaryListeners.add(listener);
      return () => summaryListeners.delete(listener);
    },
    getSnapshot: () => selectedSnapshot,
  };

  function subscribeItem(fullName: string, listener: RepoSelectionListener) {
    let listeners = itemListeners.get(fullName);
    if (!listeners) {
      listeners = new Set();
      itemListeners.set(fullName, listeners);
    }
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
      if (listeners.size === 0) itemListeners.delete(fullName);
    };
  }

  /** The subscription pair for one card, cached so its identity never changes. */
  function itemChannel(fullName: string) {
    let channel = itemChannels.get(fullName);
    if (!channel) {
      channel = {
        subscribe: (listener) => subscribeItem(fullName, listener),
        getSnapshot: () => selected.has(fullName),
      };
      itemChannels.set(fullName, channel);
    }
    return channel;
  }

  /** Publish one new snapshot, then wake each affected subscriber exactly once. */
  function commit(changed: readonly string[]) {
    selectedSnapshot = [...selected];
    for (const fullName of changed) {
      const listeners = itemListeners.get(fullName);
      if (!listeners) continue;
      for (const listener of [...listeners]) listener();
    }
    for (const listener of [...summaryListeners]) listener();
  }

  function toggle(fullName: string) {
    if (selected.has(fullName)) selected.delete(fullName);
    else selected.add(fullName);
    commit([fullName]);
  }

  function select(fullNames: readonly string[]) {
    const changed = fullNames.filter((fullName) => !selected.has(fullName));
    if (changed.length === 0) return;
    for (const fullName of changed) selected.add(fullName);
    commit(changed);
  }

  function deselect(fullNames: readonly string[]) {
    const changed = fullNames.filter((fullName) => selected.delete(fullName));
    if (changed.length === 0) return;
    commit(changed);
  }

  function clear() {
    if (selected.size === 0) return;
    const changed = [...selected];
    selected.clear();
    commit(changed);
  }

  /**
   * Drop keys that are no longer on screen, so a page change or a delete never
   * leaves an invisible item selected when the user hits a bulk action.
   */
  function retain(fullNames: Iterable<string>) {
    const keep = new Set(fullNames);
    const removed = [...selected].filter((fullName) => !keep.has(fullName));
    if (removed.length === 0) return;
    for (const fullName of removed) selected.delete(fullName);
    commit(removed);
  }

  return {
    itemChannel,
    summaryChannel,
    toggle,
    select,
    deselect,
    clear,
    retain,
    /** Current keys, for reading inside an action handler (not during render). */
    selectedKeys: () => selectedSnapshot,
  };
}

export type RepoSelectionStore = ReturnType<typeof createRepoSelectionStore>;

/** Multi-select mode plus its store, owned by one repo list. */
export function useRepoSelection() {
  const [store] = useState(createRepoSelectionStore);
  const [editing, setEditing] = useState(false);

  /** Enter/leave select mode; leaving clears the selection. */
  function toggleEditing() {
    if (editing) store.clear();
    setEditing(!editing);
  }

  // Escape leaves select mode. Dialogs handle Escape first (Radix marks the
  // event prevented), so Escape closes a bulk confirmation instead of the
  // mode underneath it.
  useEffect(() => {
    if (!editing) return;
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      if (document.querySelector('[data-slot="dialog-content"]')) return;
      setEditing(false);
      store.clear();
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [editing, store]);

  return { store, editing, toggleEditing };
}

export type RepoSelection = ReturnType<typeof useRepoSelection>;

/** Whether one card is selected. Only this card re-renders when it flips. */
export function useRepoSelected(store: RepoSelectionStore, fullName: string) {
  const channel = store.itemChannel(fullName);
  return useSyncExternalStore(channel.subscribe, channel.getSnapshot);
}

/** The selected keys for the toolbar: re-renders only when the set changes. */
export function useSelectedRepoKeys(store: RepoSelectionStore) {
  const channel = store.summaryChannel;
  return useSyncExternalStore(channel.subscribe, channel.getSnapshot);
}

import { describe, expect, it, vi } from "vite-plus/test";
import { createRepoSelectionStore } from "./repo-selection";

describe("repo selection store", () => {
  it("notifies only the toggled repo, plus the summary", () => {
    const store = createRepoSelectionStore();
    const alphaListener = vi.fn();
    const betaListener = vi.fn();
    const summaryListener = vi.fn();
    const alpha = store.itemChannel("acme/alpha");
    const beta = store.itemChannel("acme/beta");
    alpha.subscribe(alphaListener);
    beta.subscribe(betaListener);
    store.summaryChannel.subscribe(summaryListener);

    store.toggle("acme/alpha");

    expect(alphaListener).toHaveBeenCalledTimes(1);
    expect(betaListener).not.toHaveBeenCalled();
    expect(summaryListener).toHaveBeenCalledTimes(1);
    expect(alpha.getSnapshot()).toBe(true);
    expect(beta.getSnapshot()).toBe(false);
    expect(store.summaryChannel.getSnapshot()).toEqual(["acme/alpha"]);
  });

  it("keeps channel identities and snapshots stable until something changes", () => {
    const store = createRepoSelectionStore();
    const channel = store.itemChannel("acme/alpha");

    expect(store.itemChannel("acme/alpha")).toBe(channel);
    expect(store.summaryChannel.getSnapshot()).toBe(store.summaryChannel.getSnapshot());

    store.toggle("acme/alpha");
    const snapshot = store.summaryChannel.getSnapshot();
    expect(store.summaryChannel.getSnapshot()).toBe(snapshot);
    expect(channel.getSnapshot()).toBe(true);
  });

  it("selects and deselects many keys with one notification each", () => {
    const store = createRepoSelectionStore();
    const listeners = ["a/1", "a/2", "a/3"].map((fullName) => {
      const listener = vi.fn();
      store.itemChannel(fullName).subscribe(listener);
      return listener;
    });

    store.select(["a/1", "a/2", "a/3"]);
    for (const listener of listeners) expect(listener).toHaveBeenCalledTimes(1);

    store.select(["a/1", "a/2", "a/3"]);
    for (const listener of listeners) expect(listener).toHaveBeenCalledTimes(1);

    store.deselect(["a/2"]);
    expect(listeners[0]).toHaveBeenCalledTimes(1);
    expect(listeners[1]).toHaveBeenCalledTimes(2);
    expect(store.selectedKeys()).toEqual(["a/1", "a/3"]);
  });

  it("retains only keys still on the page", () => {
    const store = createRepoSelectionStore();
    store.select(["a/1", "a/2", "a/3"]);

    store.retain(["a/2", "a/3", "a/4"]);

    expect(store.selectedKeys()).toEqual(["a/2", "a/3"]);
  });
});

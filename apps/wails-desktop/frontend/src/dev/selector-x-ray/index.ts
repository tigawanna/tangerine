// Dev-only element picker, ported from the Selector X-Ray Chrome extension.
// Ctrl/Cmd+Shift+E picks one element; Ctrl/Cmd+Shift+L starts multi-select
// (Ctrl+Alt+E also switches while picking; Esc copies everything and exits).
//
// `picker.js` is the built IIFE from the chrome-extensions repo - regenerate it
// rather than editing it by hand:
//   pnpm --filter selector-x-ray build
//   cp chrome-extensions/apps/selector-x-ray/dist/picker.js \
//      tangerine/apps/wails-desktop/frontend/src/dev/selector-x-ray/picker.js
import pickerUrl from "./picker.js?url";

type PickerMode = "single" | "multi";

function injectPicker(mode: PickerMode): void {
  // The IIFE reads the mode from a window global before it starts.
  const scope = window as unknown as Record<string, unknown>;
  scope.__selectorXRayMode = mode;
  const script = document.createElement("script");
  script.src = pickerUrl;
  script.onload = () => script.remove();
  document.documentElement.append(script);
}

/** Installs the dev hotkeys; returns an uninstall function. */
export function installSelectorXRay(): () => void {
  const onKeyDown = (event: KeyboardEvent) => {
    const modifier = event.ctrlKey || event.metaKey;
    if (!modifier || !event.shiftKey || event.altKey) return;
    const key = event.key.toLowerCase();
    if (key !== "e" && key !== "l") return;
    event.preventDefault();
    // A picker is already running: same shortcut toggles it off, like the
    // extension's background command handler does.
    const toggle = (window as unknown as Record<string, unknown>).__selectorXRayToggle;
    if (typeof toggle === "function") {
      (toggle as () => void)();
      return;
    }
    injectPicker(key === "l" ? "multi" : "single");
  };
  window.addEventListener("keydown", onKeyDown, true);
  return () => window.removeEventListener("keydown", onKeyDown, true);
}

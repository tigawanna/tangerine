import { contentColor, isDarkColor } from "./color";
import {
  DAISY_THEME,
  FONT_OPTIONS,
  THEME_DEFAULTS,
  type AppearanceState,
  type Theme,
} from "./constants";

const STYLE_ID = "desktop-appearance";

/** The palette on screen: "system" picks light/dark, "custom" picks by its background. */
export function resolveTheme({ state }: { state: AppearanceState }): Theme {
  if (state.mode === "system") return state.systemDark ? "dark" : "light";
  if (state.mode === "custom") {
    return state.background !== null && isDarkColor({ hex: state.background }) ? "dark" : "light";
  }
  return state.mode;
}

/** DaisyUI token overrides for the colours the user has customised (or pitch black's base). */
function colorDeclarations({ state, theme }: { state: AppearanceState; theme: Theme }): string[] {
  const text = state.text ?? THEME_DEFAULTS[theme].text;
  const background =
    state.background ?? (theme === "black" ? THEME_DEFAULTS.black.background : null);
  const lines: string[] = [];
  if (background) {
    const raised = `color-mix(in oklch, ${background} 94%, ${text})`;
    lines.push(`--color-base-100: ${background};`);
    lines.push(`--color-base-200: ${raised};`, `--color-base-300: ${raised};`);
    // shadcn's muted/secondary map to these; the stock themes hard-code their own tint.
    const surface = `color-mix(in oklch, ${background} 90%, ${text})`;
    const subdued = `color-mix(in oklch, ${text} 65%, ${background})`;
    lines.push(`--color-neutral: ${surface};`, `--color-neutral-content: ${subdued};`);
    lines.push(`--color-secondary: ${surface};`, `--color-secondary-content: ${text};`);
  }
  if (state.text) lines.push(`--color-base-content: ${state.text};`);
  if (state.primary) {
    lines.push(`--color-primary: ${state.primary};`);
    lines.push(`--color-primary-content: ${contentColor({ hex: state.primary })};`);
  }
  if (state.accent) {
    lines.push(`--color-accent: ${state.accent};`);
    lines.push(`--color-accent-content: ${contentColor({ hex: state.accent })};`);
  }
  return lines;
}

function styleElement(): HTMLStyleElement {
  const existing = document.getElementById(STYLE_ID);
  if (existing instanceof HTMLStyleElement) return existing;
  const element = document.createElement("style");
  element.id = STYLE_ID;
  document.head.append(element);
  return element;
}

/**
 * Paints the appearance: picks the DaisyUI theme and writes overrides to
 * `<style id="desktop-appearance">`. `:root:root:root` outranks the `[data-theme]` blocks.
 */
export function applyAppearance({ state }: { state: AppearanceState }): void {
  if (typeof document === "undefined") return;
  const theme = resolveTheme({ state });
  const root = document.documentElement;
  // Only data-theme: styles.css strips every border under `.dark`, so that class stays off.
  root.dataset.theme = DAISY_THEME[theme];
  const font = FONT_OPTIONS.find((option) => option.id === state.font) ?? FONT_OPTIONS[0];
  const declarations = [
    `--ui-scale: ${state.uiScale};`,
    `--text-scale: ${state.textScale};`,
    `--font-sans: ${font.stack};`,
    ...colorDeclarations({ state, theme }),
  ];
  styleElement().textContent = `:root:root:root {\n  ${declarations.join("\n  ")}\n}\n`;
}

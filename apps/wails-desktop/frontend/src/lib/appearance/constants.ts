/** A base palette painted on screen, after resolving "system"/"custom". */
export type Theme = "tangerine" | "light" | "dark" | "black";
/** A user-facing choice. "system" follows the OS; "custom" wears a saved theme. */
export type ThemeMode = Theme | "system" | "custom";

/** A saved, named colour preset. */
export interface CustomTheme {
  id: string;
  name: string;
  background: string;
  accent: string;
  primary: string;
  text: string;
}

export type ThemeColors = Pick<CustomTheme, "accent" | "primary" | "background" | "text">;

export type FontId = "grotesk" | "system" | "serif" | "mono";

export interface AppearanceState extends Record<keyof ThemeColors, string | null> {
  mode: ThemeMode;
  activeThemeId: string | null;
  systemDark: boolean;
  /** Body font family. */
  font: FontId;
  /** Scales the whole UI via the root font size. */
  uiScale: number;
  /** Scales Tailwind text sizes only. */
  textScale: number;
}

export const THEME_MODES: readonly ThemeMode[] = [
  "tangerine",
  "light",
  "dark",
  "black",
  "system",
  "custom",
];

export const THEME_LABELS: Record<Theme, string> = {
  tangerine: "Tangerine",
  light: "Light",
  dark: "Dark",
  black: "Pitch black",
};

/** DaisyUI theme (styles.css) each palette paints with. Pitch black is dark with a black base. */
export const DAISY_THEME: Record<Theme, string> = {
  tangerine: "wanna",
  light: "light",
  dark: "dark",
  black: "dark",
};

/** Mirrors the daisyui/theme blocks in styles.css so the colour pickers show real values. */
export const THEME_DEFAULTS: Record<Theme, ThemeColors> = {
  tangerine: { background: "#1d1809", text: "#e1d7be", primary: "#b5a370", accent: "#c37045" },
  light: { background: "#fbfbf9", text: "#1b1d1a", primary: "#267d42", accent: "#ffedd5" },
  dark: { background: "#121613", text: "#e8ede9", primary: "#56bc7d", accent: "#a83634" },
  black: { background: "#000000", text: "#fafafa", primary: "#56bc7d", accent: "#a83634" },
};

export const FONT_OPTIONS: ReadonlyArray<{
  id: FontId;
  label: string;
  hint: string;
  stack: string;
}> = [
  {
    id: "grotesk",
    label: "Space Grotesk",
    hint: "Tangerine's default",
    stack: '"Space Grotesk", system-ui, sans-serif',
  },
  {
    id: "system",
    label: "System",
    hint: "Your OS interface font",
    stack: 'system-ui, -apple-system, "Segoe UI", Roboto, "Noto Sans", sans-serif',
  },
  { id: "serif", label: "Fraunces", hint: "A soft serif", stack: '"Fraunces", Georgia, serif' },
  {
    id: "mono",
    label: "Monospace",
    hint: "Code everywhere",
    stack: 'ui-monospace, "JetBrains Mono", "Cascadia Code", Menlo, monospace',
  },
];
export const DEFAULT_FONT: FontId = "grotesk";

export const SCALE_MIN = 0.8;
export const SCALE_MAX = 1.5;
export const SCALE_STEP = 0.05;
export const DEFAULT_SCALE = 1;

export const STORAGE_KEYS = {
  mode: "tangerine-desktop-appearance-mode",
  activeThemeId: "tangerine-desktop-active-theme",
  font: "tangerine-desktop-font",
  uiScale: "tangerine-desktop-ui-scale",
  textScale: "tangerine-desktop-text-scale",
  accent: "tangerine-desktop-accent",
  primary: "tangerine-desktop-primary",
  background: "tangerine-desktop-background",
  text: "tangerine-desktop-text",
  customThemes: "tangerine-desktop-custom-themes",
} as const;

export const COLOR_KEYS = ["accent", "primary", "background", "text"] as const;
export type ColorKey = (typeof COLOR_KEYS)[number];

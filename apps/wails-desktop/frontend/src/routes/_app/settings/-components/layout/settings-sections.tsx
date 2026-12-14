/* The settings map: categories in the left rail, and the sections each one shows.
   Titles and keywords here only drive the rail and the search box; each section renders its own copy. */
import { Palette, Sparkles, Type, type LucideIcon } from "lucide-react";
import type { ComponentType } from "react";
import { ColorsCard } from "../ColorsCard";
import { EmbeddingsCard } from "../EmbeddingsCard";
import { FontCard } from "../FontCard";
import { ScaleCard } from "../ScaleCard";
import { ThemeModeCard } from "../ThemeModeCard";

export type SettingsCategoryId = "appearance" | "fonts" | "ai";

export type SettingsCategory = {
  id: SettingsCategoryId;
  label: string;
  description: string;
  icon: LucideIcon;
};

export type SettingsSection = {
  /** Anchor id; also accepted as the URL hash (`/settings#size`). */
  id: string;
  category: SettingsCategoryId;
  title: string;
  keywords: string;
  Component: ComponentType;
};

export const SETTINGS_CATEGORIES: SettingsCategory[] = [
  { id: "appearance", label: "Appearance", description: "Theme and colors", icon: Palette },
  { id: "fonts", label: "Fonts", description: "Typeface and size", icon: Type },
  { id: "ai", label: "AI", description: "Local models and runtime", icon: Sparkles },
];

export const SETTINGS_SECTIONS: SettingsSection[] = [
  {
    id: "theme",
    category: "appearance",
    title: "Theme",
    keywords: "dark light system mode tangerine black",
    Component: ThemeModeCard,
  },
  {
    id: "settings-custom-themes",
    category: "appearance",
    title: "Colors",
    keywords: "accent primary background text palette saved custom themes",
    Component: ColorsCard,
  },
  {
    id: "font",
    category: "fonts",
    title: "Font",
    keywords: "typeface family serif mono system",
    Component: FontCard,
  },
  {
    id: "size",
    category: "fonts",
    title: "Size",
    keywords: "scale zoom font text readability",
    Component: ScaleCard,
  },
  {
    id: "embeddings",
    category: "ai",
    title: "Local AI",
    keywords: "ai embeddings embedding litert runtime model download search privacy local offline",
    Component: EmbeddingsCard,
  },
];

/** Category for a URL hash: a category id, or the id of a section inside one. */
export function categoryForHash({ hash }: { hash: string }): SettingsCategoryId {
  const category = SETTINGS_CATEGORIES.find((c) => c.id === hash);
  if (category) return category.id;
  return SETTINGS_SECTIONS.find((s) => s.id === hash)?.category ?? "appearance";
}

/** Sections whose title or keywords contain every word of `query`. */
export function matchSections({ query }: { query: string }) {
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  return SETTINGS_SECTIONS.filter((section) => {
    const haystack = `${section.title} ${section.keywords}`.toLowerCase();
    return words.every((word) => haystack.includes(word));
  });
}

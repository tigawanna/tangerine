/* The settings map: categories in the left rail, and the sections each one shows.
   Titles and keywords here only drive the rail and the search box; each section renders its own copy. */
import { Activity, Brain, Info, Palette, Sparkles, Type, type LucideIcon } from "lucide-react";
import type { ComponentType } from "react";
import { AboutAppCard } from "../about/AboutAppCard";
import { VersionCard } from "../about/VersionCard";
import { ColorsCard } from "../ColorsCard";
import { EmbeddingsCard } from "../EmbeddingsCard";
import { EmbeddingsSettingsCard } from "../EmbeddingsSettingsCard";
import { FontCard } from "../FontCard";
import { DataCard } from "../performance/DataCard";
import { HistoryCard } from "../performance/HistoryCard";
import { LiveCard } from "../performance/LiveCard";
import { MachineCard } from "../performance/MachineCard";
import { SpikesCard } from "../performance/SpikesCard";
import { ScaleCard } from "../ScaleCard";
import { ThemeModeCard } from "../ThemeModeCard";

export type SettingsCategoryId =
  | "appearance"
  | "fonts"
  | "ai"
  | "embeddings"
  | "performance"
  | "about";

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
  {
    id: "embeddings",
    label: "Embeddings",
    description: "Search by meaning: on or off, model, speed",
    icon: Brain,
  },
  {
    id: "performance",
    label: "Performance",
    description: "This app's CPU and memory, spikes and crashes",
    icon: Activity,
  },
  {
    id: "about",
    label: "About",
    description: "What Tangerine is, the version you run, and earlier releases",
    icon: Info,
  },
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
    id: "local-ai",
    category: "ai",
    title: "Local AI",
    keywords: "ai embeddings embedding litert runtime model download search privacy local offline",
    Component: EmbeddingsCard,
  },
  {
    id: "embedding-settings",
    category: "embeddings",
    title: "Embeddings",
    keywords: "embeddings model on off pause disable cool down cores turbo threads cpu throttle",
    Component: EmbeddingsSettingsCard,
  },
  {
    // "performance" is also the category id, so the live card is its anchor.
    id: "performance-live",
    category: "performance",
    title: "Live",
    keywords: "performance cpu memory ram live monitor usage",
    Component: LiveCard,
  },
  {
    id: "performance-machine",
    category: "performance",
    title: "This computer",
    keywords: "cpu memory ram gpu graphics machine system load",
    Component: MachineCard,
  },
  {
    id: "performance-history",
    category: "performance",
    title: "History",
    keywords: "performance cpu memory history median histogram",
    Component: HistoryCard,
  },
  {
    id: "performance-spikes",
    category: "performance",
    title: "Spikes",
    keywords: "performance spikes crash exit slow",
    Component: SpikesCard,
  },
  {
    id: "performance-data",
    category: "performance",
    title: "Performance data",
    keywords: "performance monitor off disable history retention clear telemetry",
    Component: DataCard,
  },
  {
    id: "about-app",
    category: "about",
    title: "What Tangerine is",
    keywords: "about what is tangerine purpose why github search stars",
    Component: AboutAppCard,
  },
  {
    id: "about-version",
    category: "about",
    title: "Version",
    keywords: "version update upgrade release downgrade previous older rollback download",
    Component: VersionCard,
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

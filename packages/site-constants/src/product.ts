/**
 * What Tangerine is, in words for someone who just installed it or landed
 * on the site without knowing. One copy for every app: the desktop's
 * Settings → About reads it, and the web app can too. Plain data only (no
 * icons or React); each app picks an icon per highlight by its `id`.
 */
export type TangerineHighlight = {
  /** Stable key an app maps to its own icon. */
  id: "search" | "stars" | "local" | "dashboard";
  title: string;
  body: string;
};

export const tangerineAbout = {
  name: "Tangerine",
  tagline: "Find the repo you only half remember.",
  summary:
    "Tangerine is a calmer way to browse GitHub. The desktop app pulls in your repositories and the ones you have starred, reads their READMEs, and indexes them on this computer so you can search them in plain language.",
  problem:
    "You know your own repos by name. Starred ones are harder: you saved a project months ago because it did something clever, and now all you remember is roughly what it did. GitHub search needs the right keywords. Tangerine needs only the idea.",
  highlights: [
    {
      id: "search",
      title: "Search in plain language",
      body: "Ask for “best router modding software” and get the repos closest in meaning, even when none of those words are in their names.",
    },
    {
      id: "stars",
      title: "Your stars, findable again",
      body: "Starred repos are fetched with their READMEs and embedded, so the long tail you bookmarked becomes something you can search.",
    },
    {
      id: "local",
      title: "Runs on this computer",
      body: "A small model on your machine turns repos into vectors and keeps them here. Your searches never leave the device.",
    },
    {
      id: "dashboard",
      title: "GitHub without the reload tax",
      body: "Profiles, repositories and stars open in tabs, fast, with your GitHub sign-in kept in the system keychain.",
    },
  ] satisfies TangerineHighlight[],
};

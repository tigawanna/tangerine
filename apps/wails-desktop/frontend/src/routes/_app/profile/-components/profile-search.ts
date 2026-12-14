import { z } from "zod";

/** Sub-tabs of a profile hub, same set as the web dashboard. */
export const ProfileTabOptions = ["repos", "starred", "followers", "following"] as const;
export type ProfileTab = (typeof ProfileTabOptions)[number];

/**
 * Tabs live in the URL (like the web dashboard) so a reload or a shared link
 * keeps the open tab. Optional only: defaults are applied in app code so
 * validateSearch never rewrites the URL.
 */
export const profileSearchSchema = z.object({
  tab: z.enum(ProfileTabOptions).optional(),
});

export type ProfileSearch = z.infer<typeof profileSearchSchema>;

/** The tab to show: the URL's, or Repos. */
export function resolveProfileTab(search: ProfileSearch): ProfileTab {
  return search.tab ?? "repos";
}

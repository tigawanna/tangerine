/**
 * GitHub's social preview image for a repository: the same image the web
 * dashboard gets from GraphQL's `openGraphImageUrl`. The REST API the desktop
 * app ingests from never returns that URL, but the endpoint only needs
 * owner/name; the hash segment is a cache key, so a constant is fine.
 *
 * Private repos have no public preview, so RepoCard skips the request for
 * them (and falls back to a plain tile if a public one fails to load).
 */
export function repoSocialPreviewUrl(fullName: string): string {
  const path = fullName.split("/").map(encodeURIComponent).join("/");
  return `https://opengraph.githubassets.com/1/${path}`;
}

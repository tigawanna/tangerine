/** Small formatters shared by the starred list and the repo detail page. */

const compactNumber = new Intl.NumberFormat(undefined, { notation: "compact" });
const shortDate = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  year: "numeric",
});

/** 12345 becomes "12K"; exact for small counts. */
export function formatRepoCount(value: number): string {
  return compactNumber.format(value);
}

/** RFC 3339 from the store, as a short local date; bad input passes through. */
export function formatRepoDate(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : shortDate.format(date);
}

/**
 * "owner/name" as the two route segments /stars/$owner/$repoName uses.
 * A string without a slash keeps everything as the name.
 */
export function splitRepoFullName(fullName: string): { owner: string; name: string } {
  const slash = fullName.indexOf("/");
  return slash === -1
    ? { owner: "", name: fullName }
    : { owner: fullName.slice(0, slash), name: fullName.slice(slash + 1) };
}

/** Small formatters shared by the repo lists, cards and detail page. */

const compactNumber = new Intl.NumberFormat(undefined, { notation: "compact" });
const shortDate = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  year: "numeric",
});
const relativeTime = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });

/** Biggest unit first: the first one that fits the distance wins. */
const relativeSteps = [
  ["year", 365 * 24 * 60 * 60],
  ["month", 30 * 24 * 60 * 60],
  ["week", 7 * 24 * 60 * 60],
  ["day", 24 * 60 * 60],
  ["hour", 60 * 60],
  ["minute", 60],
] as const;

/** 12345 becomes "12K"; exact for small counts. */
export function formatRepoCount(value: number): string {
  return compactNumber.format(value);
}

/** RFC 3339 from the store, as a short local date; bad input passes through. */
export function formatRepoDate(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : shortDate.format(date);
}

/** RFC 3339 from the store as "3 days ago" (web card style); bad input passes through. */
export function formatRepoRelativeDate(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const seconds = Math.round((date.getTime() - Date.now()) / 1000);
  for (const [unit, size] of relativeSteps) {
    if (Math.abs(seconds) >= size) {
      return relativeTime.format(Math.round(seconds / size), unit);
    }
  }
  return relativeTime.format(seconds, "second");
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

/** Up to two initials for an avatar fallback ("Ada Lovelace" → "AL"). */
export function initials(name: string): string {
  const letters = name
    .split(/\s+/)
    .map((part) => part[0])
    .filter(Boolean)
    .join("");
  return letters.slice(0, 2).toUpperCase() || "?";
}

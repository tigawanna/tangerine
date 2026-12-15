/** Human-readable file size for the model cards. */
export function formatBytes(bytes: number): string {
  if (bytes <= 0) return "unknown size";
  const megabytes = bytes / (1024 * 1024);
  return megabytes >= 1024 ? `${(megabytes / 1024).toFixed(2)} GB` : `${Math.round(megabytes)} MB`;
}

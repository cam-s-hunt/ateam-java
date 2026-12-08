// slug lowercases a title and joins its words with single hyphens.
export function slug(title: string): string {
  return title
    .trim()
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter((word) => word.length > 0)
    .join('-');
}

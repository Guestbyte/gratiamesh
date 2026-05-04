/** Paths that require a logged-in session (see session guard in BaseLayout). */
export const PROTECTED_EXACT_PATHNAMES = [
  "/",
  "/subscriptions",
  "/llms",
  "/agents",
  "/settings",
  "/chat",
  "/knowledge",
  "/datasources",
] as const;

const PROTECTED_EXACT_PATHS = new Set<string>(PROTECTED_EXACT_PATHNAMES);

export function normalizePathname(pathname: string): string {
  const trimmed = pathname.trim();
  const withoutTrailing = trimmed.replace(/\/+$/, "");
  return withoutTrailing === "" ? "/" : withoutTrailing;
}

export function getProtectedExactPathnames(): string[] {
  return [...PROTECTED_EXACT_PATHNAMES];
}

export function shouldProtectPathname(pathname: string): boolean {
  const p = normalizePathname(pathname);
  if (PROTECTED_EXACT_PATHS.has(p)) {
    return true;
  }
  return p === "/admin" || p.startsWith("/admin/");
}


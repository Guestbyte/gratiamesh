const PROTECTED_EXACT_PATHS = new Set<string>([
  "/",
  "/subscriptions",
  "/llms",
  "/agents",
  "/settings",
]);

export function shouldProtectPathname(pathname: string): boolean {
  if (PROTECTED_EXACT_PATHS.has(pathname)) {
    return true;
  }
  return pathname === "/admin" || pathname.startsWith("/admin/");
}


import { describe, expect, it } from "vitest";

import {
  getProtectedExactPathnames,
  normalizePathname,
  shouldProtectPathname,
} from "./route-guard";

describe("shouldProtectPathname", () => {
  it("protects admin routes", () => {
    expect(shouldProtectPathname("/admin")).toBe(true);
    expect(shouldProtectPathname("/admin/users")).toBe(true);
  });

  it("protects current dashboard pages", () => {
    expect(shouldProtectPathname("/")).toBe(true);
    expect(shouldProtectPathname("/settings")).toBe(true);
    expect(shouldProtectPathname("/subscriptions")).toBe(true);
    expect(shouldProtectPathname("/llms")).toBe(true);
    expect(shouldProtectPathname("/agents")).toBe(true);
    expect(shouldProtectPathname("/chat")).toBe(true);
    expect(shouldProtectPathname("/knowledge")).toBe(true);
    expect(shouldProtectPathname("/datasources")).toBe(true);
  });

  it("normalizes trailing slashes for protection checks", () => {
    expect(shouldProtectPathname("/agents/")).toBe(true);
    expect(shouldProtectPathname("/chat/")).toBe(true);
  });

  it("does not protect public routes", () => {
    expect(shouldProtectPathname("/login")).toBe(false);
    expect(shouldProtectPathname("/favicon.svg")).toBe(false);
    expect(shouldProtectPathname("/api-explorer")).toBe(false);
  });
});

describe("normalizePathname", () => {
  it("maps empty or whitespace-only to root", () => {
    expect(normalizePathname("")).toBe("/");
    expect(normalizePathname("   ")).toBe("/");
  });

  it("strips trailing slashes", () => {
    expect(normalizePathname("/agents///")).toBe("/agents");
    expect(normalizePathname("/chat/")).toBe("/chat");
  });

  it("trims surrounding whitespace", () => {
    expect(normalizePathname("  /knowledge  ")).toBe("/knowledge");
  });
});

describe("getProtectedExactPathnames", () => {
  it("returns a mutable copy of protected paths", () => {
    const paths = getProtectedExactPathnames();
    expect(paths).toContain("/");
    expect(paths).toContain("/settings");
    paths.push("/should-not-leak");
    expect(getProtectedExactPathnames()).not.toContain("/should-not-leak");
  });
});


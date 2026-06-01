import { describe, expect, it } from "vitest";
import { parseUserApiKeyRevealed } from "./user-api-key";

describe("parseUserApiKeyRevealed", () => {
  it("returns api_key from regenerate-style body", () => {
    expect(parseUserApiKeyRevealed({ api_key: "sl_abc" })).toBe("sl_abc");
  });

  it("returns api_key from full user create response shape", () => {
    expect(
      parseUserApiKeyRevealed({
        id: 1,
        username: "u",
        full_name: "U",
        isAdmin: false,
        enabled: true,
        api_key: "sl_xyz",
      })
    ).toBe("sl_xyz");
  });

  it("trims whitespace", () => {
    expect(parseUserApiKeyRevealed({ api_key: "  sl_x  " })).toBe("sl_x");
  });

  it("throws when api_key missing", () => {
    expect(() => parseUserApiKeyRevealed({})).toThrow(/No api_key/);
  });

  it("throws when body not object", () => {
    expect(() => parseUserApiKeyRevealed(null)).toThrow(/Invalid API key response/);
  });
});

import { describe, expect, it, vi } from "vitest";
import { fetchHealth } from "./api";

describe("fetchHealth", () => {
  it("returns status and service when the API responds ok", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        json: () => Promise.resolve({ status: "ok", service: "sofia" }),
      })
    );

    const result = await fetchHealth("");

    expect(result).toEqual({ status: "ok", service: "sofia" });
    expect(fetch).toHaveBeenCalledWith("/api/v1/health");
    vi.unstubAllGlobals();
  });

  it("uses baseUrl in the request URL", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        json: () => Promise.resolve({ status: "ok", service: "test" }),
      })
    );

    await fetchHealth("https://example.com");

    expect(fetch).toHaveBeenCalledWith("https://example.com/api/v1/health");
    vi.unstubAllGlobals();
  });

  it("throws when the response is not ok", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({ ok: false, status: 500 })
    );

    await expect(fetchHealth("")).rejects.toThrow("API error: 500");
    vi.unstubAllGlobals();
  });
});

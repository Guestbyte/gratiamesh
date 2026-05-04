import { describe, expect, it, vi } from "vitest";
import { createLLM, deleteLLM, listLLMs, setLLMEnabled, updateLLM } from "./llms";

describe("llms API client", () => {
  it("listLLMs calls GET /api/v1/llm with credentials", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: () => Promise.resolve([{ id: 1, name: "x" }]),
      })
    );

    await listLLMs();

    expect(fetch).toHaveBeenCalledWith("/api/v1/llm?skip=0&limit=100", {
      credentials: "include",
    });
    vi.unstubAllGlobals();
  });

  it("createLLM POSTs JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 201,
        json: () => Promise.resolve({ id: 1, name: "n" }),
      })
    );

    await createLLM({
      name: "n",
      provider: "openai",
      model_name: "gpt-4o-mini",
    });

    expect(fetch).toHaveBeenCalledWith("/api/v1/llm", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify({
        name: "n",
        provider: "openai",
        model_name: "gpt-4o-mini",
      }),
    });
    vi.unstubAllGlobals();
  });

  it("deleteLLM sends DELETE", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({ ok: true, status: 204 })
    );

    await deleteLLM(5);

    expect(fetch).toHaveBeenCalledWith("/api/v1/llm/5", {
      method: "DELETE",
      credentials: "include",
    });
    vi.unstubAllGlobals();
  });

  it("setLLMEnabled PATCHes enabled", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: () => Promise.resolve({ id: 1, enabled: false }),
      })
    );

    await setLLMEnabled(1, false);

    expect(fetch).toHaveBeenCalledWith("/api/v1/llm/1/enabled", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify({ enabled: false }),
    });
    vi.unstubAllGlobals();
  });

  it("updateLLM PUTs body", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: () => Promise.resolve({ id: 1 }),
      })
    );

    await updateLLM(1, { name: "new" });

    expect(fetch).toHaveBeenCalledWith("/api/v1/llm/1", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify({ name: "new" }),
    });
    vi.unstubAllGlobals();
  });
});

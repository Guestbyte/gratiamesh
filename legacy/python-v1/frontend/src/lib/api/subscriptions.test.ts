import { describe, expect, it, vi } from "vitest";
import {
  createSubscription,
  deleteSubscription,
  getSubscription,
  listSubscriptions,
  updateSubscription,
} from "./subscriptions";

describe("subscriptions API client", () => {
  it("listSubscriptions calls GET with skip and limit", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: () => Promise.resolve([]),
      })
    );

    await listSubscriptions(10, 20);

    expect(fetch).toHaveBeenCalledWith("/api/v1/subscriptions?skip=10&limit=20");
    vi.unstubAllGlobals();
  });

  it("getSubscription calls GET by id", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: () => Promise.resolve({ id: 3 }),
      })
    );

    await getSubscription(3);

    expect(fetch).toHaveBeenCalledWith("/api/v1/subscriptions/3");
    vi.unstubAllGlobals();
  });

  it("createSubscription POSTs JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 201,
        json: () => Promise.resolve({ id: 1, name: "s" }),
      })
    );

    const input = {
      name: "n",
      url: "https://x",
      cron: "0 * * * *",
      user_ids: ["u1"],
      roles: ["admin"],
    };
    await createSubscription(input);

    expect(fetch).toHaveBeenCalledWith("/api/v1/subscriptions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    });
    vi.unstubAllGlobals();
  });

  it("updateSubscription PUTs partial body", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: () => Promise.resolve({ id: 2 }),
      })
    );

    await updateSubscription(2, { name: "renamed" });

    expect(fetch).toHaveBeenCalledWith("/api/v1/subscriptions/2", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: "renamed" }),
    });
    vi.unstubAllGlobals();
  });

  it("deleteSubscription sends DELETE to delete path", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({ ok: true, status: 204 })
    );

    await deleteSubscription(9);

    expect(fetch).toHaveBeenCalledWith("/api/v1/subscriptions/delete/9", {
      method: "DELETE",
    });
    vi.unstubAllGlobals();
  });

  it("throws with string detail when response is not ok", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: false,
        status: 400,
        json: () => Promise.resolve({ detail: "bad cron" }),
      })
    );

    await expect(listSubscriptions()).rejects.toThrow("bad cron");
    vi.unstubAllGlobals();
  });

  it("throws JSON stringified detail when detail is not a string", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: false,
        status: 422,
        json: () => Promise.resolve({ detail: [{ loc: ["body"], msg: "x" }] }),
      })
    );

    await expect(getSubscription(1)).rejects.toThrow(
      JSON.stringify([{ loc: ["body"], msg: "x" }])
    );
    vi.unstubAllGlobals();
  });

  it("uses statusText when json body has no detail", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: false,
        status: 500,
        statusText: "Internal Server Error",
        json: () => Promise.reject(new Error("no json")),
      })
    );

    await expect(deleteSubscription(1)).rejects.toThrow("Internal Server Error");
    vi.unstubAllGlobals();
  });
});

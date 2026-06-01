/**
 * API client for subscription CRUD.
 */

const BASE = "/api/v1";

export interface Subscription {
  id: number;
  name: string;
  url: string;
  cron: string;
  user_ids: string[];
  roles: string[];
  enabled: boolean;
  last_execution: string | null;
  created_at: string;
  updated_at: string;
}

export interface SubscriptionInput {
  name: string;
  url: string;
  cron: string;
  user_ids: string[];
  roles: string[];
  enabled?: boolean;
}

async function handleResponse<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const err = await res.json().catch(() => ({ detail: res.statusText }));
    throw new Error(typeof err.detail === "string" ? err.detail : JSON.stringify(err.detail));
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

export async function listSubscriptions(skip = 0, limit = 100): Promise<Subscription[]> {
  const res = await fetch(`${BASE}/subscriptions?skip=${skip}&limit=${limit}`);
  return handleResponse<Subscription[]>(res);
}

export async function getSubscription(id: number): Promise<Subscription> {
  const res = await fetch(`${BASE}/subscriptions/${id}`);
  return handleResponse<Subscription>(res);
}

export async function createSubscription(data: SubscriptionInput): Promise<Subscription> {
  const res = await fetch(`${BASE}/subscriptions`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  return handleResponse<Subscription>(res);
}

export async function updateSubscription(
  id: number,
  data: Partial<SubscriptionInput>
): Promise<Subscription> {
  const res = await fetch(`${BASE}/subscriptions/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  return handleResponse<Subscription>(res);
}

export async function deleteSubscription(id: number): Promise<void> {
  const res = await fetch(`${BASE}/subscriptions/delete/${id}`, { method: "DELETE" });
  return handleResponse<void>(res);
}

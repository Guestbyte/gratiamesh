/**
 * API client for LLM CRUD (`/api/v1/llm`).
 */

const BASE = "/api/v1";

export interface LLM {
  id: number;
  name: string;
  provider: string;
  model_name: string;
  base_url: string | null;
  api_key: string | null;
  enabled: boolean;
  max_input_tokens: number | null;
  max_output_tokens: number | null;
  temperature: number | null;
  extra: Record<string, unknown> | null;
  created_at: string;
  updated_at: string;
}

export interface LLMCreateInput {
  name: string;
  provider: string;
  model_name: string;
  base_url?: string | null;
  api_key?: string | null;
  enabled?: boolean;
  max_input_tokens?: number | null;
  max_output_tokens?: number | null;
  temperature?: number | null;
  extra?: Record<string, unknown> | null;
}

export type LLMUpdateInput = Partial<LLMCreateInput>;

async function handleResponse<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const err = await res.json().catch(() => ({ detail: res.statusText }));
    throw new Error(typeof err.detail === "string" ? err.detail : JSON.stringify(err.detail));
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

const jsonHeaders = { "Content-Type": "application/json" };

export async function listLLMs(skip = 0, limit = 100): Promise<LLM[]> {
  const res = await fetch(`${BASE}/llm?skip=${skip}&limit=${limit}`, {
    credentials: "include",
  });
  return handleResponse<LLM[]>(res);
}

export async function getLLM(id: number): Promise<LLM> {
  const res = await fetch(`${BASE}/llm/${id}`, { credentials: "include" });
  return handleResponse<LLM>(res);
}

export async function createLLM(data: LLMCreateInput): Promise<LLM> {
  const res = await fetch(`${BASE}/llm`, {
    method: "POST",
    headers: jsonHeaders,
    credentials: "include",
    body: JSON.stringify(data),
  });
  return handleResponse<LLM>(res);
}

export async function updateLLM(id: number, data: LLMUpdateInput): Promise<LLM> {
  const res = await fetch(`${BASE}/llm/${id}`, {
    method: "PUT",
    headers: jsonHeaders,
    credentials: "include",
    body: JSON.stringify(data),
  });
  return handleResponse<LLM>(res);
}

export async function deleteLLM(id: number): Promise<void> {
  const res = await fetch(`${BASE}/llm/${id}`, {
    method: "DELETE",
    credentials: "include",
  });
  return handleResponse<void>(res);
}

export async function setLLMEnabled(id: number, enabled: boolean): Promise<LLM> {
  const res = await fetch(`${BASE}/llm/${id}/enabled`, {
    method: "PATCH",
    headers: jsonHeaders,
    credentials: "include",
    body: JSON.stringify({ enabled }),
  });
  return handleResponse<LLM>(res);
}

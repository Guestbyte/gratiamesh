/**
 * Backend API client.
 * Extracted for unit testing with mocks.
 */

export interface HealthResponse {
  status: string;
  service: string;
}

/**
 * Fetches API health status.
 */
export async function fetchHealth(baseUrl: string = ""): Promise<HealthResponse> {
  const res = await fetch(`${baseUrl}/api/v1/health`);
  if (!res.ok) {
    throw new Error(`API error: ${res.status}`);
  }
  return res.json();
}

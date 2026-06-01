/**
 * Contrato alineado con `backend/schemas/user_api_key.py` (`UserApiKeyRevealed`).
 *
 * Respuestas que incluyen la clave revelada:
 * - `POST /api/v1/users` (crear usuario; el cuerpo también incluye datos de usuario)
 * - `POST /api/v1/users/{id}/regenerate-api-key`
 */
export type UserApiKeyRevealed = {
  api_key: string;
};

/**
 * Extrae `api_key` de un JSON de respuesta; falla si falta o no es string no vacío.
 */
export function parseUserApiKeyRevealed(body: unknown): string {
  if (body == null || typeof body !== "object") {
    throw new Error("Invalid API key response");
  }
  const k = (body as Record<string, unknown>).api_key;
  if (typeof k !== "string" || !k.trim()) {
    throw new Error("No api_key in response");
  }
  return k.trim();
}

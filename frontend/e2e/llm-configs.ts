export const GEMINI_EMBEDDING_LLM = {
  name: "e2e-gemini-embedding",
  provider: "gemini",
  model_name: "gemini-embedding-001",
  api_key: "REDACTED_GEMINI_API_KEY",
  // No api_base for Gemini embedding as per user prompt, assuming direct connection
};

export const OPENROUTER_GEMINI_LLM = {
  name: "e2e-openrouter-gemini",
  provider: "openai", // OpenRouter is OpenAI API compatible
  model_name: "google/gemini-2.5-flash",
  api_base: "https://openrouter.ai/api/v1",
  api_key: "REDACTED_OPENROUTER_API_KEY",
};

## Sofia Light — Tests and missing business rules analysis report

This report details areas in the Sofia Light project where unit test coverage is lacking and possible uncovered business rules were identified, based on review of testing documentation and existing test code (`test_api_subscriptions.py`, `test_api_llm.py`, `test_raw_chat.py`).

### I. Backend — Subscriptions API (`/api/v1/subscriptions`)

**Missing unit tests and uncovered business rules:**

1. **User/role ID validation:**
    * **Description**: `user_ids` and `roles` in the subscription payload (`PAYLOAD`) must be validated against the system to ensure they exist. There are no tests verifying API behavior when invalid or nonexistent user IDs or roles are provided.
    * **Proposed tests**:
        * Create a subscription with `user_ids` that do not exist in the database and verify the API returns `422 Unprocessable Entity` or `404 Not Found`.
        * Create a subscription with nonexistent `roles` and verify the same error type.
    * **Rationale**: Prevents subscriptions linked to nonexistent entities, ensures data integrity, and ensures authorization rules are based on valid data.

2. **Authorization/access permissions:**
    * **Description**: Documentation and existing tests do not cover authorization scenarios. It is essential to verify that only users with the right roles or permissions can perform CRUD (create, read, update, delete) on subscriptions.
    * **Proposed tests**:
        * Attempt to create, update, read, or delete subscriptions as an unauthorized user and verify `401 Unauthorized` or `403 Forbidden`.
        * Verify that a user with the appropriate role has full access.
    * **Rationale**: Critical for application security; prevents unauthorized access and manipulation of sensitive data.

3. **Robust URL validation:**
    * **Description**: While the `cron` expression is validated, there are no detailed tests for the `url` field.
    * **Proposed tests**:
        * Try malformed URLs (e.g. missing `http://` or `https://` scheme, invalid domains, incorrect syntax) and expect `422 Unprocessable Entity`.
        * Consider edge cases such as excessively long URLs or complex special characters.
    * **Rationale**: Ensures webhooks point to valid destinations and helps prevent vulnerabilities or integration errors.

4. **Pagination, filtering, and sorting:**
    * **Description**: The `GET /api/v1/subscriptions` endpoint is only tested for returning an empty list. There is no coverage when multiple subscriptions exist, nor for query parameters for pagination (e.g. `page`, `per_page`), filtering (e.g. by `user_id`, `role`, `enabled` state), or sorting (e.g. by `name`, `created_at`).
    * **Proposed tests**:
        * Create multiple subscriptions and verify pagination works correctly.
        * Apply filters by `user_id` and `role` and verify only relevant subscriptions are returned.
        * Test that subscriptions are sorted correctly by different fields.
    * **Rationale**: Supports UI implementation and management of large subscription volumes.

### II. Backend — LLM API (`/api/v1/llm`)

**Missing unit tests and uncovered business rules:**

1. **LLM update and delete operations:**
    * **Description**: Current tests focus on creation (`POST`) and LLM import. Full tests are missing for `PUT /api/v1/llm/{id}` (update) and `DELETE /api/v1/llm/{id}` (delete).
    * **Proposed tests**:
        * Update various fields of an existing LLM configuration and verify changes are reflected correctly.
        * Attempt to update/delete an LLM with a nonexistent `id` and verify `404 Not Found`.
        * Test behavior when updating an LLM with a `name` that already exists (e.g. `409` conflict).
        * Verify implications of deleting an LLM for agents that may be linked (e.g. `llm_id` nulled on agents, or deletion prevented when dependent agents exist).
    * **Rationale**: Ensures robust full CRUD and referential integrity in the database.

2. **Authorization/access permissions:**
    * **Description**: No tests validate that only authorized users (e.g. administrators) can create, modify, or delete LLM configurations.
    * **Proposed tests**:
        * Simulate manipulation attempts by users without adequate permissions and verify `401 Unauthorized` or `403 Forbidden`.
    * **Rationale**: Essential to protect critical system LLM configuration.

3. **Detailed provider-specific configuration validation:**
    * **Description**: While `api_version` is validated for Azure, other LLM providers may have specific requirements in the `extra` field that are not covered by tests.
    * **Proposed tests**:
        * Identify supported LLM providers and their required/validatable `extra` fields.
        * Add tests that fail when provider-specific fields are missing or invalid.
    * **Rationale**: Ensures LLM configurations are valid for their providers, preventing runtime errors.

4. **LLM model parameter validation:**
    * **Description**: No specific tests were observed for ranges and data types of parameters such as `max_input_tokens`, `max_output_tokens`, and `temperature`.
    * **Proposed tests**:
        * Create/update an LLM with out-of-range values (e.g. negative `temperature` or greater than 1.0, negative `max_input_tokens`) and verify `422 Unprocessable Entity`.
    * **Rationale**: Avoids misconfiguration that could cause unexpected LLM behavior or inefficient resource use.

### III. Backend — Raw chat endpoints (`/raw/v1/chat/completions`)

**Missing unit tests and uncovered business rules:**

1. **Rate limiting enforcement:**
    * **Description**: Frontend documentation mentions `SOFIA_APP_APPLICATION_RATE_LIMIT`. This is a critical business rule that must be verified on the backend. There are no tests simulating exceedance of this limit.
    * **Proposed tests**:
        * Send enough requests to `/raw/v1/chat/completions` in a short period to exceed the configured limit (`SOFIA_APP_APPLICATION_RATE_LIMIT` or similar).
        * Verify the API responds with `429 Too Many Requests`.
    * **Rationale**: Protects the API from abuse and helps ensure stability under heavy load.

2. **Chat body input validation (`messages` array):**
    * **Description**: While model existence and authentication are validated, detailed tests for the structure and content of the `messages` array in `CHAT_BODY` are missing.
    * **Proposed tests**:
        * Send a request with an empty `messages` array and verify `422`.
        * Send messages with invalid roles (e.g. invalid role names) and expect validation errors.
        * Test messages with empty content (`""`) or excessively long content.
    * **Rationale**: Improves API robustness by rejecting malformed requests before calling the external LLM.

3. **External LLM provider error handling:**
    * **Description**: `test_raw_chat.py` tests focus mainly on successful responses from mocked LLMs. Tests are missing for how the API handles different error types from real providers (e.g. network issues, invalid API keys, provider rate limits, malformed responses).
    * **Proposed tests**:
        * Configure `openai.AsyncOpenAI` mocks to simulate different error scenarios (e.g. `openai.AuthenticationError`, `openai.APIConnectionError`, `openai.RateLimitError`).
        * Verify the API maps these to appropriate HTTP status codes and client error messages.
    * **Rationale**: Ensures the frontend receives consistent, manageable feedback when external LLM services fail.

4. **Security headers middleware (`SecurityHeadersMiddleware`):**
    * **Description**: `MIDDLEWARES.md` describes `SecurityHeadersMiddleware`. There are no explicit tests verifying presence and correct values of security headers (`X-Frame-Options`, `X-Content-Type-Options`, `Strict-Transport-Security`, `Referrer-Policy`, `Permissions-Policy`) on `/raw` endpoint responses.
    * **Proposed tests**:
        * Request a `/raw` endpoint (e.g. `/raw/health`) and verify all expected security headers are present with correct values.
    * **Rationale**: Fundamental for web security and protection against common vulnerabilities such as clickjacking, MIME sniffing, etc.

5. **Request ID middleware (`RequestIDMiddleware`):**
    * **Description**: `MIDDLEWARES.md` mentions `RequestIDMiddleware` for correlation. Tests are missing confirming the `X-Request-ID` header is consistently added to all `/raw` responses.
    * **Proposed tests**:
        * Send requests to `/raw` endpoints and verify `X-Request-ID` is present and is a valid identifier.
    * **Rationale**: Improves observability and eases production troubleshooting.

### IV. Frontend testing

**Missing unit tests and uncovered business rules:**

1. **Exhaustive API client coverage (`api.ts`):**
    * **Description**: `frontend/src/lib/api.test.ts` only tests `fetchHealth`. Other functions in `api.ts` (likely calling other backend endpoints for subscriptions, LLMs, etc.) lack unit coverage.
    * **Proposed tests**:
        * For each function in `api.ts` that makes HTTP calls, write tests mocking `fetch` or `axios` to simulate:
            * Successful responses with the expected data shape.
            * HTTP error handling (e.g. 401, 403, 404, 500) and propagation.
            * Handling of malformed response data.
    * **Rationale**: Ensures the frontend–backend communication layer is robust and predictable, reducing UI errors.

### V. General recommendations

1. **Consistent business rules documentation:**
    * **Description**: Maintain and update `backend/docs/TESTING.md` and `frontend/docs/TESTING.md` with a more detailed breakdown of business rules and test coverage. Include explicit valid/invalid inputs and expected error behavior per field and endpoint.
    * **Rationale**: Clarifies expectations for developers, eases onboarding, and simplifies finding coverage gaps.
2. **Code coverage reporting and thresholds:**
    * **Description**: While `pytest --cov` is mentioned, ensure coverage reports are generated regularly and monitored (e.g. in CI/CD pipelines) for backend and frontend. Establish a minimum acceptable coverage threshold.
    * **Rationale**: Provides a quantitative measure of test effectiveness and helps identify under-tested code.
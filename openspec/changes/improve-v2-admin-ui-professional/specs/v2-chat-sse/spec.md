## ADDED Requirements

### Requirement: Chat page supports streaming SSE
The `/chat` page SHALL support streaming responses via SSE. When the user sends a message with streaming enabled (checkbox or default), the UI SHALL call `POST /raw/v1/chat/completions` with `stream: true` and consume the response using `ReadableStream` reader. Chunks SHALL appear progressively in the assistant message bubble with a pulsing cursor (`▌`) while streaming. When streaming ends, the cursor disappears.

#### Scenario: Streaming response
- **WHEN** the user sends a message with streaming enabled
- **THEN** the assistant bubble appears immediately with a pulsing cursor, and text chunks append progressively until `[DONE]`

#### Scenario: Non-streaming fallback
- **WHEN** the user sends a message with streaming disabled
- **THEN** the UI calls the same endpoint with `stream: false`, shows a loading spinner, and renders the full response when it arrives

### Requirement: Chat page has improved UX
The chat page SHALL include: auto-resizing textarea (grows up to 120px), Enter to send (Shift+Enter for newline), message timestamps on hover, and a "Clear chat" button. User messages SHALL be right-aligned with teal background; assistant messages left-aligned with surface background; tool calls SHALL have an amber badge.

#### Scenario: Auto-resize textarea
- **WHEN** the user types multiple lines in the message input
- **THEN** the textarea height increases automatically up to a max of 120px

#### Scenario: Tool call rendering
- **WHEN** a message has `role: "tool"`
- **THEN** it renders with an amber "Tool" badge and a collapsible args block

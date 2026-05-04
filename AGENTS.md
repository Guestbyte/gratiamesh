# Agent Guidelines for Sofia-Light Repository

This document outlines the conventions and commands for agents working within the `gratiamesh` repository. Adhering to these guidelines ensures consistency, maintainability, and efficient collaboration.

## 1. Build, Lint, and Test Commands

### 1.1. General Project Commands (using `make` in `gratiamesh/` directory)

*   **Build Production Docker Image**:
    ```bash
    make docker-build
    ```
*   **Start Development Environment (Docker Compose)**:
    ```bash
    make dev
    ```
*   **Stop Development Services and Remove Volumes**:
    ```bash
    make dev-down
    ```
*   **Stream All Service Logs**:
    ```bash
    make logs
    ```
*   **Show Last 200 Lines of All Service Logs**:
    ```bash
    make logs-tail
    ```
*   **Search for Error Patterns in Recent Logs**:
    ```bash
    make logs-errors
    ```

### 1.2. Backend (Python) Commands (execute from `gratiamesh/`)

*   **Execute All Backend Tests (Pytest)**:
    ```bash
    make test-backend
    ```
    *(Note: This runs `cd backend && pytest` internally)*

*   **Execute a Single Backend Test**:
    ```bash
    cd backend && pytest path/to/your_test.py::test_function_name
    ```

- After any change in the backend directory, always run the tests related to the changed files.

### 1.3. Frontend (Astro/React) Commands (execute from `gratiamesh/`)

*   **Build Frontend for Production**:
    ```bash
    cd frontend && npm run build
    ```
*   **Execute All Frontend Unit Tests (Vitest)**:
    ```bash
    make test-front
    ```
    *(Note: This runs `cd frontend && npm test` internally, which maps to `vitest run`)*

*   **Run Frontend Unit Tests in Watch Mode**:
    ```bash
    cd frontend && npm run test:watch
    ```
*   **Execute All Frontend End-to-End Tests (Playwright)**:
    ```bash
    make test-e2e
    ```
    *(Note: This runs `cd frontend && npm run test:e2e` internally)*

*   **Run Frontend End-to-End Tests with UI**:
    ```bash
    cd frontend && npm run test:e2e:ui
    ```
*   **Install Playwright Browsers**:
    ```bash
    cd frontend && npm run test:e2e:install
    ```

*   **Execute a Single Frontend Unit Test (Vitest)**:
    ```bash
    cd frontend && vitest run src/components/YourComponent.test.ts
    ```
    *(Adjust path and filename as needed)*

*   **Execute a Single Frontend End-to-End Test (Playwright)**:
    ```bash
    cd frontend && playwright test e2e/your-feature.spec.ts
    ```
    *(Adjust path and filename as needed)*

## 2. Code Style Guidelines

### 2.1. Python Backend

*   **Linting**: The project uses **Ruff**. Ensure your code adheres to Ruff's default rules and any project-specific configurations.
*   **Imports**: Imports should be grouped and sorted according to standard Python conventions (e.g., standard library, third-party, then local imports). Ruff will enforce this.
*   **Formatting**: While a specific formatter like Black isn't explicitly configured, strive for consistency. Ruff often integrates with formatting rules.
*   **Naming Conventions**:
    *   **Modules**: `lowercase_with_underscores.py`
    *   **Classes**: `CamelCase`
    *   **Functions/Methods**: `lowercase_with_underscores`
    *   **Variables**: `lowercase_with_underscores`
    *   **Constants**: `UPPERCASE_WITH_UNDERSCORES`
*   **Error Handling**: Use standard Python `try...except` blocks. Catch specific exceptions rather than broad `Exception` where possible.
*   **Types**: Embrace Python type hints for function signatures, variable declarations, and class attributes to improve readability and catch errors early.

### 2.2. Frontend (TypeScript, Astro, React, Tailwind CSS)

*   **Linting**: No explicit ESLint configuration found, but TypeScript compilation will enforce type correctness. Maintain clean and readable code.
*   **Imports**: Use consistent import paths (absolute or relative) throughout the project. Group and sort imports for readability.
*   **Formatting**: Strive for consistent formatting. If not already configured with Prettier or similar, ensure new code matches existing style.
*   **Naming Conventions**:
    *   **Components**: `PascalCase.astro`, `PascalCase.tsx`
    *   **Variables/Functions**: `camelCase`
    *   **Constants**: `UPPER_SNAKE_CASE`
*   **Error Handling**: Use standard JavaScript `try...catch` blocks. For React components, consider implementing [Error Boundaries](https://react.dev/reference/react/Component#catching-rendering-errors-with-an-error-boundary) for robust UI error handling.
*   **Types**: All new and modified code in TypeScript files (`.ts`, `.tsx`) should be strongly typed using interfaces, types, and inline type annotations where appropriate. Avoid `any`.
*   **Tailwind CSS**:
    *   Utilize Tailwind's utility-first classes for styling.
    *   Prioritize responsive design using Tailwind's responsive prefixes (e.g., `md:`, `lg:`).
    *   Avoid custom CSS unless absolutely necessary and ensure it integrates seamlessly with Tailwind.

## 3. Cursor/Copilot Rules

No specific Cursor rules (`.cursor/rules/`, `.cursorrules`) or Copilot instructions (`.github/copilot-instructions.md`) were found in this repository. Agents should follow the general code style guidelines outlined above.
- Always 
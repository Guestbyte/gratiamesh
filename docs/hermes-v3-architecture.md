# Architecture Report: Agent Runtime Integration (Hermes) in GratiaMesh v3

## 1. Overview
This architecture defines the integration of **Hermes** as the executor (worker) runtime within the GratiaMesh v3 ecosystem. The goal is to decouple logical orchestration (Eino/LangGraph) from low-level operational execution (I/O, filesystem, integrations, scripts).

## 2. Components and Responsibilities
- **Go Backend (Eino/LangGraph):** The "brain". Responsible for business logic, graph orchestration, state management, and persistence (DB).
- **Hermes (Worker):** The "arm". Executor runtime for last-mile tasks. Consumes Skills to interact with external systems (SMB, SharePoint, S3, etc.).
- **Bifrost (Gateway):** Universal LLM router. Centralizes authentication, load balancing, and token logging.
- **Kubernetes (Infrastructure):** Task orchestrator. The Go backend launches K8s Jobs where Hermes runs for long-running or resource-intensive tasks.

## 3. Workflow
1. The Go backend receives a trigger (API, cron, event).
2. Eino plans the task.
3. The Go backend creates a K8s Job or invokes the Hermes binary (for short tasks), injecting dynamic configuration and corporate secrets.
4. Hermes processes the task using installed Skills.
5. Hermes reports the result to the Go backend (or centralized observability).

## 4. Component Diagram (ASCII)
  +----------------+           +--------------------------+
  |  Frontend      |           |  Kubernetes (K8s)        |
  |  (Astro)       |           | +----------------------+ |
  +-------+--------+           | | Job: Hermes Worker   | |
          |                    | | +------------------+ | |
  +-------v--------+           | | | Hermes Binary    | | |
  | Backend Go     |<----------+ | +------------------+ | |
  | (Orchestrator) |           | +----------------------+ |
  +-------+--------+           +--------------------------+
          |
  +-------v--------+
  | Bifrost LLM    |
  | Gateway        |
  +----------------+

## 5. Technical Decisions
- Hermes as ephemeral/transient binary: It will never run as a long-lived persistent service, to avoid coupling.
- Injected configuration: Provider state and configuration are injected per task, ensuring dynamic mutability without recompilation.
- Separation of concerns: Ingestion and connection logic lives in Hermes Skills; business logic resides exclusively in Go.

## 6. Open Questions and Risks
- **Startup latency:** Assess the impact of container/binary initialization on very high-concurrency tasks.
- **Log synchronization:** How to unify logs from multiple Hermes Pods into a coherent view for monitoring.
- **Execution security:** Ensure K8s Jobs have only the permissions needed (minimum RBAC) to access repositories or data sources.
- **State coordination:** How to handle data consistency if a K8s Job dies mid-ingestion (checkpointing strategies).
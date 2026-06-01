import { memo } from "react";
import { Handle, Position, type NodeProps, type NodeTypes } from "reactflow";

export type SofiaNodeKind =
  | "core"
  | "database"
  | "datasource"
  | "vector"
  | "agent"
  | "llm"
  | "index"
  | "embedding"
  | "tool"
  | "knowledge";

export type SofiaNodeData = {
  kind: SofiaNodeKind;
  label: string;
  sublabel?: string;
  /** Datasource nodes: show + (mock “add agent”) */
  allowAddAgent?: boolean;
  /** Agent nodes in LLM topology: click opens agent editor */
  agentId?: number;
  /** LLM nodes in agent topology: click opens LLM editor */
  llmId?: number;
};

const KIND_META: Record<
  SofiaNodeKind,
  { badge: string; border: string; glow: string; text: string }
> = {
  core: {
    badge: "Core",
    border: "#1f90a5",
    glow: "rgba(31, 144, 165, 0.2)",
    text: "#0a2e44",
  },
  database: {
    badge: "Database",
    border: "#10b981",
    glow: "rgba(16, 185, 129, 0.18)",
    text: "#065f46",
  },
  datasource: {
    badge: "Datasource",
    border: "#f9a825",
    glow: "rgba(249, 168, 37, 0.2)",
    text: "#92400e",
  },
  vector: {
    badge: "Vector",
    border: "#3b82f6",
    glow: "rgba(59, 130, 246, 0.18)",
    text: "#1e3a8a",
  },
  agent: {
    badge: "Agent",
    border: "#1f90a5",
    glow: "rgba(31, 144, 165, 0.16)",
    text: "#0a2e44",
  },
  llm: {
    badge: "LLM",
    border: "#8b5cf6",
    glow: "rgba(139, 92, 246, 0.18)",
    text: "#4c1d95",
  },
  index: {
    badge: "Index",
    border: "#6366f1",
    glow: "rgba(99, 102, 241, 0.16)",
    text: "#312e81",
  },
  embedding: {
    badge: "Embeddings",
    border: "#14b8a6",
    glow: "rgba(20, 184, 166, 0.18)",
    text: "#115e59",
  },
  tool: {
    badge: "Tool",
    border: "#ea580c",
    glow: "rgba(234, 88, 12, 0.16)",
    text: "#9a3412",
  },
  knowledge: {
    badge: "Knowledge",
    border: "#10b981",
    glow: "rgba(16, 185, 129, 0.14)",
    text: "#065f46",
  },
};

function SofiaCustomNode({ data, selected }: NodeProps<SofiaNodeData>) {
  const m = KIND_META[data.kind];
  const isCore = data.kind === "core";
  const showPlus = data.kind === "datasource" && data.allowAddAgent !== false;
  const agentClickable = typeof data.agentId === "number";
  const llmClickable = typeof data.llmId === "number";
  const nodeClickable = agentClickable || llmClickable;
  const clickTitle = agentClickable ? "Edit agent" : llmClickable ? "Edit LLM" : undefined;

  return (
    <div
      className={
        "sofia-rf-node rounded-xl border-2 px-3 py-2 shadow-lg transition-[box-shadow,transform] duration-150" +
        (nodeClickable ? " cursor-pointer" : "")
      }
      title={clickTitle}
      style={{
        minWidth: isCore ? 200 : 158,
        maxWidth: 220,
        borderColor: m.border,
        background: "linear-gradient(145deg, #ffffff 0%, #f4f7f9 100%)",
        boxShadow: selected
          ? `0 0 0 2px ${m.border}, 0 10px 24px rgba(10, 46, 68, 0.12)`
          : `0 4px 14px rgba(10, 46, 68, 0.08)`,
      }}
    >
      <Handle
        type="target"
        position={Position.Top}
        className="!h-2 !w-2 !opacity-0 !pointer-events-none"
        isConnectable={false}
      />
      <div className="mb-1 flex items-center justify-between gap-2">
        <span
          className="rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wider"
          style={{
            background: m.glow,
            color: m.text,
            border: `1px solid ${m.border}`,
          }}
        >
          {m.badge}
        </span>
        {showPlus ? (
          <button
            type="button"
            className="nodrag nopan flex h-7 w-7 cursor-pointer items-center justify-center rounded-full border border-gm-border bg-gm-ghost text-lg font-light leading-none text-gm-ocean transition-colors hover:border-gm-amber/70 hover:bg-gm-amber/15 hover:text-gm-ocean"
            title="Add agent (demo)"
            aria-label="Add agent (demo)"
            onClick={(e) => {
              e.stopPropagation();
              window.dispatchEvent(
                new CustomEvent("sofia-topology-demo-toast", {
                  detail: {
                    message: `Mock: create agent linked to “${data.label}”`,
                  },
                }),
              );
            }}
          >
            +
          </button>
        ) : null}
      </div>
      <p className="m-0 text-sm font-semibold leading-tight text-gm-ocean">
        {data.label}
      </p>
      {data.sublabel ? (
        <p className="mt-1 mb-0 text-[11px] leading-snug text-gm-steel">
          {data.sublabel}
        </p>
      ) : null}
      <Handle
        type="source"
        position={Position.Bottom}
        className="!h-2 !w-2 !opacity-0 !pointer-events-none"
        isConnectable={false}
      />
    </div>
  );
}

export const SofiaTopologyNode = memo(SofiaCustomNode);

export const defaultSofiaTopologyNodeTypes: NodeTypes = {
  sofia: SofiaTopologyNode,
};

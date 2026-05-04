import { useCallback, useEffect, useMemo, useState } from "react";
import ReactFlow, {
  Background,
  BackgroundVariant,
  Controls,
  MarkerType,
  ReactFlowProvider,
  useEdgesState,
  useNodesState,
  useReactFlow,
  type Edge,
  type Node as FlowNode,
  type NodeMouseHandler,
} from "reactflow";
import "reactflow/dist/style.css";
import "./SofiaLightTopologyDemo.css";
import {
  type SofiaNodeData,
  defaultSofiaTopologyNodeTypes,
} from "./topologyShared";

type TopologyPayload = {
  agent_id: number;
  indicator: string;
  agent_type: string;
  enabled: boolean;
  llm_id: number | null;
  llm_name: string | null;
};

const AGENT_NODE_ID = "agent-topology-center";
const STROKE = "#3b82f6";

function apiBase(): string {
  const b =
    typeof window !== "undefined" && typeof window.__SOFIA_API_BASE__ === "string"
      ? window.__SOFIA_API_BASE__
      : "";
  return b.replace(/\/$/, "");
}

function buildGraph(payload: TopologyPayload): {
  nodes: FlowNode<SofiaNodeData>[];
  edges: Edge[];
} {
  const agentNode: FlowNode<SofiaNodeData> = {
    id: AGENT_NODE_ID,
    type: "sofia",
    position: { x: 12, y: 28 },
    data: {
      kind: "agent",
      label: payload.indicator,
      sublabel: `${payload.agent_type}${payload.enabled ? "" : " · inactive"}`,
    },
  };

  if (payload.llm_id != null) {
    const llmNodeId = `llm-${payload.llm_id}`;
    const hasName = Boolean(payload.llm_name);
    const llmNode: FlowNode<SofiaNodeData> = {
      id: llmNodeId,
      type: "sofia",
      position: { x: 232, y: 28 },
      data: {
        kind: "llm",
        label: hasName ? String(payload.llm_name) : `LLM #${payload.llm_id}`,
        sublabel: hasName ? "Linked LLM" : "Linked (name unavailable)",
        llmId: payload.llm_id,
      },
    };
    const edge: Edge = {
      id: `e-agent-${payload.agent_id}-llm`,
      source: AGENT_NODE_ID,
      target: llmNodeId,
      label: "chat LLM",
      markerEnd: { type: MarkerType.ArrowClosed, color: STROKE },
      style: { stroke: STROKE, strokeWidth: 2 },
    };
    return { nodes: [agentNode, llmNode], edges: [edge] };
  }

  return { nodes: [agentNode], edges: [] };
}

function FitWhenReady({ rev }: { rev: number }) {
  const { fitView } = useReactFlow();
  useEffect(() => {
    if (rev <= 0) return;
    const id = window.requestAnimationFrame(() =>
      fitView({ padding: 0.1, duration: 280 }),
    );
    return () => window.cancelAnimationFrame(id);
  }, [rev, fitView]);
  return null;
}

function AgentLlmTopologyCanvas({
  payload,
  onNodeClick,
}: {
  payload: TopologyPayload;
  onNodeClick: NodeMouseHandler;
}) {
  const { nodes: initialNodes, edges: initialEdges } = useMemo(
    () => buildGraph(payload),
    [payload],
  );
  const [nodes, setNodes, onNodesChange] = useNodesState(initialNodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState(initialEdges);
  const [fitRev, setFitRev] = useState(0);

  useEffect(() => {
    const g = buildGraph(payload);
    setNodes(g.nodes);
    setEdges(g.edges);
    setFitRev((r) => r + 1);
  }, [payload, setNodes, setEdges]);

  const onInit = useCallback(() => {
    setFitRev((r) => r + 1);
  }, []);

  const hasLlm = payload.llm_id != null;

  return (
    <div className="relative w-full">
      <div
        className="w-full overflow-hidden rounded-lg border border-gm-border bg-gm-ghost/40"
        style={{ height: hasLlm ? 152 : 128 }}
      >
        <ReactFlow
          nodes={nodes}
          edges={edges}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          onNodeClick={onNodeClick}
          nodeTypes={defaultSofiaTopologyNodeTypes}
          onInit={onInit}
          fitView
          minZoom={0.4}
          maxZoom={1.35}
          nodesDraggable={false}
          nodesConnectable={false}
          edgesUpdatable={false}
          edgesFocusable={false}
          elementsSelectable={false}
          deleteKeyCode={null}
          multiSelectionKeyCode={null}
          panOnScroll
          defaultEdgeOptions={{
            type: "smoothstep",
            labelStyle: { fill: "#475569", fontSize: 10, fontWeight: 500 },
            labelBgStyle: { fill: "#f4f7f9", fillOpacity: 0.98 },
            labelBgPadding: [4, 4] as [number, number],
          }}
          proOptions={{ hideAttribution: true }}
          className="sofia-topology-canvas"
          style={{ width: "100%", height: "100%", background: "transparent" }}
        >
          <FitWhenReady rev={fitRev} />
          <Background
            variant={BackgroundVariant.Dots}
            gap={18}
            size={1}
            color="#e0e6ed"
          />
          <Controls showInteractive={false} className="!bg-gm-ghost/90 !border-gm-border" />
        </ReactFlow>
      </div>
      <p className="mt-1 mb-0 text-[11px] leading-snug text-gm-steel">
        {hasLlm
          ? "Click the LLM node to open its editor on the LLMs page."
          : "No linked LLM — choose one in Linked LLM below or pass model in the chat request."}
      </p>
    </div>
  );
}

/**
 * Listens for <code>sofia-agent-modal-agent-id</code> (detail.agentId) and loads
 * <code>GET /api/v1/agents/{id}/topology</code>.
 */
export default function AgentLlmTopologyIsland() {
  const [agentId, setAgentId] = useState<number | null>(null);
  const [payload, setPayload] = useState<TopologyPayload | null>(null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    const handler = (ev: Event) => {
      const ce = ev as CustomEvent<{ agentId?: number | null }>;
      const v = ce.detail?.agentId;
      setAgentId(typeof v === "number" && Number.isFinite(v) ? v : null);
    };
    window.addEventListener("sofia-agent-modal-agent-id", handler);
    return () => window.removeEventListener("sofia-agent-modal-agent-id", handler);
  }, []);

  useEffect(() => {
    if (agentId == null) {
      setPayload(null);
      setErr(null);
      setLoading(false);
      return;
    }
    let cancelled = false;
    setPayload(null);
    (async () => {
      setLoading(true);
      setErr(null);
      try {
        const url = `${apiBase()}/api/v1/agents/${agentId}/topology`;
        const res = await fetch(url, { credentials: "include" });
        const body = await res.json().catch(() => ({}));
        if (!res.ok) {
          const d = body?.detail;
          throw new Error(
            typeof d === "string" ? d : JSON.stringify(d ?? res.statusText),
          );
        }
        if (!cancelled) setPayload(body as TopologyPayload);
      } catch (e) {
        if (!cancelled) {
          setPayload(null);
          setErr(e instanceof Error ? e.message : String(e));
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [agentId]);

  const onNodeClick = useCallback<NodeMouseHandler>((_, node) => {
    const lid = node.data?.llmId;
    if (typeof lid === "number") {
      window.location.href = `/llms?edit=${lid}`;
    }
  }, []);

  if (agentId == null) {
    return (
      <p className="m-0 text-sm text-gm-steel">
        Save the agent first, then open <strong className="text-gm-steel">Edit</strong> to see the link to
        its LLM.
      </p>
    );
  }

  if (loading && !payload) {
    return <p className="m-0 text-sm text-gm-steel">Loading topology…</p>;
  }

  if (err) {
    return (
      <p className="m-0 text-sm text-red-600" role="alert">
        {err}
      </p>
    );
  }

  if (!payload) {
    return null;
  }

  return (
    <ReactFlowProvider>
      <AgentLlmTopologyCanvas payload={payload} onNodeClick={onNodeClick} />
    </ReactFlowProvider>
  );
}

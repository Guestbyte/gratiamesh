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
  llm_id: number;
  llm_name: string;
  agents: Array<{
    id: number;
    indicator: string;
    agent_type: string;
    enabled: boolean;
  }>;
};

const LLM_NODE_ID = "llm-topology-center";
const STROKE = "#ec4899";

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
  const { agents, llm_name } = payload;
  const n = agents.length;
  const rowH = 58;
  const llmY = n <= 1 ? 48 : Math.max(16, (n * rowH) / 2 - 28);

  const llmNode: FlowNode<SofiaNodeData> = {
    id: LLM_NODE_ID,
    type: "sofia",
    position: { x: 16, y: llmY },
    data: {
      kind: "llm",
      label: llm_name,
      sublabel: "This LLM",
    },
  };

  const agentNodes: FlowNode<SofiaNodeData>[] = agents.map((a, i) => ({
    id: `agent-${a.id}`,
    type: "sofia",
    position: { x: 248, y: 16 + i * rowH },
    data: {
      kind: "agent",
      label: a.indicator,
      sublabel: `${a.agent_type}${a.enabled ? "" : " · inactive"}`,
      agentId: a.id,
    },
  }));

  const edges: Edge[] = agents.map((a) => ({
    id: `e-llm-${a.id}`,
    source: LLM_NODE_ID,
    target: `agent-${a.id}`,
    label: "chat LLM",
    markerEnd: { type: MarkerType.ArrowClosed, color: STROKE },
    style: { stroke: STROKE, strokeWidth: 2 },
  }));

  return { nodes: [llmNode, ...agentNodes], edges };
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

function LlmAgentsTopologyCanvas({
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

  return (
    <div className="relative w-full">
      <div
        className="w-full overflow-hidden rounded-lg border border-gm-border bg-gm-ghost/40"
        style={{
          height: Math.min(
            220,
            Math.max(132, 68 + payload.agents.length * 58),
          ),
        }}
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
        Click an agent node to open its editor on the Agents page.
      </p>
    </div>
  );
}

/**
 * Listens for <code>sofia-llm-modal-llm-id</code> (detail.llmId) and loads
 * <code>GET /api/v1/llm/{id}/topology</code> for the graph in the LLM edit modal.
 */
export default function LlmAgentsTopologyIsland() {
  const [llmId, setLlmId] = useState<number | null>(null);
  const [payload, setPayload] = useState<TopologyPayload | null>(null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    const handler = (ev: Event) => {
      const ce = ev as CustomEvent<{ llmId?: number | null }>;
      const v = ce.detail?.llmId;
      setLlmId(typeof v === "number" && Number.isFinite(v) ? v : null);
    };
    window.addEventListener("sofia-llm-modal-llm-id", handler);
    return () => window.removeEventListener("sofia-llm-modal-llm-id", handler);
  }, []);

  useEffect(() => {
    if (llmId == null) {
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
        const url = `${apiBase()}/api/v1/llm/${llmId}/topology`;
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
  }, [llmId]);

  const onNodeClick = useCallback<NodeMouseHandler>((_, node) => {
    const aid = node.data?.agentId;
    if (typeof aid === "number") {
      window.location.href = `/agents?edit=${aid}`;
    }
  }, []);

  if (llmId == null) {
    return (
      <p className="m-0 text-sm text-gm-steel">
        Save the LLM first, then open <strong className="text-gm-steel">Edit</strong> to see which
        agents use it.
      </p>
    );
  }

  if (loading && !payload) {
    return <p className="m-0 text-sm text-gm-steel">Loading linked agents…</p>;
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
      <LlmAgentsTopologyCanvas payload={payload} onNodeClick={onNodeClick} />
    </ReactFlowProvider>
  );
}

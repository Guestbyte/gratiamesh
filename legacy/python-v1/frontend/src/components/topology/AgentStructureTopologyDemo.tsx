import { useCallback } from "react";
import ReactFlow, {
  Background,
  BackgroundVariant,
  Controls,
  MarkerType,
  ReactFlowProvider,
  useEdgesState,
  useNodesState,
  type Edge,
  type Node as FlowNode,
} from "reactflow";
import "reactflow/dist/style.css";
import "./SofiaLightTopologyDemo.css";
import {
  type SofiaNodeData,
  defaultSofiaTopologyNodeTypes,
} from "./topologyShared";

/**
 * Example agent: bound chat LLM + tools; each tool reaches the same index;
 * index is tied to one embedding model for vectors.
 */
const agentStructureNodes: FlowNode<SofiaNodeData>[] = [
  {
    id: "agent",
    type: "sofia",
    position: { x: 40, y: 160 },
    data: {
      kind: "agent",
      label: "Agent · support desk",
      sublabel: "agent:support · type agent",
    },
  },
  {
    id: "llm-chat",
    type: "sofia",
    position: { x: 320, y: 40 },
    data: {
      kind: "llm",
      label: "GPT-4.1",
      sublabel: "chat · completions for this agent",
    },
  },
  {
    id: "tool-rag",
    type: "sofia",
    position: { x: 320, y: 140 },
    data: {
      kind: "tool",
      label: "Tool · RAG search",
      sublabel: "semantic retrieve",
    },
  },
  {
    id: "tool-docs",
    type: "sofia",
    position: { x: 320, y: 240 },
    data: {
      kind: "tool",
      label: "Tool · doc fetch",
      sublabel: "by id / URL",
    },
  },
  {
    id: "tool-sql",
    type: "sofia",
    position: { x: 320, y: 340 },
    data: {
      kind: "tool",
      label: "Tool · SQL read",
      sublabel: "warehouse snapshot",
    },
  },
  {
    id: "index-docs",
    type: "sofia",
    position: { x: 600, y: 200 },
    data: {
      kind: "index",
      label: "Index · support KB",
      sublabel: "vectors for RAG + tools",
    },
  },
  {
    id: "embed-model",
    type: "sofia",
    position: { x: 880, y: 200 },
    data: {
      kind: "embedding",
      label: "text-embedding-3-large",
      sublabel: "embedding LLM for this index",
    },
  },
];

const stroke = {
  agent: "#3b82f6",
  llm: "#ec4899",
  tool: "#fb923c",
  index: "#8b5cf6",
  emb: "#14b8a6",
} as const;

const agentStructureEdges: Edge[] = [
  {
    id: "a-llm",
    source: "agent",
    target: "llm-chat",
    label: "completions",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.llm },
    style: { stroke: stroke.llm, strokeWidth: 2.5 },
  },
  {
    id: "a-trag",
    source: "agent",
    target: "tool-rag",
    label: "invoke",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.agent },
    style: { stroke: stroke.agent, strokeWidth: 2 },
  },
  {
    id: "a-tdoc",
    source: "agent",
    target: "tool-docs",
    label: "invoke",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.agent },
    style: { stroke: stroke.agent, strokeWidth: 2 },
  },
  {
    id: "a-tsql",
    source: "agent",
    target: "tool-sql",
    label: "invoke",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.agent },
    style: { stroke: stroke.agent, strokeWidth: 2 },
  },
  {
    id: "tr-idx",
    source: "tool-rag",
    target: "index-docs",
    label: "retrieve",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.tool },
    style: { stroke: stroke.tool, strokeWidth: 2 },
  },
  {
    id: "td-idx",
    source: "tool-docs",
    target: "index-docs",
    label: "resolve → index",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.tool },
    style: { stroke: stroke.tool, strokeWidth: 2 },
  },
  {
    id: "ts-idx",
    source: "tool-sql",
    target: "index-docs",
    label: "hydrate / join",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.tool },
    style: { stroke: stroke.tool, strokeWidth: 2, strokeDasharray: "5 4" },
  },
  {
    id: "idx-emb",
    source: "index-docs",
    target: "embed-model",
    label: "vectors from",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.index },
    style: { stroke: stroke.index, strokeWidth: 2.5 },
  },
];

function AgentStructureCanvas() {
  const [nodes, , onNodesChange] = useNodesState(agentStructureNodes);
  const [edges, , onEdgesChange] = useEdgesState(agentStructureEdges);

  const onInit = useCallback((inst: { fitView: (o?: object) => void }) => {
    window.requestAnimationFrame(() =>
      inst.fitView({ padding: 0.2, duration: 400 }),
    );
  }, []);

  return (
    <div className="sofia-agent-structure-demo relative w-full">
      <div
        className="w-full overflow-hidden border-y border-gm-border bg-transparent"
        style={{ height: 440 }}
      >
        <ReactFlow
          nodes={nodes}
          edges={edges}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          nodeTypes={defaultSofiaTopologyNodeTypes}
          onInit={onInit}
          fitView
          minZoom={0.35}
          maxZoom={1.4}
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
            labelStyle: { fill: "#a1a1aa", fontSize: 10, fontWeight: 500 },
            labelBgStyle: { fill: "#27272f", fillOpacity: 0.95 },
            labelBgPadding: [4, 4] as [number, number],
          }}
          proOptions={{ hideAttribution: true }}
          className="sofia-topology-canvas"
          style={{ width: "100%", height: "100%", background: "transparent" }}
        >
          <Background
            variant={BackgroundVariant.Dots}
            gap={18}
            size={1}
            color="#3f3f46"
          />
          <Controls
            className="!m-3 !overflow-hidden !rounded-lg !border !border-gm-border !bg-gm-ghost/95 !shadow-lg [&_button]:!border-gm-border [&_button]:!bg-gm-ghost [&_button]:!fill-gm-ocean [&_button:hover]:!bg-gm-border"
            showInteractive={false}
          />
        </ReactFlow>
      </div>
      <p className="mt-2 px-4 text-center text-xs text-gm-steel sm:px-6">
        Demo: one agent, one chat LLM, three tools sharing an index; the index uses a single
        embedding model for stored vectors.
      </p>
    </div>
  );
}

export default function AgentStructureTopologyDemo() {
  return (
    <ReactFlowProvider>
      <AgentStructureCanvas />
    </ReactFlowProvider>
  );
}

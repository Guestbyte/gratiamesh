import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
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
  type SofiaNodeKind,
  defaultSofiaTopologyNodeTypes,
} from "./topologyShared";

type CtxMenu =
  | {
      x: number;
      y: number;
      mode: "node";
      nodeId: string;
      label: string;
      kind: SofiaNodeKind;
    }
  | { x: number; y: number; mode: "pane" };

/** Demo layout: core center; LLMs & embeddings above; DBs left; indexes right; tools & DS below; knowledge bottom-right. */
const initialNodes: FlowNode<SofiaNodeData>[] = [
  {
    id: "core",
    type: "sofia",
    position: { x: 380, y: 260 },
    data: {
      kind: "core",
      label: "SofIA Light",
      sublabel: "API + UI · router, CRUD, raw chat",
    },
  },
  /* —— Databases (persistencia) —— */
  {
    id: "db-sqlite-catalog",
    type: "sofia",
    position: { x: 20, y: 100 },
    data: {
      kind: "database",
      label: "SQLite · catalog",
      sublabel: "agents, LLMs, datasources, config",
    },
  },
  {
    id: "db-sqlite-app",
    type: "sofia",
    position: { x: 20, y: 240 },
    data: {
      kind: "database",
      label: "SQLite · app",
      sublabel: "sessions, prefs, audit",
    },
  },
  {
    id: "db-pg-external",
    type: "sofia",
    position: { x: 20, y: 380 },
    data: {
      kind: "database",
      label: "PostgreSQL",
      sublabel: "optional · topology / external",
    },
  },
  /* —— Chat LLMs (varios modelos) —— */
  {
    id: "llm-gpt4",
    type: "sofia",
    position: { x: 260, y: 20 },
    data: {
      kind: "llm",
      label: "GPT-4.1",
      sublabel: "chat / completions",
    },
  },
  {
    id: "llm-claude",
    type: "sofia",
    position: { x: 400, y: 0 },
    data: {
      kind: "llm",
      label: "Claude 3.5",
      sublabel: "chat / completions",
    },
  },
  {
    id: "llm-local",
    type: "sofia",
    position: { x: 540, y: 20 },
    data: {
      kind: "llm",
      label: "Local · Ollama",
      sublabel: "chat / completions",
    },
  },
  /* —— Modelos de embeddings (distintos de chat LLM) —— */
  {
    id: "emb-openai-3-large",
    type: "sofia",
    position: { x: 240, y: 120 },
    data: {
      kind: "embedding",
      label: "text-embedding-3-large",
      sublabel: "OpenAI · vectorización",
    },
  },
  {
    id: "emb-bge-m3",
    type: "sofia",
    position: { x: 400, y: 100 },
    data: {
      kind: "embedding",
      label: "BGE-M3",
      sublabel: "local / HuggingFace",
    },
  },
  {
    id: "emb-gemini",
    type: "sofia",
    position: { x: 560, y: 120 },
    data: {
      kind: "embedding",
      label: "gemini-embedding",
      sublabel: "Google · focus embeddings",
    },
  },
  /* —— Índices vectoriales —— */
  {
    id: "idx-docs",
    type: "sofia",
    position: { x: 780, y: 80 },
    data: {
      kind: "index",
      label: "Index · docs",
      sublabel: "Qdrant / SQLite-vec · planned",
    },
  },
  {
    id: "idx-code",
    type: "sofia",
    position: { x: 780, y: 200 },
    data: {
      kind: "index",
      label: "Index · codebase",
      sublabel: "repos + symbols",
    },
  },
  {
    id: "idx-analytics",
    type: "sofia",
    position: { x: 780, y: 320 },
    data: {
      kind: "index",
      label: "Index · analytics",
      sublabel: "SQL rows → vectors",
    },
  },
  /* —— Vector store backend (infra del índice) —— */
  {
    id: "vector-backend",
    type: "sofia",
    position: { x: 960, y: 140 },
    data: {
      kind: "vector",
      label: "Vector backend",
      sublabel: "Qdrant · single collection / multi",
    },
  },
  /* —— Tools registradas en el core —— */
  {
    id: "tool-rag",
    type: "sofia",
    position: { x: 260, y: 460 },
    data: {
      kind: "tool",
      label: "Tool · RAG search",
      sublabel: "knowledge + index",
    },
  },
  {
    id: "tool-sql",
    type: "sofia",
    position: { x: 400, y: 480 },
    data: {
      kind: "tool",
      label: "Tool · SQL read",
      sublabel: "datasource probe",
    },
  },
  {
    id: "tool-api",
    type: "sofia",
    position: { x: 540, y: 460 },
    data: {
      kind: "tool",
      label: "Tool · HTTP API",
      sublabel: "OpenAPI actions",
    },
  },
  /* —— Datasources —— */
  {
    id: "ds-warehouse",
    type: "sofia",
    position: { x: 20, y: 520 },
    data: {
      kind: "datasource",
      label: "Datasource · SQL warehouse",
      sublabel: "PostgreSQL read-only",
      allowAddAgent: true,
    },
  },
  {
    id: "ds-s3",
    type: "sofia",
    position: { x: 200, y: 540 },
    data: {
      kind: "datasource",
      label: "Datasource · S3",
      sublabel: "documents / PDFs",
      allowAddAgent: true,
    },
  },
  {
    id: "ds-sharepoint",
    type: "sofia",
    position: { x: 380, y: 560 },
    data: {
      kind: "datasource",
      label: "Datasource · SharePoint",
      sublabel: "Graph / drive",
      allowAddAgent: true,
    },
  },
  /* —— Knowledge (entidades de conocimiento) —— */
  {
    id: "kn-hr",
    type: "sofia",
    position: { x: 720, y: 480 },
    data: {
      kind: "knowledge",
      label: "Knowledge · HR policies",
      sublabel: "linked index + datasource",
    },
  },
  {
    id: "kn-product",
    type: "sofia",
    position: { x: 900, y: 460 },
    data: {
      kind: "knowledge",
      label: "Knowledge · product FAQ",
      sublabel: "multi-source",
    },
  },
];

const stroke = {
  db: "#34d399",
  llm: "#ec4899",
  emb: "#14b8a6",
  idx: "#8b5cf6",
  vec: "#c084fc",
  tool: "#fb923c",
  ds: "#f59e0b",
  kn: "#4ade80",
  muted: "#64748b",
} as const;

const initialEdges: Edge[] = [
  /* Core → persistence */
  {
    id: "e-core-db-cat",
    source: "core",
    target: "db-sqlite-catalog",
    label: "ORM · catalog",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.db },
    style: { stroke: stroke.db, strokeWidth: 2 },
  },
  {
    id: "e-core-db-app",
    source: "core",
    target: "db-sqlite-app",
    label: "ORM · app",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.db },
    style: { stroke: stroke.db, strokeWidth: 2 },
  },
  {
    id: "e-core-db-pg",
    source: "core",
    target: "db-pg-external",
    label: "optional",
    animated: true,
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.muted },
    style: { stroke: stroke.muted, strokeWidth: 2, strokeDasharray: "6 4" },
  },
  /* Core → chat LLMs */
  {
    id: "e-core-llm1",
    source: "core",
    target: "llm-gpt4",
    label: "inference",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.llm },
    style: { stroke: stroke.llm, strokeWidth: 2 },
  },
  {
    id: "e-core-llm2",
    source: "core",
    target: "llm-claude",
    label: "inference",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.llm },
    style: { stroke: stroke.llm, strokeWidth: 2 },
  },
  {
    id: "e-core-llm3",
    source: "core",
    target: "llm-local",
    label: "inference",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.llm },
    style: { stroke: stroke.llm, strokeWidth: 2 },
  },
  /* Core → embedding registry / calls */
  {
    id: "e-core-emb1",
    source: "core",
    target: "emb-openai-3-large",
    label: "embed",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.emb },
    style: { stroke: stroke.emb, strokeWidth: 2 },
  },
  {
    id: "e-core-emb2",
    source: "core",
    target: "emb-bge-m3",
    label: "embed",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.emb },
    style: { stroke: stroke.emb, strokeWidth: 2 },
  },
  {
    id: "e-core-emb3",
    source: "core",
    target: "emb-gemini",
    label: "embed",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.emb },
    style: { stroke: stroke.emb, strokeWidth: 2 },
  },
  /* Core → indexes (gestión / query) */
  {
    id: "e-core-idx1",
    source: "core",
    target: "idx-docs",
    label: "manage / query",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.idx },
    style: { stroke: stroke.idx, strokeWidth: 2 },
  },
  {
    id: "e-core-idx2",
    source: "core",
    target: "idx-code",
    label: "manage / query",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.idx },
    style: { stroke: stroke.idx, strokeWidth: 2 },
  },
  {
    id: "e-core-idx3",
    source: "core",
    target: "idx-analytics",
    label: "manage / query",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.idx },
    style: { stroke: stroke.idx, strokeWidth: 2 },
  },
  /* Embedding model → index (qué modelo alimenta qué índice) */
  {
    id: "e-emb-idx-docs",
    source: "emb-openai-3-large",
    target: "idx-docs",
    label: "chunk → vector",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.emb },
    style: { stroke: stroke.emb, strokeWidth: 1.5, strokeDasharray: "4 3" },
  },
  {
    id: "e-emb-idx-code",
    source: "emb-bge-m3",
    target: "idx-code",
    label: "chunk → vector",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.emb },
    style: { stroke: stroke.emb, strokeWidth: 1.5, strokeDasharray: "4 3" },
  },
  {
    id: "e-emb-idx-analytics",
    source: "emb-gemini",
    target: "idx-analytics",
    label: "chunk → vector",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.emb },
    style: { stroke: stroke.emb, strokeWidth: 1.5, strokeDasharray: "4 3" },
  },
  /* Index → vector backend */
  {
    id: "e-idx-vec",
    source: "idx-docs",
    target: "vector-backend",
    label: "storage",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.vec },
    style: { stroke: stroke.vec, strokeWidth: 1.5 },
  },
  {
    id: "e-idx2-vec",
    source: "idx-code",
    target: "vector-backend",
    label: "storage",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.vec },
    style: { stroke: stroke.vec, strokeWidth: 1.5 },
  },
  {
    id: "e-idx3-vec",
    source: "idx-analytics",
    target: "vector-backend",
    label: "storage",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.vec },
    style: { stroke: stroke.vec, strokeWidth: 1.5 },
  },
  /* Core → tools */
  {
    id: "e-core-tool-rag",
    source: "core",
    target: "tool-rag",
    label: "register",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.tool },
    style: { stroke: stroke.tool, strokeWidth: 2 },
  },
  {
    id: "e-core-tool-sql",
    source: "core",
    target: "tool-sql",
    label: "register",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.tool },
    style: { stroke: stroke.tool, strokeWidth: 2 },
  },
  {
    id: "e-core-tool-api",
    source: "core",
    target: "tool-api",
    label: "register / HTTP",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.tool },
    style: { stroke: stroke.tool, strokeWidth: 2 },
  },
  /* Tools → data plane */
  {
    id: "e-tool-rag-idx",
    source: "tool-rag",
    target: "idx-docs",
    label: "search",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.muted },
    style: { stroke: stroke.muted, strokeWidth: 1.5 },
  },
  {
    id: "e-tool-rag-kn",
    source: "tool-rag",
    target: "kn-product",
    label: "resolve",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.muted },
    style: { stroke: stroke.muted, strokeWidth: 1.5 },
  },
  {
    id: "e-tool-sql-ds",
    source: "tool-sql",
    target: "ds-warehouse",
    label: "query",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.muted },
    style: { stroke: stroke.muted, strokeWidth: 1.5 },
  },
  /* Core → datasources (catálogo / probe) */
  {
    id: "e-core-ds1",
    source: "core",
    target: "ds-warehouse",
    label: "catalog",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.ds },
    style: { stroke: stroke.ds, strokeWidth: 2 },
  },
  {
    id: "e-core-ds2",
    source: "core",
    target: "ds-s3",
    label: "catalog",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.ds },
    style: { stroke: stroke.ds, strokeWidth: 2 },
  },
  {
    id: "e-core-ds3",
    source: "core",
    target: "ds-sharepoint",
    label: "catalog",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.ds },
    style: { stroke: stroke.ds, strokeWidth: 2 },
  },
  /* Datasource → index / knowledge (ingesta) */
  {
    id: "e-ds-s3-idx",
    source: "ds-s3",
    target: "idx-docs",
    label: "ingest",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.ds },
    style: { stroke: stroke.ds, strokeWidth: 1.5, strokeDasharray: "4 4" },
  },
  {
    id: "e-ds-sp-kn",
    source: "ds-sharepoint",
    target: "kn-hr",
    label: "sync",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.ds },
    style: { stroke: stroke.ds, strokeWidth: 1.5, strokeDasharray: "4 4" },
  },
  {
    id: "e-ds-sql-idx",
    source: "ds-warehouse",
    target: "idx-analytics",
    label: "ETL",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.ds },
    style: { stroke: stroke.ds, strokeWidth: 1.5, strokeDasharray: "4 4" },
  },
  /* Core → knowledge CRUD */
  {
    id: "e-core-kn1",
    source: "core",
    target: "kn-hr",
    label: "CRUD",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.kn },
    style: { stroke: stroke.kn, strokeWidth: 2 },
  },
  {
    id: "e-core-kn2",
    source: "core",
    target: "kn-product",
    label: "CRUD",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.kn },
    style: { stroke: stroke.kn, strokeWidth: 2 },
  },
  /* Knowledge ↔ index */
  {
    id: "e-kn-idx-hr",
    source: "kn-hr",
    target: "idx-docs",
    label: "default index",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.kn },
    style: { stroke: stroke.kn, strokeWidth: 1.5 },
  },
  {
    id: "e-kn-idx-prod",
    source: "kn-product",
    target: "idx-code",
    label: "default index",
    markerEnd: { type: MarkerType.ArrowClosed, color: stroke.kn },
    style: { stroke: stroke.kn, strokeWidth: 1.5 },
  },
];

function clampMenuPosition(
  x: number,
  y: number,
  menuW: number,
  menuH: number,
) {
  const pad = 8;
  const maxX = window.innerWidth - menuW - pad;
  const maxY = window.innerHeight - menuH - pad;
  return {
    x: Math.min(Math.max(pad, x), maxX),
    y: Math.min(Math.max(pad, y), maxY),
  };
}

function TopologyCanvas() {
  const [nodes, setNodes, onNodesChange] = useNodesState(initialNodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState(initialEdges);
  const [menu, setMenu] = useState<CtxMenu | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  const closeMenu = useCallback(() => setMenu(null), []);

  const onNodeContextMenu = useCallback(
    (e: React.MouseEvent, node: FlowNode<SofiaNodeData>) => {
      e.preventDefault();
      const data = node.data;
      setMenu({
        x: e.clientX,
        y: e.clientY,
        mode: "node",
        nodeId: node.id,
        label: data.label,
        kind: data.kind,
      });
    },
    [],
  );

  const onPaneContextMenu = useCallback((e: React.MouseEvent) => {
    e.preventDefault();
    setMenu({ x: e.clientX, y: e.clientY, mode: "pane" });
  }, []);

  const onPaneClick = useCallback(() => {
    closeMenu();
  }, [closeMenu]);

  const resetDemo = useCallback(() => {
    setNodes(initialNodes);
    setEdges(initialEdges);
    closeMenu();
    setToast("Demo layout reset");
    window.setTimeout(() => setToast(null), 2200);
  }, [closeMenu, setEdges, setNodes]);

  useEffect(() => {
    const onToast = (ev: Event) => {
      const ce = ev as CustomEvent<{ message: string }>;
      if (ce.detail?.message) {
        setToast(ce.detail.message);
        window.setTimeout(() => setToast(null), 3200);
      }
    };
    window.addEventListener("sofia-topology-demo-toast", onToast);
    return () => window.removeEventListener("sofia-topology-demo-toast", onToast);
  }, []);

  useEffect(() => {
    if (!menu) return;
    const onDown = (e: MouseEvent) => {
      if (
        e.target instanceof globalThis.Node &&
        menuRef.current?.contains(e.target)
      ) {
        return;
      }
      closeMenu();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") closeMenu();
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [menu, closeMenu]);

  const menuPosition = useMemo(() => {
    if (!menu) return null;
    return clampMenuPosition(menu.x, menu.y, 220, 200);
  }, [menu]);

  const onInit = useCallback((inst: { fitView: (o?: object) => void }) => {
    window.requestAnimationFrame(() =>
      inst.fitView({ padding: 0.18, duration: 400 }),
    );
  }, []);

  return (
    <div className="sofia-topology-demo relative w-full">
      <div
        className="w-full overflow-hidden border-y border-gm-border bg-transparent"
        style={{ height: 600 }}
      >
        <ReactFlow
          nodes={nodes}
          edges={edges}
          onNodesChange={onNodesChange}
          onEdgesChange={onEdgesChange}
          nodeTypes={defaultSofiaTopologyNodeTypes}
          onInit={onInit}
          onNodeContextMenu={onNodeContextMenu}
          onPaneContextMenu={onPaneContextMenu}
          onPaneClick={onPaneClick}
          fitView
          minZoom={0.22}
          maxZoom={1.35}
          nodesDraggable={false}
          nodesConnectable={false}
          edgesUpdatable={false}
          edgesFocusable={false}
          elementsSelectable={false}
          deleteKeyCode={null}
          multiSelectionKeyCode={null}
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

      {menu && menuPosition ? (
        <div
          ref={menuRef}
          role="menu"
          className="fixed z-[10000] min-w-[200px] rounded-lg border border-gm-border bg-gm-ghost py-1 text-sm shadow-2xl"
          style={{ left: menuPosition.x, top: menuPosition.y }}
        >
          {menu.mode === "node" ? (
            <>
              <div className="border-b border-gm-border px-3 py-2 text-xs text-gm-steel">
                <span className="font-mono text-gm-steel">{menu.nodeId}</span>
                <div className="mt-0.5 truncate font-medium text-gm-ocean">
                  {menu.label}
                </div>
              </div>
              <button
                type="button"
                role="menuitem"
                className="block w-full px-3 py-2 text-left text-gm-ocean hover:bg-gm-ghost"
                onClick={() => {
                  setToast(`Demo: open detail for “${menu.label}”`);
                  window.setTimeout(() => setToast(null), 2500);
                  closeMenu();
                }}
              >
                View details…
              </button>
              <button
                type="button"
                role="menuitem"
                className="block w-full px-3 py-2 text-left text-gm-ocean hover:bg-gm-ghost"
                onClick={() => {
                  void navigator.clipboard.writeText(menu.nodeId);
                  setToast("Copied node id");
                  window.setTimeout(() => setToast(null), 2000);
                  closeMenu();
                }}
              >
                Copy node id
              </button>
              {menu.kind === "datasource" ? (
                <button
                  type="button"
                  role="menuitem"
                  className="block w-full px-3 py-2 text-left text-amber-100/95 hover:bg-amber-500/15"
                  onClick={() => {
                    setToast(
                      `Mock: new agent wizard · datasource “${menu.label}”`,
                    );
                    window.setTimeout(() => setToast(null), 3200);
                    closeMenu();
                  }}
                >
                  Add agent from datasource…
                </button>
              ) : null}
            </>
          ) : (
            <>
              <button
                type="button"
                role="menuitem"
                className="block w-full px-3 py-2 text-left text-gm-ocean hover:bg-gm-ghost"
                onClick={() => {
                  setToast("Demo: add node (no backend)");
                  window.setTimeout(() => setToast(null), 2200);
                  closeMenu();
                }}
              >
                Add node (demo)
              </button>
              <button
                type="button"
                role="menuitem"
                className="block w-full px-3 py-2 text-left text-gm-ocean hover:bg-gm-ghost"
                onClick={() => {
                  resetDemo();
                }}
              >
                Reset layout
              </button>
            </>
          )}
        </div>
      ) : null}

      {toast ? (
        <div
          className="pointer-events-none absolute bottom-4 left-1/2 z-[10001] max-w-[min(90vw,28rem)] -translate-x-1/2 rounded-lg border border-indigo-500/40 bg-gm-ghost/95 px-4 py-2 text-center text-sm text-gm-ocean shadow-xl backdrop-blur-sm"
          role="status"
        >
          {toast}
        </div>
      ) : null}

      <p className="mt-2 px-4 text-center text-xs text-gm-steel sm:px-6">
        Demo data · right-click the canvas or a node for actions · + on datasources
        is a shortcut (mock)
      </p>
    </div>
  );
}

export default function SofiaLightTopologyDemo() {
  return (
    <ReactFlowProvider>
      <TopologyCanvas />
    </ReactFlowProvider>
  );
}

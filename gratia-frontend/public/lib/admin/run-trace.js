/* Shared Try / Operate-Runs trace helpers */
(function () {
  const GRAPH_TOOLS = {
    search_graph_nodes: true,
    get_graph_node: true,
    traverse_graph: true,
    describe_graph_edges: true,
    mutate_graph: true,
  };

  function num(v) {
    const n = Number(v);
    return Number.isFinite(n) ? n : 0;
  }

  function tokensOf(msgOrDetail) {
    if (!msgOrDetail) return { in: 0, out: 0, total: 0 };
    if (msgOrDetail.tokens) {
      return {
        in: num(msgOrDetail.tokens.input || msgOrDetail.tokens.Input),
        out: num(msgOrDetail.tokens.output || msgOrDetail.tokens.Output),
        total: num(msgOrDetail.tokens.total || msgOrDetail.tokens.Total),
      };
    }
    const tin = num(msgOrDetail.tokens_in);
    const tout = num(msgOrDetail.tokens_out);
    return { in: tin, out: tout, total: tin + tout };
  }

  function latencyMsOf(msgOrDetail) {
    if (!msgOrDetail) return 0;
    return num(msgOrDetail.latency_ms || msgOrDetail.latencyMs || 0);
  }

  /** Human latency: ms under 1s, otherwise seconds (e.g. 1.2 s). */
  function formatLatencyMs(ms) {
    const n = num(ms);
    if (n <= 0) return '—';
    if (n < 1000) return Math.round(n) + ' ms';
    return (n / 1000).toFixed(n >= 10000 ? 0 : 1) + ' s';
  }

  function tokPerSec(msgOrDetail) {
    const t = tokensOf(msgOrDetail);
    const ms = latencyMsOf(msgOrDetail);
    if (!t.out || !ms) return null;
    return t.out / (ms / 1000);
  }

  function toolsOf(msgOrDetail) {
    if (!msgOrDetail) return [];
    const tr = msgOrDetail.trace;
    if (tr && Array.isArray(tr.tools)) return tr.tools;
    if (Array.isArray(msgOrDetail.tools)) return msgOrDetail.tools;
    return [];
  }

  function knowledgeOf(msgOrDetail) {
    if (!msgOrDetail) return [];
    const tr = msgOrDetail.trace;
    if (tr && Array.isArray(tr.knowledge_hits)) return tr.knowledge_hits;
    if (Array.isArray(msgOrDetail.knowledges)) return msgOrDetail.knowledges;
    return [];
  }

  function citationsOf(msgOrDetail) {
    if (!msgOrDetail) return [];
    const tr = msgOrDetail.trace;
    if (tr && Array.isArray(tr.citations)) return tr.citations;
    if (Array.isArray(msgOrDetail.citations)) return msgOrDetail.citations;
    return [];
  }

  function stepsOf(msgOrDetail) {
    if (!msgOrDetail) return [];
    const tr = msgOrDetail.trace;
    if (tr && Array.isArray(tr.execution_steps)) return tr.execution_steps;
    if (Array.isArray(msgOrDetail.executionSteps)) return msgOrDetail.executionSteps;
    return [];
  }

  function isGraphTool(name) {
    return !!GRAPH_TOOLS[String(name || '').trim()];
  }

  function graphSummary(tools) {
    const graphTools = (tools || []).filter((t) => isGraphTool(t.name));
    if (!graphTools.length) return [];
    const byName = {};
    graphTools.forEach((t) => {
      const n = t.name || 'graph';
      if (!byName[n]) byName[n] = { name: n, count: 0, latency_ms: 0, samples: [] };
      byName[n].count += 1;
      byName[n].latency_ms += num(t.latency_ms);
      if (byName[n].samples.length < 3) {
        byName[n].samples.push({ args: t.args || '', result: (t.result || '').slice(0, 280) });
      }
    });
    return Object.values(byName);
  }

  function isMcpTool(t) {
    return String(t.backend || '').toLowerCase() === 'mcp' || !!t.mcp_server || !!t.mcpServer;
  }

  function mcpServerOf(t) {
    return t.mcp_server || t.mcpServer || '';
  }

  function compactStrip(msgOrDetail) {
    const t = tokensOf(msgOrDetail);
    const ms = latencyMsOf(msgOrDetail);
    const tps = tokPerSec(msgOrDetail);
    const tools = toolsOf(msgOrDetail);
    const kb = knowledgeOf(msgOrDetail);
    const parts = [];
    if (t.total) parts.push(t.in + '↑/' + t.out + '↓ tok');
    if (ms) parts.push(formatLatencyMs(ms));
    if (tps != null) parts.push(tps.toFixed(1) + ' tok/s');
    if (tools.length) parts.push(tools.length + ' tools');
    if (kb.length) parts.push(kb.length + ' kb');
    return parts.join(' · ');
  }

  function detailFromMessage(m) {
    if (!m) return null;
    const t = tokensOf(m);
    return {
      run_id: m.id || '',
      status: 'completed',
      tokens_in: t.in,
      tokens_out: t.out,
      latency_ms: latencyMsOf(m),
      trace: {
        tools: toolsOf(m),
        knowledge_hits: knowledgeOf(m).map((k) => ({
          ID: k.id || k.ID,
          id: k.id || k.ID,
          name: k.name,
          source_type: k.source_type || k.sourceType,
          Chunks: num(k.chunks || k.Chunks),
          chunks: num(k.chunks || k.Chunks),
          Via: k.via || k.Via,
          via: k.via || k.Via,
          BestScore: num(k.best_score || k.BestScore),
          best_score: num(k.best_score || k.BestScore),
        })),
        citations: citationsOf(m),
        quote_claims: m.quoteClaims || m.quote_claims || [],
        execution_steps: stepsOf(m),
        guardrail_kind: '',
      },
      model_used: m.modelUsed || m.model_used || '',
      reasoning_content: m.reasoningContent || m.reasoning_content || '',
      reasoning_effort: m.reasoningEffort || m.reasoning_effort || '',
      subagents: m.subagents || [],
    };
  }

  async function resolveSandboxes() {
    try {
      const res = await fetch('/api/v1/sandboxes', { credentials: 'include' });
      const data = res.ok ? await res.json() : [];
      return Array.isArray(data) ? data : data.items || data.sandboxes || [];
    } catch (_e) {
      return [];
    }
  }

  function matchSandbox(sandboxes, mcpServer) {
    const key = String(mcpServer || '').toLowerCase();
    if (!key) return null;
    return (
      (sandboxes || []).find((s) => {
        const name = String(s.name || '').toLowerCase();
        const id = String(s.id || '').toLowerCase();
        return name === key || id === key || name.includes(key) || key.includes(name);
      }) || null
    );
  }

  async function fetchSandboxLogs(sandboxId, tail) {
    const res = await fetch(
      '/api/v1/sandboxes/' + encodeURIComponent(sandboxId) + '/logs?tail=' + (tail || 200),
      { credentials: 'include' },
    );
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || 'Could not load sandbox logs (' + res.status + ')');
    }
    const data = await res.json().catch(() => ({}));
    if (typeof data === 'string') return data;
    return data.logs || data.log || data.output || JSON.stringify(data, null, 2);
  }

  window.gmRunTrace = {
    tokensOf,
    latencyMsOf,
    formatLatencyMs,
    tokPerSec,
    toolsOf,
    knowledgeOf,
    citationsOf,
    stepsOf,
    isGraphTool,
    graphSummary,
    isMcpTool,
    mcpServerOf,
    compactStrip,
    detailFromMessage,
    resolveSandboxes,
    matchSandbox,
    fetchSandboxLogs,
  };
})();

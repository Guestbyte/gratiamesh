#!/usr/bin/env node
/**
 * Generate Official Grafana dashboard JSON (Prom-only panels).
 *
 * Each stat panel accepts an opts bag with:
 *   - description: short plain-text shown on hover ("para qué / rango normal").
 *   - normal:      "normal range" annotation (appended to description).
 *   - thresholds:  { warn:number, crit:number, mode?:'absolute'|'percent' }
 *
 * Each timeseries accepts:
 *   - description, normal, unit.
 *
 * A Markdown "banner" panel is prepended with the dashboard "how to read".
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const outDir = path.resolve(__dirname, '../dashboards');
const DS = { type: 'prometheus', uid: 'prometheus' };

let nextId = 1;
function id() { return nextId++; }

const COLOR = { green: 'green', yellow: 'yellow', red: 'red', blue: 'blue', purple: 'purple', orange: 'orange' };

function row(title, y) {
  return {
    type: 'row',
    title,
    gridPos: { h: 1, w: 24, x: 0, y },
    id: id(),
    collapsed: false,
  };
}

function banner(markdown, y, h = 3) {
  return {
    type: 'text',
    title: '',
    id: id(),
    gridPos: { h, w: 24, x: 0, y },
    options: { mode: 'markdown', content: markdown },
    transparent: true,
    mode: 'markdown',
  };
}

function stat(title, expr, y, x, w = 6, unit = 'none', opts = {}) {
  const { description = '', normal = '', thresholds, decimals, colorMode = 'value' } = opts;
  const help = [description, normal ? `**Normal:** ${normal}` : ''].filter(Boolean).join('\n\n');
  const steps = [{ color: COLOR.green, value: null }];
  if (thresholds && typeof thresholds.warn === 'number') {
    steps.push({ color: COLOR.yellow, value: thresholds.warn });
  }
  if (thresholds && typeof thresholds.crit === 'number') {
    steps.push({ color: COLOR.red, value: thresholds.crit });
  }
  const overrides = [];
  if (typeof decimals === 'number') {
    overrides.push({
      matcher: { id: 'value' },
      properties: [{ id: 'decimals', value: decimals }],
    });
  }
  return {
    datasource: DS,
    type: 'stat',
    title,
    id: id(),
    gridPos: { h: 4, w, x, y },
    description: help || undefined,
    fieldConfig: {
      defaults: {
        mappings: [],
        thresholds: { mode: thresholds && thresholds.mode === 'percent' ? 'percentage' : 'absolute', steps },
        unit,
      },
      overrides,
    },
    options: {
      colorMode,
      graphMode: 'area',
      justifyMode: 'auto',
      orientation: 'auto',
      reduceOptions: { calcs: ['lastNotNull'], fields: '', values: false },
      textMode: 'auto',
    },
    targets: [{ expr, legendFormat: '__auto', refId: 'A' }],
  };
}

function timeseries(title, targets, y, x = 0, w = 12, h = 7, unit = 'none', opts = {}) {
  const { description = '', normal = '', colorMode = 'value' } = opts;
  const help = [description, normal ? `**Normal:** ${normal}` : ''].filter(Boolean).join('\n\n');
  return {
    datasource: DS,
    type: 'timeseries',
    title,
    id: id(),
    gridPos: { h, w, x, y },
    description: help || undefined,
    fieldConfig: {
      defaults: {
        custom: {
          drawStyle: 'line',
          lineWidth: 1,
          fillOpacity: 10,
          showPoints: 'never',
          spanNulls: false,
        },
        unit,
      },
      overrides: [],
    },
    options: {
      legend: { displayMode: 'list', placement: 'bottom', showLegend: true },
      tooltip: { mode: 'multi', sort: 'desc' },
    },
    targets: targets.map((t, i) => ({
      expr: t.expr,
      legendFormat: t.legend || '__auto',
      refId: String.fromCharCode(65 + i),
    })),
  };
}

function dashboard(title, uid, description, panels, banner_md) {
  const finalPanels = banner_md ? [banner(banner_md, 0)] : [];
  finalPanels.push(...panels);
  return {
    annotations: {
      list: [
        {
          builtIn: 1,
          datasource: { type: 'grafana', uid: '-- Grafana --' },
          enable: true,
          hide: true,
          iconColor: 'rgba(0, 211, 255, 1)',
          name: 'Annotations & Alerts',
          type: 'dashboard',
        },
      ],
    },
    description,
    editable: true,
    fiscalYearStartMonth: 0,
    graphTooltip: 1,
    id: null,
    links: [],
    panels: finalPanels,
    schemaVersion: 39,
    tags: ['gratiamesh', 'official'],
    templating: { list: [] },
    time: { from: 'now-6h', to: 'now' },
    timepicker: {},
    timezone: 'browser',
    title,
    uid,
    version: 1,
  };
}

const OVERVIEW_BANNER = `## How to read — GratiaMesh / Overview

Pulse del proceso, pool DB, HTTP, jobs, RAG, agentes y tokens. Los **stat cards** se tiñen **verde / amarillo / rojo** según umbrales (pasa el cursor para ver "Normal: …").

- 🟢 **verde** = rango normal · 🟡 **amarillo** = vigilar · 🔴 **rojo** = investigar / escalar.
- Rango recomendado por defecto: **Last 30 minutes**. Para un evento puntual: zoom a **5–15m**.
- Las series se releen de Prometheus; las ventanas de 24h y contadores vienen de la DB (vía API scraper).

**Leyenda de color:**
- Verde: healthy.
- Amarillo: throttled / cap reached.
- Rojo: alerta seed o umbral sobrepasado.

**Qué indica problema de escala:** *HTTP p95 subiendo con RPS subiendo* · *dbpool empty_acquire>0 y acquired≈max* · *background_jobs_pending en rampa* · *autoscaling events 24h{dry_run} alto sin applied*.`;

const CISO_BANNER = `## How to read — GratiaMesh / CISO (avatar B)

Senales de abuso, guardrails, doom-loop, RAG degradado, eval fails y errores HTTP. Pasa el cursor en cada panel para ver el rango normal.

- 🟢 Bloqueos esperados y pocos. 🟡 Empiezan a acumularse. 🔴 Ola de bloques / doom-loop > 0 / eval fails > 10%.
- Quita el foco de "audit" cuando la calidad de los datos no sea suficiente (docs/PLAN_RBAC_AND_KEYCLOAK.md).`;

const FINOPS_BANNER = `## How to read — GratiaMesh / FinOps (avatar C)

Gasto en tokens, attribution por modelo y bloqueos por cuota/spend_cap. Series Prom: latencia baja, attribution gruesa.

- PG rollups (tokens/día por agent/user/llm, top spenders) llegan con **F3** — esta vista es **Prom-only**.
- Para un panel de **anomaly ROI** real necesitas reglas/recording de Grafana (**F8**).`;

const EDUCATION_BANNER = `## How to read — GratiaMesh / Education (avatar D/G)

Cuotas pedagógicas, runs cortados (spend_cap / max_retries / doom-loop), carga en aula y presión de contexto.

- 🟢 Bloqueos esperados y por agente pedagógico. 🟡 Bloqueos creciendo en subject=user. 🔴 Muchos alumnos cortados o presión de contexto sostenida.`;

function buildOverview() {
  nextId = 1;
  let y = 3; // banner occupies 0..2
  const panels = [];

  panels.push(row('Process health', y));
  y += 1;
  panels.push(
    stat(
      'Uptime (max)',
      'max(gratia_uptime_seconds)',
      y, 0, 4, 's',
      {
        description: 'Segundos desde el arranque del proceso (más alto = más tiempo sin reinicio). Reinicios cortos esperados tras `make dev` o upgrades.',
        normal: '0–∞. Tras upgrades o crashloop baja a 0; investigar si baja de horas sin rollout.',
        colorMode: 'value',
      },
    ),
  );
  panels.push(
    stat(
      'Memory alloc',
      'max(gratia_memory_alloc_bytes)',
      y, 4, 4, 'bytes',
      {
        description: 'Bytes vivos asignados por Go (no heap completo). Crece con tráfico, cae tras GC. **No escala** = suele indicar memoria liberada tras picos.',
        normal: '<256 MiB sostenible. Picos <512 MiB en evals grandes están bien.',
        thresholds: { warn: 268435456 /* 256MiB */, crit: 536870912 /* 512MiB */ },
      },
    ),
  );
  panels.push(
    stat(
      'Heap in-use',
      'max(gratia_heap_inuse_bytes)',
      y, 8, 4, 'bytes',
      {
        description: 'Heap vivo (in-use) en runtime. Crece en rampa sostenida ⇒ leak o jobs enormes.',
        normal: '<384 MiB estable. >512 MiB sostenido ⇒ revisar allocations.',
        thresholds: { warn: 402653184, crit: 805306368 },
      },
    ),
  );
  panels.push(
    stat(
      'Goroutines',
      'max(gratia_goroutines)',
      y, 12, 4, 'short',
      {
        description: 'Goroutines activas. Idle normal 10–80. Subida brusca sostenida ⇒ leak o starvation (común con SSE/streaming).',
        normal: '10–200 típico. >500 vigilar, >2000 hay leak.',
        thresholds: { warn: 500, crit: 2000 },
      },
    ),
  );
  panels.push(
    stat(
      'GC cycles',
      'max(gratia_gc_cycles_total)',
      y, 16, 4, 'short',
      {
        description: 'Ciclos GC completados. Counter, no umbral directo. Lo que avisa es **la tasa** (panel siguiente).',
        normal: 'Crece monotónicamente. Tasa típica 0.1–1 GC/s.',
      },
    ),
  );
  panels.push(
    stat(
      'DB acquired',
      'max(gratia_dbpool_acquired_conns)',
      y, 20, 4, 'short',
      {
        description: 'Conexiones Postgres activas ahora mismo. Cuanto más cerca de `max_conns` ⇒ más presión.',
        normal: '<70% del máximo configurado (pgx default 30).',
        thresholds: { warn: 21, crit: 27 },
      },
    ),
  );
  y += 4;

  panels.push(
    timeseries(
      'Memory & heap',
      [
        { expr: 'gratia_memory_alloc_bytes', legend: 'alloc {{component}}' },
        { expr: 'gratia_heap_inuse_bytes', legend: 'heap_inuse {{component}}' },
        { expr: 'gratia_heap_sys_bytes', legend: 'heap_sys {{component}}' },
      ],
      y, 0, 12, 7, 'bytes',
      {
        description: 'Asignado / heap in-use / heap reserved. Las tres líneas deberían moverse a la par en GC normal; si `sys` crece sin que `inuse` baje ⇒ fragmentación.',
        normal: 'In-use oscila. Sys estable o creciendo muy lento.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Goroutines & GC rate',
      [
        { expr: 'gratia_goroutines', legend: 'goroutines {{component}}' },
        { expr: 'rate(gratia_gc_cycles_total[5m])', legend: 'gc/s {{component}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Goroutines y tasa de GC. Subir RPS sin subir goroutines = sano. Pico de GC sostenido (>5/s) = presión de memoria.',
        normal: 'Goroutines planas en idle. GC entre 0.1 y 2/s.',
      },
    ),
  );
  y += 7;

  panels.push(row('Database pool', y));
  y += 1;
  panels.push(
    timeseries(
      'Pool connections',
      [
        { expr: 'gratia_dbpool_total_conns', legend: 'total {{component}}' },
        { expr: 'gratia_dbpool_idle_conns', legend: 'idle {{component}}' },
        { expr: 'gratia_dbpool_acquired_conns', legend: 'acquired {{component}}' },
        { expr: 'gratia_dbpool_max_conns', legend: 'max {{component}}' },
      ],
      y, 0, 12, 7, 'short',
      {
        description: 'Conexiones del pool pgx: total / idle / acquired / max. **Acquired ≈ max** durante minutos = cuello de botella.',
        normal: 'Acquired < 70% de max en regimen.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Pool acquire pressure',
      [
        { expr: 'rate(gratia_dbpool_empty_acquire_total[5m])', legend: 'empty_acquire/s {{component}}' },
        { expr: 'rate(gratia_dbpool_acquire_seconds_total[5m])', legend: 'wait_s/s {{component}}' },
        { expr: 'rate(gratia_dbpool_canceled_acquire_total[5m])', legend: 'canceled/s {{component}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Presión de acquire: si **empty_acquire > 0** el cliente esperó una conexión libre. Es la mejor señal de cuello en Postgres.',
        normal: '0 en regimen. Subida sostenida = subir max_conns o reducir carga.',
      },
    ),
  );
  y += 7;

  panels.push(row('HTTP (instrumented traffic)', y));
  y += 1;
  panels.push(
    stat(
      'HTTP RPS',
      'sum(rate(gratia_http_requests_total[5m]))',
      y, 0, 6, 'reqps',
      {
        description: 'Peticiones/segundo agregadas. Crece con carga útil, no es malo por sí mismo.',
        normal: 'Variable según tenant. Sin alertas aquí.',
      },
    ),
  );
  panels.push(
    stat(
      'HTTP 5xx rate',
      'sum(rate(gratia_http_requests_total{status=~"5.."}[5m])) or vector(0)',
      y, 6, 6, 'reqps',
      {
        description: 'Tasa de respuestas 5xx. Cualquier valor > 0 sostenido es alerta.',
        normal: '0',
        thresholds: { warn: 0.05, crit: 0.2 },
      },
    ),
  );
  panels.push(
    stat(
      'HTTP p95',
      'histogram_quantile(0.95, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le)) or vector(0)',
      y, 12, 6, 's',
      {
        description: 'Latencia p95 de todos los endpoints. Si crece con RPS = capacity issue.',
        normal: '<1s sano. >3s investigar.',
        thresholds: { warn: 1, crit: 3 },
      },
    ),
  );
  panels.push(
    stat(
      'Agent runs/s',
      'sum(rate(gratia_agent_runs_total[5m])) or vector(0)',
      y, 18, 6, 'ops',
      {
        description: 'Runs de agente/segundo agregados.',
        normal: 'Variable. Counter histórico en la serie de abajo.',
      },
    ),
  );
  y += 4;
  panels.push(
    timeseries(
      'HTTP requests by status class',
      [{ expr: 'sum by (status) (rate(gratia_http_requests_total[5m]))', legend: '{{status}}' }],
      y, 0, 12, 7, 'reqps',
      {
        description: 'Distribución por clase de status (200, 4xx, 5xx). Spikes 5xx sin explicación = revisar logs.',
        normal: '200 dominante. 4xx puntuales en auth.',
      },
    ),
  );
  panels.push(
    timeseries(
      'HTTP latency p50 / p95',
      [
        { expr: 'histogram_quantile(0.50, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le))', legend: 'p50' },
        { expr: 'histogram_quantile(0.95, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le))', legend: 'p95' },
      ],
      y, 12, 12, 7, 's',
      {
        description: 'Latencias p50 y p95. La p95 debería crecer mucho más lento que p50 si la carga es estable.',
        normal: 'p50 <500ms, p95 <2s en regimen.',
      },
    ),
  );
  y += 7;

  panels.push(row('Jobs & autoscaling', y));
  y += 1;
  panels.push(
    stat(
      'Jobs pending',
      'sum(background_jobs_pending) or vector(0)',
      y, 0, 6, 'short',
      {
        description: 'Jobs en cola. Si sube y no baja = worker no absorbe carga.',
        normal: '<10. >50 sostenido = saturación.',
        thresholds: { warn: 10, crit: 50 },
      },
    ),
  );
  panels.push(
    stat(
      'Jobs running',
      'sum(background_jobs_running) or vector(0)',
      y, 6, 6, 'short',
      {
        description: 'Jobs en ejecución concurrente.',
        normal: '<10 típicamente. >20 sostenido = workers saturados.',
        thresholds: { warn: 20, crit: 40 },
      },
    ),
  );
  panels.push(
    stat(
      'Reaper reclaimed',
      'sum(reaper_reclaimed_total) or vector(0)',
      y, 12, 6, 'short',
      {
        description: 'Jobs stale re-encolados por el reaper. Counter; sube en crashes de worker.',
        normal: 'Estable o crece muy lentamente. Spikes = pods muriendo.',
      },
    ),
  );
  panels.push(
    stat(
      'Failed jobs (counter)',
      'sum(gratia_failed_jobs_total) or vector(0)',
      y, 18, 6, 'short',
      {
        description: 'Jobs agotados a DLQ. Crece cuando los jobs no se recuperan tras todos los reintentos.',
        normal: 'Bajo. Cualquier subida sostenida ⇒ revisar failed_jobs en DB.',
      },
    ),
  );
  y += 4;
  panels.push(
    timeseries(
      'Background jobs depth',
      [
        { expr: 'background_jobs_pending', legend: 'pending {{component}}' },
        { expr: 'background_jobs_running', legend: 'running {{component}}' },
      ],
      y, 0, 12, 7, 'short',
      {
        description: 'Profundidad de cola y jobs corriendo.',
        normal: 'Pending oscila, vuelve a 0 entre picos.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Autoscaling events (24h gauges)',
      [
        { expr: 'gratiamesh_autoscaling_events_24h', legend: '{{target_type}}' },
        { expr: 'gratiamesh_autoscaling_events_outcome_24h', legend: 'outcome {{result}}' },
      ],
      y, 12, 12, 7, 'short',
      {
        description: 'Eventos del autoscaler (24h, desde DB). Si `dry_run` alto sin `applied` = autoscaler detecta presión pero no actúa (kill-switch o dry-run).',
        normal: 'Pocos eventos. Plan: docs/PLAN_INTERNAL_AUTOSCALER.md.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'Autoscaling decisions (process counters)',
      [{ expr: 'rate(gratiamesh_autoscaling_events_total[5m])', legend: '{{result}} {{component}}' }],
      y, 0, 12, 7, 'ops',
      {
        description: 'Tasa de decisiones en este proceso. Counter del loop interno.',
        normal: 'Cerca de 0 si autoscaler está off.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Failed jobs by kind',
      [{ expr: 'sum by (kind) (rate(gratia_failed_jobs_total[5m]))', legend: '{{kind}}' }],
      y, 12, 12, 7, 'ops',
      {
        description: 'Tasa de fallos por tipo de job. Identifica el job problemático.',
        normal: '0 salvo campañas de seed/eval.',
      },
    ),
  );
  y += 7;

  panels.push(row('RAG & extraction', y));
  y += 1;
  panels.push(
    timeseries(
      'RAG retrieval / errors / degraded',
      [
        { expr: 'rate(rag_retrieval_requests_total[5m])', legend: 'requests {{component}}' },
        { expr: 'rate(rag_retrieval_errors_total[5m])', legend: 'errors {{component}}' },
        { expr: 'rate(rag_reranker_degraded_total[5m])', legend: 'degraded {{component}}' },
      ],
      y, 0, 12, 7, 'ops',
      {
        description: 'Retrievals por segundo vs errores vs fallback topK. `degraded > 0` = reranker caído.',
        normal: 'Requests positivos. Errors/degraded ≈ 0.',
      },
    ),
  );
  panels.push(
    timeseries(
      'RAG pool vs kept (averages)',
      [
        { expr: 'rag_avg_kept_per_run', legend: 'avg_kept {{component}}' },
        { expr: 'rag_avg_pool_per_run', legend: 'avg_pool {{component}}' },
        { expr: 'rag_avg_pool_to_kept_ratio', legend: 'pool/kept {{component}}' },
      ],
      y, 12, 12, 7, 'short',
      {
        description: 'Calidad RAG: avg docs kept vs avg pool candidates. Si kept cae y pool estable ⇒ reranker descarta demasiado.',
        normal: 'kept 1–5, pool 5–30, ratio 3–15.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'OCR images',
      [{ expr: 'rate(gratia_extraction_ocr_images_total[5m])', legend: '{{status}} {{component}}' }],
      y, 0, 12, 7, 'ops',
      {
        description: 'Imágenes OCR procesadas (ok/error/skipped).',
        normal: 'ok dominante; error < 5%; skipped cuando se evita por coste.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Tika extraction duration & errors',
      [
        { expr: 'rate(gratia_tika_extraction_duration_seconds_sum[5m]) / clamp_min(rate(gratia_tika_extraction_duration_seconds_count[5m]), 1e-9)', legend: 'avg_s {{component}}' },
        { expr: 'rate(gratia_tika_extraction_errors_total[5m])', legend: 'errors/s {{component}}' },
      ],
      y, 12, 12, 7, 's',
      {
        description: 'Latencia media y errores Tika. Tika down ⇒ errors/s en rampa y avg_s >30s.',
        normal: 'avg_s <10s, errors/s ≈ 0.',
      },
    ),
  );
  y += 7;

  panels.push(row('Agents, tokens, chat, context, graph, eval', y));
  y += 1;
  panels.push(
    timeseries(
      'Agent runs',
      [{ expr: 'sum by (status) (rate(gratia_agent_runs_total[5m]))', legend: '{{status}}' }],
      y, 0, 8, 7, 'ops',
      {
        description: 'Runs de agente por status. Si `failed` > 10% de `completed` investigar logs de supervisor.',
        normal: 'completed >> failed (idealmente 0).',
      },
    ),
  );
  panels.push(
    timeseries(
      'LLM tokens',
      [{ expr: 'sum by (direction) (rate(gratia_llm_tokens_total[5m]))', legend: '{{direction}}' }],
      y, 8, 8, 7, 'ops',
      {
        description: 'Tokens/segundo por dirección (in/out). Subida sostenida = carga útil o job pesado.',
        normal: 'Variable. Plan FinOps: docs/PLAN_FINOPS_TOKEN_QUOTAS.md.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Chat messages',
      [{ expr: 'sum by (role) (rate(gratia_chat_messages_total[5m]))', legend: '{{role}}' }],
      y, 16, 8, 7, 'ops',
      {
        description: 'Mensajes de chat persistidos por role.',
        normal: 'assistant ≈ user. Assistant < user indica errores en el run.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'Context policy',
      [
        { expr: 'rate(context_policy_truncated_tool_results_total[5m])', legend: 'trunc_tool' },
        { expr: 'rate(context_policy_pruned_tool_rounds_total[5m])', legend: 'prune' },
        { expr: 'rate(context_policy_rag_truncated_total[5m])', legend: 'trunc_rag' },
        { expr: 'rate(context_policy_summaries_total[5m])', legend: 'summary {{mode}}' },
        { expr: 'rate(context_policy_tools_expanded_total[5m])', legend: 'tools_expanded' },
      ],
      y, 0, 12, 7, 'ops',
      {
        description: 'Presión de contexto: truncates, prune, summaries. Subida de truncates = prompts enormes recurrentes.',
        normal: 'Truncates puntuales. Summaries al activar summarize_when_messages_gt.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Graph extraction & mutations',
      [
        { expr: 'rate(graph_extraction_jobs_total[5m])', legend: 'extract {{outcome}}' },
        { expr: 'rate(graph_mutations_applied_total[5m])', legend: 'mutations_ok' },
        { expr: 'rate(graph_mutations_failed_total[5m])', legend: 'mutations_fail' },
        { expr: 'rate(graph_extraction_tokens_total[5m])', legend: 'extract_tok {{dir}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Extracción de entidades y mutaciones del grafo de conocimiento.',
        normal: 'ok dominante; mutations_fail <1%.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'Eval runs & cases',
      [
        { expr: 'rate(gratiamesh_eval_runs_total[5m])', legend: 'runs {{status}}' },
        { expr: 'rate(gratiamesh_eval_cases_total[5m])', legend: 'cases {{result}}' },
      ],
      y, 0, 12, 7, 'ops',
      {
        description: 'Runs y cases de eval por status/resultado.',
        normal: 'passed >> failed.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Guardrail blocks (platform pulse)',
      [{ expr: 'rate(gratiamesh_guardrail_blocks_total[5m])', legend: '{{kind}} {{subject}}' }],
      y, 12, 12, 7, 'ops',
      {
        description: 'Bloqueos por guardrail (spend_cap, max_retries, quota, citation).',
        normal: 'Bloqueos ocasionales por cuota.',
      },
    ),
  );

  return dashboard(
    'GratiaMesh / Overview',
    'gratiamesh-overview',
    'Platform pulse: process, DB pool, HTTP, jobs, RAG, agents, tokens, context, graph, eval.',
    panels,
    OVERVIEW_BANNER,
  );
}

function buildCiso() {
  nextId = 1;
  let y = 3;
  const panels = [];

  panels.push(row('Guardrails & abuse signals', y));
  y += 1;
  panels.push(
    stat(
      'Blocks (sum)',
      'sum(gratiamesh_guardrail_blocks_sum) or vector(0)',
      y, 0, 6, 'short',
      {
        description: 'Total de bloqueos por guardrail desde el arranque del proceso.',
        normal: 'Sube con casos reales. Spikes aislados esperados.',
      },
    ),
  );
  panels.push(
    stat(
      'Quota blocks',
      'sum(gratiamesh_guardrail_blocks_total{kind="token_quota"}) or vector(0)',
      y, 6, 6, 'short',
      {
        description: 'Bloqueos por cuota de tokens. Subida = alguien supera la cuota configurada.',
        normal: 'Puntuales por usuario. Ola sostenida = revisar defaults de quota.',
      },
    ),
  );
  panels.push(
    stat(
      'Spend-cap blocks',
      'sum(gratiamesh_guardrail_blocks_total{kind="spend_cap"}) or vector(0)',
      y, 12, 6, 'short',
      {
        description: 'Runs abortados por `run_budget.spend_cap`. Cada uno es un agente que intentó gastar más.',
        normal: 'Eventos puntuales por agente.',
      },
    ),
  );
  panels.push(
    stat(
      'Doom-loop detections',
      'sum(gratiamesh_agent_doomloop_detected_total) or vector(0)',
      y, 18, 6, 'short',
      {
        description: 'Detecciones de doom-loop (mismo tool+args N veces). Son **soft-warn** (result sintético, no hard stop).',
        normal: '0 o muy bajo. Subida sostenida = bug o prompt mal configurado.',
        thresholds: { warn: 1, crit: 10 },
      },
    ),
  );
  y += 4;
  panels.push(
    timeseries(
      'Guardrail blocks by kind',
      [{ expr: 'sum by (kind) (rate(gratiamesh_guardrail_blocks_total[5m]))', legend: '{{kind}}' }],
      y, 0, 12, 8, 'ops',
      {
        description: 'Tasa de bloqueos por tipo.',
        normal: 'Predomina quota/spend_cap en regimen.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Quota blocks by subject',
      [{ expr: 'sum by (subject) (rate(gratiamesh_guardrail_blocks_total{kind="token_quota"}[5m]))', legend: '{{subject}}' }],
      y, 12, 12, 8, 'ops',
      {
        description: 'Cuotas bloqueadas por subject (user/agent/llm).',
        normal: 'Mezcla saludable de user/agent.',
      },
    ),
  );
  y += 8;
  panels.push(
    timeseries(
      'Doom-loop rate',
      [{ expr: 'rate(gratiamesh_agent_doomloop_detected_total[5m])', legend: 'doomloop {{component}}' }],
      y, 0, 12, 7, 'ops',
      {
        description: 'Tasa de doom-loop por componente.',
        normal: '0 o esporádico.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Citation / max_retries blocks',
      [{ expr: 'rate(gratiamesh_guardrail_blocks_total{kind=~"require_rag_citation|max_retries"}[5m])', legend: '{{kind}}' }],
      y, 12, 12, 7, 'ops',
      {
        description: 'Bloqueos por citación RAG requerida o por `max_retries`.',
        normal: 'Ocasionales en agentes con guardrails estrictos.',
      },
    ),
  );
  y += 7;

  panels.push(row('Knowledge integrity & context pressure', y));
  y += 1;
  panels.push(
    timeseries(
      'RAG errors & degraded',
      [
        { expr: 'rate(rag_retrieval_errors_total[5m])', legend: 'retrieval_err' },
        { expr: 'rate(rag_reranker_errors_total[5m])', legend: 'rerank_err' },
        { expr: 'rate(rag_reranker_degraded_total[5m])', legend: 'degraded' },
      ],
      y, 0, 12, 7, 'ops',
      {
        description: 'Errores y fallback del pipeline RAG. Degraded alto = reranker (Cohere) caído.',
        normal: 'Cerca de 0. Cohere key ausente ⇒ rerank_err alto.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Context truncates / prune / summaries',
      [
        { expr: 'rate(context_policy_truncated_tool_results_total[5m])', legend: 'trunc_tool' },
        { expr: 'rate(context_policy_rag_truncated_total[5m])', legend: 'trunc_rag' },
        { expr: 'rate(context_policy_pruned_tool_rounds_total[5m])', legend: 'prune' },
        { expr: 'rate(context_policy_summaries_total[5m])', legend: 'summary {{mode}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Presión de contexto. Subida de `trunc_tool` = tool results enormes recurrentes (potencial exploit o bug).',
        normal: 'Truncates puntuales.',
      },
    ),
  );
  y += 7;

  panels.push(row('Quality & ops integrity', y));
  y += 1;
  panels.push(
    timeseries(
      'Eval failures',
      [
        { expr: 'rate(gratiamesh_eval_runs_total{status="failed"}[5m])', legend: 'runs_failed' },
        { expr: 'rate(gratiamesh_eval_cases_total{result="failed"}[5m])', legend: 'cases_failed' },
      ],
      y, 0, 12, 7, 'ops',
      {
        description: 'Runs y cases de eval fallidos. Subida = regresión de calidad.',
        normal: 'Bajo. >10% de cases fallidos = revisar jueces o modelo.',
      },
    ),
  );
  panels.push(
    timeseries(
      'HTTP 4xx/5xx & failed jobs',
      [
        { expr: 'sum(rate(gratia_http_requests_total{status=~"4..|5.."}[5m])) by (status)', legend: 'http {{status}}' },
        { expr: 'sum by (error_kind) (rate(gratia_failed_jobs_total[5m]))', legend: 'job {{error_kind}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Errores HTTP por clase y errores de jobs por error_kind.',
        normal: '4xx puntuales (auth). 5xx sostenido = alerta.',
      },
    ),
  );

  return dashboard(
    'GratiaMesh / CISO',
    'gratiamesh-ciso',
    'Guardrails, doom-loop, RAG degraded, context pressure, eval fails, HTTP errors.',
    panels,
    CISO_BANNER,
  );
}

function buildFinops() {
  nextId = 1;
  let y = 3;
  const panels = [];

  panels.push(row('Token spend (Prometheus)', y));
  y += 1;
  panels.push(
    stat(
      'Token rate (in+out)',
      'sum(rate(gratia_llm_tokens_total[5m])) or vector(0)',
      y, 0, 6, 'ops',
      {
        description: 'Tokens/segundo totales (in+out) por todo el cluster.',
        normal: 'Variable. Definir SLO por tenant.',
      },
    ),
  );
  panels.push(
    stat(
      'Tokens in/s',
      'sum(rate(gratia_llm_tokens_total{direction="in"}[5m])) or vector(0)',
      y, 6, 6, 'ops',
      {
        description: 'Tokens de prompt por segundo.',
        normal: 'Variable. In suele ser > out en chat.',
      },
    ),
  );
  panels.push(
    stat(
      'Tokens out/s',
      'sum(rate(gratia_llm_tokens_total{direction="out"}[5m])) or vector(0)',
      y, 12, 6, 'ops',
      {
        description: 'Tokens de completion por segundo.',
        normal: 'Variable. Spikes en evals grandes.',
      },
    ),
  );
  panels.push(
    stat(
      'Quota blocks',
      'sum(rate(gratiamesh_guardrail_blocks_total{kind="token_quota"}[5m])) or vector(0)',
      y, 18, 6, 'ops',
      {
        description: 'Tasa de bloqueos por cuota de tokens.',
        normal: 'Puntual. Subida sostenida = alerta de presupuesto.',
        thresholds: { warn: 0.05, crit: 0.2 },
      },
    ),
  );
  y += 4;
  panels.push(
    timeseries(
      'Tokens by direction',
      [{ expr: 'sum by (direction) (rate(gratia_llm_tokens_total[5m]))', legend: '{{direction}}' }],
      y, 0, 12, 8, 'ops',
      {
        description: 'Tokens por dirección. out << in es lo normal en chat; en eval o graph extract suele invertirse.',
        normal: 'In > out en chat; out > in en evals/graph.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Tokens by model (top)',
      [{ expr: 'topk(10, sum by (model) (rate(gratia_llm_tokens_total[5m])))', legend: '{{model}}' }],
      y, 12, 12, 8, 'ops',
      {
        description: 'Top 10 modelos por consumo.',
        normal: 'Variable. Refleja catálogo activo.',
      },
    ),
  );
  y += 8;
  panels.push(
    timeseries(
      'Quota blocks by subject',
      [{ expr: 'sum by (subject) (rate(gratiamesh_guardrail_blocks_total{kind="token_quota"}[5m]))', legend: '{{subject}}' }],
      y, 0, 12, 7, 'ops',
      {
        description: 'Cuotas bloqueadas por subject (user/agent/llm).',
        normal: 'Mezcla. Sobre-subject=user = revisar defaults.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Spend-cap & agent runs',
      [
        { expr: 'rate(gratiamesh_guardrail_blocks_total{kind="spend_cap"}[5m])', legend: 'spend_cap' },
        { expr: 'sum by (status) (rate(gratia_agent_runs_total[5m]))', legend: 'runs {{status}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Spend-cap blocks vs runs. Subida simultánea = muchos agentes topando run_budget.',
        normal: 'Spend-cap bajo.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'Graph extraction tokens (hidden cost)',
      [{ expr: 'rate(graph_extraction_tokens_total[5m])', legend: '{{dir}}' }],
      y, 0, 12, 7, 'ops',
      {
        description: 'Tokens consumidos por entity extraction del grafo. Coste oculto típico.',
        normal: 'Bajo. Spikes al reindexar corpus grandes.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Chat message volume (proxy)',
      [{ expr: 'sum by (role) (rate(gratia_chat_messages_total[5m]))', legend: '{{role}}' }],
      y, 12, 12, 7, 'ops',
      {
        description: 'Mensajes de chat persistidos. Proxy de carga.',
        normal: 'user ≈ assistant.',
      },
    ),
  );

  return dashboard(
    'GratiaMesh / FinOps',
    'gratiamesh-finops',
    'Token rates, quota/spend-cap blocks, model attribution (Prom). PG rollups arrive with F3.',
    panels,
    FINOPS_BANNER,
  );
}

function buildEducation() {
  nextId = 1;
  let y = 3;
  const panels = [];

  panels.push(row('Pedagogical quotas & cutoffs', y));
  y += 1;
  panels.push(
    stat(
      'User quota blocks',
      'sum(gratiamesh_guardrail_blocks_total{kind="token_quota",subject="user"}) or vector(0)',
      y, 0, 8, 'short',
      {
        description: 'Bloqueos por cuota a usuarios (alumnos/docentes).',
        normal: 'Ocasional. Subida sostenida = ajustar quota pedagógica.',
      },
    ),
  );
  panels.push(
    stat(
      'Agent quota blocks',
      'sum(gratiamesh_guardrail_blocks_total{kind="token_quota",subject="agent"}) or vector(0)',
      y, 8, 8, 'short',
      {
        description: 'Bloqueos por cuota a nivel de agente.',
        normal: 'Ocasional. Subida = agente consumido en un aula.',
      },
    ),
  );
  panels.push(
    stat(
      'Spend-cap / max_retries',
      'sum(gratiamesh_guardrail_blocks_total{kind=~"spend_cap|max_retries"}) or vector(0)',
      y, 16, 8, 'short',
      {
        description: 'Runs abortados por gasto o reintentos. Cada uno es una sesión didáctica cortada.',
        normal: 'Puntual. Subida en una clase = revisar agente/actividad.',
      },
    ),
  );
  y += 4;
  panels.push(
    timeseries(
      'Quota blocks (user vs agent)',
      [
        { expr: 'rate(gratiamesh_guardrail_blocks_total{kind="token_quota",subject="user"}[5m])', legend: 'user' },
        { expr: 'rate(gratiamesh_guardrail_blocks_total{kind="token_quota",subject="agent"}[5m])', legend: 'agent' },
      ],
      y, 0, 12, 8, 'ops',
      {
        description: 'Comparativa de bloqueos por subject en aulas.',
        normal: 'user >= agent en aulas grandes.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Runs cut off (spend_cap / max_retries / doomloop)',
      [
        { expr: 'rate(gratiamesh_guardrail_blocks_total{kind="spend_cap"}[5m])', legend: 'spend_cap' },
        { expr: 'rate(gratiamesh_guardrail_blocks_total{kind="max_retries"}[5m])', legend: 'max_retries' },
        { expr: 'rate(gratiamesh_agent_doomloop_detected_total[5m])', legend: 'doomloop' },
      ],
      y, 12, 12, 8, 'ops',
      {
        description: 'Causas de corte de runs en aulas.',
        normal: 'Casi 0. Subida = prompt/problema de la sesión.',
      },
    ),
  );
  y += 8;
  panels.push(
    timeseries(
      'Token usage (classroom load)',
      [{ expr: 'sum by (direction) (rate(gratia_llm_tokens_total[5m]))', legend: '{{direction}}' }],
      y, 0, 12, 7, 'ops',
      {
        description: 'Carga de tokens en aula.',
        normal: 'Variable según actividad.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Context pressure (long prompts)',
      [
        { expr: 'rate(context_policy_truncated_tool_results_total[5m])', legend: 'trunc_tool' },
        { expr: 'rate(context_policy_rag_truncated_total[5m])', legend: 'trunc_rag' },
        { expr: 'rate(context_policy_summaries_total[5m])', legend: 'summary {{mode}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Prompts largos recurrentes en aula.',
        normal: 'Truncates puntuales. Spikes en actividades con muchos adjuntos.',
      },
    ),
  );

  return dashboard(
    'GratiaMesh / Education',
    'gratiamesh-education',
    'Pedagogical quotas, run cutoffs, classroom token load, context pressure.',
    panels,
    EDUCATION_BANNER,
  );
}

function writeDash(name, obj) {
  const p = path.join(outDir, name);
  fs.writeFileSync(p, JSON.stringify(obj, null, 2) + '\n');
  const total = obj.panels.length;
  console.log('wrote', p, 'panels=', total);
}

fs.mkdirSync(outDir, { recursive: true });
writeDash('overview.json', buildOverview());
writeDash('ciso.json', buildCiso());
writeDash('finops.json', buildFinops());
writeDash('education.json', buildEducation());

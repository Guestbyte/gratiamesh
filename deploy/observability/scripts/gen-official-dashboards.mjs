#!/usr/bin/env node
/**
 * Generate Official Grafana dashboard JSON (Prometheus + GratiaMesh PG RO).
 *
 * Each stat panel accepts an opts bag with:
 *   - description: short plain-text shown on hover ("para qué / rango normal").
 *   - normal:      "normal range" annotation (appended to description).
 *   - thresholds:  { warn:number, crit:number, mode?:'absolute'|'percent' }
 *
 * Each timeseries accepts:
 *   - description, normal, unit.
 *
 * PG panels (uid gratiamesh-pg) query gratia_metrics.* views (migration 00082).
 *
 * A Markdown "banner" panel is prepended with the dashboard "how to read".
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const outDir = path.resolve(__dirname, '../dashboards');
const DS = { type: 'prometheus', uid: 'prometheus' };
const DSPG = { type: 'grafana-postgresql-datasource', uid: 'gratiamesh-pg' };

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

function helpText(description, normal) {
  return [description, normal ? `**Normal:** ${normal}` : ''].filter(Boolean).join('\n\n');
}

function stat(title, expr, y, x, w = 6, unit = 'none', opts = {}) {
  const { description = '', normal = '', thresholds, decimals, colorMode = 'value' } = opts;
  const help = helpText(description, normal);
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
  const { description = '', normal = '', bars = false } = opts;
  const help = helpText(description, normal);
  const custom = {
    drawStyle: bars ? 'bars' : 'line',
    lineWidth: 1,
    fillOpacity: bars ? 80 : 10,
    showPoints: 'never',
    spanNulls: false,
  };
  if (bars) custom.stacking = { mode: 'normal', group: 'A' };
  return {
    datasource: DS,
    type: 'timeseries',
    title,
    id: id(),
    gridPos: { h, w, x, y },
    description: help || undefined,
    fieldConfig: {
      defaults: {
        custom,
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

function sqlTarget(rawSql, format = 'table', refId = 'A') {
  return {
    datasource: DSPG,
    editorMode: 'code',
    format,
    rawQuery: true,
    rawSql,
    refId,
  };
}

function sqlStat(title, rawSql, y, x, w = 6, unit = 'none', opts = {}) {
  const { description = '', normal = '', thresholds, decimals, colorMode = 'value' } = opts;
  const help = helpText(description, normal);
  const steps = [{ color: COLOR.green, value: null }];
  if (thresholds && typeof thresholds.warn === 'number') {
    steps.push({ color: COLOR.yellow, value: thresholds.warn });
  }
  if (thresholds && typeof thresholds.crit === 'number') {
    steps.push({ color: COLOR.red, value: thresholds.crit });
  }
  return {
    datasource: DSPG,
    type: 'stat',
    title,
    id: id(),
    gridPos: { h: 4, w, x, y },
    description: help || undefined,
    fieldConfig: {
      defaults: {
        mappings: [],
        thresholds: { mode: 'absolute', steps },
        unit,
        decimals: typeof decimals === 'number' ? decimals : undefined,
      },
      overrides: [],
    },
    options: {
      colorMode,
      graphMode: 'none',
      justifyMode: 'auto',
      orientation: 'auto',
      reduceOptions: { calcs: ['lastNotNull'], fields: '', values: false },
      textMode: 'auto',
    },
    targets: [sqlTarget(rawSql, 'table')],
  };
}

function sqlTimeseries(title, rawSql, y, x = 0, w = 12, h = 7, unit = 'none', opts = {}) {
  const { description = '', normal = '' } = opts;
  const help = helpText(description, normal);
  return {
    datasource: DSPG,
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
    targets: [sqlTarget(rawSql, 'time_series')],
  };
}

function sqlTable(title, rawSql, y, x = 0, w = 12, h = 8, opts = {}) {
  const { description = '', normal = '' } = opts;
  const help = helpText(description, normal);
  return {
    datasource: DSPG,
    type: 'table',
    title,
    id: id(),
    gridPos: { h, w, x, y },
    description: help || undefined,
    fieldConfig: { defaults: {}, overrides: [] },
    options: {
      showHeader: true,
      cellHeight: 'sm',
      footer: { show: false },
    },
    targets: [sqlTarget(rawSql, 'table')],
  };
}

function dashboard(title, uid, description, panels, banner_md, opts = {}) {
  const { templatingList = [], timeFrom = 'now-6h', bannerH = 3 } = opts;
  const finalPanels = banner_md ? [banner(banner_md, 0, bannerH)] : [];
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
    templating: { list: templatingList },
    time: { from: timeFrom, to: 'now' },
    timepicker: {},
    timezone: 'browser',
    title,
    uid,
    version: Math.floor(Date.now() / 1000),
  };
}

/** Grafana variable filter: All → allValue `__all__`; else UUID from catalog.
 *  Quote explicitly — `:sqlstring` is not applied reliably by grafana-postgresql-datasource
 *  and leaves bare `__all__` → Postgres error "column __all__ does not exist". */
function agentClause(column = 'agent_id') {
  // eslint-disable-next-line no-template-curly-in-string
  return "('${agent}' = '__all__' OR " + column + "::text = '${agent}')";
}

function agentVariable() {
  return {
    name: 'agent',
    label: 'Agent',
    type: 'query',
    datasource: DSPG,
    query: `SELECT id::text AS __value, indicator || ' — ' || name AS __text
            FROM gratia_metrics.v_agents_catalog
            ORDER BY indicator`,
    definition: `SELECT id::text AS __value, indicator || ' — ' || name AS __text
            FROM gratia_metrics.v_agents_catalog
            ORDER BY indicator`,
    refresh: 1,
    includeAll: true,
    allValue: '__all__',
    multi: false,
    sort: 1,
    regex: '',
    skipUrlSync: false,
    current: {},
  };
}

const OVERVIEW_BANNER = `## How to read — GratiaMesh / Overview

Pulse del proceso API (Prometheus) + negocio en Postgres (\`gratia_metrics\`). El proxy TLS está en el dashboard **Caddy** (CPU, RAM, latencia vista por el cliente).

- Verde = rango cómodo en el host de prueba (~2 vCPU). Amarillo = acercándose a la cola medida. Rojo = host saturado o fallo.
- **Latencia alta con 5xx = 0** es cola, no caída. En la VPS OVH, 100 VU quedó en p95 ~0,36 s; 500 VU en p95 ~1,2 s y p99 ~4 s, con **0% de errores HTTP**.
- **5xx sostenido** o \`empty_acquire\` subiendo es el fallo real. El pool en Compose de la VPS es **48** conexiones: el color usa acquired/max, no un tope fijo de 30.
- Rango útil tras una prueba de carga: **Last 1 hour**. Las tasas usan ventana de **5 minutos** (el scrape es 30 s).`;

const CISO_BANNER = `## How to read — GratiaMesh / Security & Audit (avatar B)

Guardrails / doom-loop / RAG (Prometheus) + **audit trail** (PG \`v_audit_*\`, sin email/detail/PII).

- 🟢 Bloqueos esperados. 🟡 Acumulación. 🔴 Ola de bloques / doom-loop / audit spike.
- Empieza por \`rbac.denied\` y volumen audit; drill-down fino sigue en \`gm_audit_search\`.`;

const FINOPS_BANNER = `## How to read — GratiaMesh / FinOps (avatar C)

Rates en vivo (Prometheus) + **rollups de gasto** (PG \`v_usage_*\`).

- Prom = tokens/s y quota blocks ahora.
- PG = tokens/día, top agents/users (attribution de negocio).
- Anomaly ROI fino = F8 (aún pendiente).`;

const EDUCATION_BANNER = `## How to read — GratiaMesh / Education (avatar D/G)

Cuotas pedagógicas (Prom) + **consumo por usuario** (PG) para carga de aula.

- 🟢 Bloqueos esperados. 🟡 Bloqueos creciendo en subject=user. 🔴 Muchos alumnos cortados.`;

const DATA_ENGINEER_BANNER = `## How to read — GratiaMesh / Data Engineer

Ingesta/sync + tamaño PG/S3 (Prom gauges) + **inventario knowledge / jobs** (PG).

- Empieza por coverage embeddings + DB/S3 size + tabla knowledge health.
- Jobs ingest fallidos: cruza Prom counters con \`v_jobs_status\`.
- Data products / stale SLO / DuckDB: aplazados.`;

const AGENT_BANNER = `## How to read — GratiaMesh / Agent

Vista **por agente** (PG \`gratia_metrics\`) + **PublicOps** (sandboxes / MCP).

- \`All\` = todos los agentes; elige uno para drill-down.
- Tokens/requests: \`usage_log\`; runs: \`agent_runs\`; tools/MCP: \`tool_invocations\`.
- Sandboxes + latencia MCP p95 = cold start / salud del canal público (UC-07).
- Sin prompts, bodies de chat ni args de tools.`;

function buildOverview() {
  nextId = 1;
  let y = 5; // banner occupies 0..4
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
      'DB pool used',
      'max(gratia_dbpool_acquired_conns) / clamp_min(max(gratia_dbpool_max_conns), 1)',
      y, 20, 4, 'percentunit',
      {
        description: 'Conexiones en uso dividido por el máximo del pool (acquired / max). El número absoluto cambia si subes GRATIA_DB_POOL_MAX_CONNS (48 en la VPS de prueba).',
        normal: 'bajo 70%. Rojo desde 90%: el camino de escritura de chat llena el pool antes de devolver 5xx.',
        thresholds: { warn: 0.7, crit: 0.9 },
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
        description: 'Percentil 95 de la duración HTTP medida en el proceso API (no incluye TLS de Caddy). Crece con la cola de CPU; no implica 5xx.',
        normal: 'en la VPS de 2 vCPU, verde bajo 0,4 s (banda de 100 VU). Rojo por encima de 1,2 s: misma zona que 500 VU (p95 ~1,2 s, 0% errores). El fallo es el panel de 5xx, no este.',
        thresholds: { warn: 0.4, crit: 1.2 },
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
      [{ expr: 'sum by (class) (label_replace(rate(gratia_http_requests_total[5m]), "class", "${1}xx", "status", "(\\d)\\d\\d"))', legend: '{{class}}' }],
      y, 0, 12, 7, 'reqps',
      {
        description: 'Peticiones por segundo agrupadas en 2xx, 3xx, 4xx y 5xx. Un 429 cae en 4xx y solo aparece si GRATIA_RATE_LIMIT_ENABLED=true.',
        normal: '2xx domina. 4xx sueltos en login. 5xx sostenido = investigar; las pruebas hasta 500 VU se quedaron en cero.',
        bars: true,
      },
    ),
  );
  panels.push(
    timeseries(
      'HTTP latency p50 / p95 / p99',
      [
        { expr: 'histogram_quantile(0.50, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le))', legend: 'p50' },
        { expr: 'histogram_quantile(0.95, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le))', legend: 'p95' },
        { expr: 'histogram_quantile(0.99, sum(rate(gratia_http_duration_seconds_bucket[5m])) by (le))', legend: 'p99' },
      ],
      y, 12, 12, 7, 's',
      {
        description: 'Cola de la API. p50 es la petición típica; p95 la lenta habitual; p99 la cola cuando los dos núcleos están llenos.',
        normal: 'en la VPS de prueba, p50 bajo 0,2 s y p95 bajo 0,4 s en carga moderada. En 500 VU, p99 ~4 s seguía con 0% de errores: p99 alto es saturación, no caída.',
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

  y += 7;
  panels.push(row('Business (Postgres)', y));
  y += 1;
  panels.push(
    sqlStat(
      'Tokens today (PG)',
      `SELECT coalesce(sum(tokens_total),0)::bigint AS value
       FROM gratia_metrics.v_usage_tokens_by_day
       WHERE day = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date`,
      y, 0, 6, 'short',
      { description: 'Tokens in+out hoy (UTC) desde usage_log.', normal: 'Variable por tenant.' },
    ),
  );
  panels.push(
    sqlStat(
      'Requests today (PG)',
      `SELECT coalesce(sum(requests),0)::bigint AS value
       FROM gratia_metrics.v_usage_tokens_by_day
       WHERE day = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date`,
      y, 6, 6, 'short',
      { description: 'Filas usage_log hoy (UTC).', normal: 'Correlaciona con RPS Prom.' },
    ),
  );
  panels.push(
    sqlStat(
      'Jobs pending/running (PG)',
      `SELECT coalesce(sum(jobs),0)::bigint AS value
       FROM gratia_metrics.v_jobs_status
       WHERE status IN ('pending','running')`,
      y, 12, 6, 'short',
      {
        description: 'Cola real en background_jobs.',
        normal: '<50 idle. >50 = JobsPendingHigh.',
        thresholds: { warn: 50, crit: 200 },
      },
    ),
  );
  panels.push(
    sqlStat(
      'Alert firings 7d (PG)',
      `SELECT coalesce(sum(firings),0)::bigint AS value
       FROM gratia_metrics.v_alert_firings_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7`,
      y, 18, 6, 'short',
      { description: 'Firings SMTP/producto (no Grafana alerts).', normal: 'Bajo salvo eval/soft-warn.' },
    ),
  );
  y += 4;
  panels.push(
    sqlTimeseries(
      'Tokens per day (PG)',
      `SELECT day AS time, tokens_total AS "tokens"
       FROM gratia_metrics.v_usage_tokens_by_day
       WHERE day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       ORDER BY 1`,
      y, 0, 12, 8, 'short',
      { description: 'Gasto diario desde usage_log.', normal: 'Crecimiento suave.' },
    ),
  );
  panels.push(
    sqlTable(
      'Jobs by status/kind (PG)',
      `SELECT status, kind, jobs
       FROM gratia_metrics.v_jobs_status
       ORDER BY jobs DESC
       LIMIT 30`,
      y, 12, 12, 8,
      { description: 'Inventario background_jobs.', normal: 'pending/running bajos.' },
    ),
  );
  y += 8;
  panels.push(
    sqlStat(
      'Agent channels enabled (PG)',
      `SELECT coalesce(sum(enabled),0)::bigint AS value FROM gratia_metrics.v_agent_channels_by_kind`,
      y, 0, 6, 'short',
      {
        description: 'agent_channels enabled (api ch_* + web_embed).',
        normal: 'Coincide con inventario en ficha agente.',
      },
    ),
  );
  panels.push(
    sqlTable(
      'Agent channels by kind (PG)',
      `SELECT kind, total, enabled, used_ever FROM gratia_metrics.v_agent_channels_by_kind ORDER BY kind`,
      y, 6, 18, 4,
      { description: 'Inventario por kind (api / web_embed).', normal: 'Sin secretos.' },
    ),
  );

  return dashboard(
    'GratiaMesh / Overview',
    'gratiamesh-overview',
    'Platform pulse: process, DB pool, HTTP, jobs, RAG, agents, tokens, context, graph, eval + PG business.',
    panels,
    OVERVIEW_BANNER,
    { bannerH: 5 },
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

  y += 7;
  panels.push(row('Audit volume (Postgres)', y));
  y += 1;
  panels.push(
    sqlStat(
      'Audit events 7d',
      `SELECT coalesce(sum(events),0)::bigint AS value
       FROM gratia_metrics.v_audit_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7`,
      y, 0, 8, 'short',
      { description: 'Conteo audit_events 7d (sin detail).', normal: 'Variable; spikes en mutaciones masivas.' },
    ),
  );
  panels.push(
    sqlStat(
      'rbac.denied 7d',
      `SELECT coalesce(sum(events),0)::bigint AS value
       FROM gratia_metrics.v_audit_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
         AND action = 'rbac.denied'`,
      y, 8, 8, 'short',
      {
        description: 'Denegaciones RBAC auditadas (sensibles).',
        normal: 'Bajo. Spike = sondeo o misconfig.',
        thresholds: { warn: 20, crit: 100 },
      },
    ),
  );
  panels.push(
    sqlStat(
      'Eval runs failed 14d',
      `SELECT count(*)::bigint AS value
       FROM gratia_metrics.v_eval_runs_summary
       WHERE status = 'failed'
         AND created_at >= now() - interval '14 days'`,
      y, 16, 8, 'short',
      { description: 'Eval runs fallidos (tabla summary).', normal: '0–pocos.' },
    ),
  );
  y += 4;
  panels.push(
    sqlTimeseries(
      'Audit events per day',
      `SELECT day AS time, sum(events) AS "events"
       FROM gratia_metrics.v_audit_daily
       WHERE day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       GROUP BY 1 ORDER BY 1`,
      y, 0, 12, 8, 'short',
      { description: 'Volumen diario de auditoría.', normal: 'Plano salvo cambios de config.' },
    ),
  );
  panels.push(
    sqlTimeseries(
      'rbac.denied per day',
      `SELECT day AS time, sum(events) AS "rbac.denied"
       FROM gratia_metrics.v_audit_daily
       WHERE action = 'rbac.denied'
         AND day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       GROUP BY 1 ORDER BY 1`,
      y, 12, 12, 8, 'short',
      {
        description: 'Denegaciones RBAC por día.',
        normal: 'Cerca de 0. Spike = sondeo o rol mal asignado.',
      },
    ),
  );
  y += 8;
  panels.push(
    sqlTable(
      'Audit by action (7d)',
      `SELECT action, resource_type, sum(events)::bigint AS events
       FROM gratia_metrics.v_audit_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
       GROUP BY 1, 2
       ORDER BY events DESC
       LIMIT 25`,
      y, 0, 12, 8,
      { description: 'Top actions — sin PII/detail.', normal: 'CRUD esperado.' },
    ),
  );
  panels.push(
    sqlTable(
      'Top actors (7d)',
      `SELECT actor_user_id::text AS actor_user_id, sum(events)::bigint AS events
       FROM gratia_metrics.v_audit_actor_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
         AND actor_user_id IS NOT NULL
       GROUP BY 1
       ORDER BY events DESC
       LIMIT 20`,
      y, 12, 12, 8,
      { description: 'Actores por UUID (sin email).', normal: 'Pocos admins concentran mutaciones.' },
    ),
  );
  y += 8;
  panels.push(
    sqlTable(
      'Sensitive mutations (7d)',
      `SELECT action, resource_type, sum(events)::bigint AS events
       FROM gratia_metrics.v_audit_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
         AND (
           action LIKE 'user.%' OR action LIKE 'rbac.%' OR action LIKE 'settings.%'
           OR action LIKE 'api_key.%' OR action LIKE 'group.%' OR action = 'rbac.denied'
         )
       GROUP BY 1, 2
       ORDER BY events DESC
       LIMIT 25`,
      y, 0, 12, 8,
      { description: 'Mutaciones sensibles + denies.', normal: 'Bajo fuera de onboarding.' },
    ),
  );
  panels.push(
    sqlTable(
      'Recent audit (safe)',
      `SELECT created_at, action, resource_type, resource_id, resource_name, actor_user_id::text AS actor_user_id
       FROM gratia_metrics.v_audit_recent_safe
       WHERE created_at BETWEEN $__timeFrom()::timestamptz AND $__timeTo()::timestamptz
       ORDER BY created_at DESC
       LIMIT 40`,
      y, 12, 12, 8,
      { description: 'Últimos eventos sin detail/summary/email.', normal: 'Coincide con cambios reales.' },
    ),
  );

  return dashboard(
    'GratiaMesh / Security & Audit',
    'gratiamesh-ciso',
    'Guardrails, doom-loop, RAG, HTTP errors + audit trail (PG, no PII).',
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

  y += 7;
  panels.push(row('Spend rollups (Postgres)', y));
  y += 1;
  panels.push(
    sqlTimeseries(
      'Tokens per day (in/out)',
      `SELECT day AS time, tokens_in AS "in", tokens_out AS "out"
       FROM gratia_metrics.v_usage_tokens_by_day
       WHERE day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       ORDER BY 1`,
      y, 0, 12, 8, 'short',
      { description: 'Rollup diario usage_log.', normal: 'in ≥ out en chat.' },
    ),
  );
  panels.push(
    sqlTable(
      'Top agents 7d (tokens)',
      `SELECT agent_id::text AS agent_id,
              sum(tokens_in + tokens_out)::bigint AS tokens,
              sum(requests)::bigint AS requests
       FROM gratia_metrics.v_usage_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
         AND agent_id IS NOT NULL
       GROUP BY 1
       ORDER BY tokens DESC
       LIMIT 15`,
      y, 12, 12, 8,
      { description: 'Attribution por agent_id.', normal: 'Pocos agentes concentran gasto.' },
    ),
  );
  y += 8;
  panels.push(
    sqlTable(
      'Top users 7d (tokens)',
      `SELECT user_id::text AS user_id,
              sum(tokens_in + tokens_out)::bigint AS tokens,
              sum(requests)::bigint AS requests
       FROM gratia_metrics.v_usage_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
       GROUP BY 1
       ORDER BY tokens DESC
       LIMIT 15`,
      y, 0, 12, 8,
      { description: 'Attribution por user_id (sin email).', normal: 'Distribución según tenant.' },
    ),
  );
  panels.push(
    sqlTable(
      'Top models 7d (tokens)',
      `SELECT model,
              sum(tokens_in + tokens_out)::bigint AS tokens,
              sum(requests)::bigint AS requests
       FROM gratia_metrics.v_usage_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
       GROUP BY 1
       ORDER BY tokens DESC
       LIMIT 15`,
      y, 12, 12, 8,
      { description: 'Modelos más caros en la ventana.', normal: 'Alineado con catálogo activo.' },
    ),
  );

  return dashboard(
    'GratiaMesh / FinOps',
    'gratiamesh-finops',
    'Token rates (Prom) + usage_log rollups (PG).',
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

  y += 7;
  panels.push(row('Classroom load (Postgres)', y));
  y += 1;
  panels.push(
    sqlTable(
      'Top users 7d (tokens)',
      `SELECT user_id::text AS user_id,
              sum(tokens_in + tokens_out)::bigint AS tokens,
              sum(requests)::bigint AS requests
       FROM gratia_metrics.v_usage_daily
       WHERE day >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date - 7
       GROUP BY 1
       ORDER BY tokens DESC
       LIMIT 20`,
      y, 0, 12, 8,
      { description: 'Carga por alumno/docente (user_id).', normal: 'Sin outliers extremos.' },
    ),
  );
  panels.push(
    sqlTimeseries(
      'Tokens per day (classroom)',
      `SELECT day AS time, tokens_total AS "tokens"
       FROM gratia_metrics.v_usage_tokens_by_day
       WHERE day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       ORDER BY 1`,
      y, 12, 12, 8, 'short',
      { description: 'Consumo diario total (proxy de carga aula).', normal: 'Picos en horario lectivo.' },
    ),
  );

  return dashboard(
    'GratiaMesh / Education',
    'gratiamesh-education',
    'Pedagogical quotas, run cutoffs, classroom token load (Prom+PG).',
    panels,
    EDUCATION_BANNER,
  );
}

function buildDataEngineer() {
  nextId = 1;
  let y = 3;
  const panels = [];

  panels.push(row('Scorecard', y));
  y += 1;
  panels.push(
    stat('Knowledge ready', 'sum(gratia_knowledge_collections{status="ready"}) or vector(0)', y, 0, 3, 'short', {
      description: 'Colecciones knowledge en status=ready.',
      normal: 'Mayoría ready en régimen.',
    }),
  );
  panels.push(
    stat('Knowledge total', 'sum(gratia_knowledge_collections) or vector(0)', y, 3, 3, 'short', {
      description: 'Total de colecciones knowledge.',
      normal: 'Informativo.',
    }),
  );
  panels.push(
    stat('Embedding coverage', 'max(gratia_knowledge_embedding_coverage) or vector(0)', y, 6, 3, 'percentunit', {
      description: 'embeddings/chunks. Bajo ⇒ reindex pendiente o embedder caído. Objetivo ≥0.95; crítico <0.85.',
      normal: '≥0.95',
    }),
  );
  panels.push(
    stat('Chunks', 'max(gratia_knowledge_chunks_total) or vector(0)', y, 9, 3, 'short', {
      description: 'Filas en knowledge_chunks.',
      normal: 'Crece con corpus.',
    }),
  );
  panels.push(
    stat('DB size', 'max(gratia_pg_database_bytes) or vector(0)', y, 12, 3, 'bytes', {
      description: 'pg_database_size(current_database()).',
      normal: 'Tendencia lenta. Spikes = ingest masivo o bloat.',
      thresholds: { warn: 10737418240, crit: 32212254720 },
    }),
  );
  panels.push(
    stat('S3 bytes', 'sum(gratia_s3_bytes) or vector(0)', y, 15, 3, 'bytes', {
      description: 'Bytes muestreados en el bucket knowledge por defecto (cap max_objects).',
      normal: 'Crece con docs. truncated=1 ⇒ muestra incompleta.',
    }),
  );
  panels.push(
    stat('S3 objects', 'sum(gratia_s3_objects) or vector(0)', y, 18, 3, 'short', {
      description: 'Objetos muestreados en bucket knowledge.',
      normal: 'Informativo.',
    }),
  );
  panels.push(
    stat(
      'Ingest fail/s',
      'sum(rate(gratia_failed_jobs_total{kind=~"Ingest.*|Sync.*|Reindex.*|ExtractEntities.*|Discover.*"}[5m])) or vector(0)',
      y, 21, 3, 'ops',
      {
        description: 'Tasa de jobs de datos a DLQ.',
        normal: '0',
        thresholds: { warn: 0.01, crit: 0.1 },
      },
    ),
  );
  y += 4;

  panels.push(row('Capacity — PostgreSQL & object storage', y));
  y += 1;
  panels.push(
    timeseries(
      'PostgreSQL database size',
      [{ expr: 'gratia_pg_database_bytes', legend: 'db_bytes' }],
      y, 0, 12, 7, 'bytes',
      {
        description: 'Tamaño total de la DB. Señal primaria de capacity para Data Engineer.',
        normal: 'Crecimiento suave. Saltos = reindex/sync masivo.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Top relation sizes (gratia.*)',
      [{ expr: 'gratia_pg_relation_bytes', legend: '{{relation}}' }],
      y, 12, 12, 7, 'bytes',
      {
        description: 'Top tablas por pg_total_relation_size (chunks/embeddings suelen dominar).',
        normal: 'chunk_embeddings y knowledge_chunks lideran en corpus grandes.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'S3 knowledge bucket (sampled)',
      [
        { expr: 'gratia_s3_bytes', legend: 'bytes {{bucket}}' },
        { expr: 'gratia_s3_objects', legend: 'objects {{bucket}}' },
        { expr: 'gratia_s3_stats_truncated', legend: 'truncated {{bucket}}' },
      ],
      y, 0, 12, 7, 'bytes',
      {
        description: 'Stats S3/SeaweedFS del bucket default. truncated=1 si se alcanzó el tope de sample.',
        normal: 'bytes/objects crecen con ingest. truncated ocasional OK.',
      },
    ),
  );
  panels.push(
    timeseries(
      'DB pool (capacity link)',
      [
        { expr: 'gratia_dbpool_acquired_conns', legend: 'acquired {{component}}' },
        { expr: 'gratia_dbpool_max_conns', legend: 'max {{component}}' },
        { expr: 'rate(gratia_dbpool_empty_acquire_total[5m])', legend: 'empty_acquire/s {{component}}' },
      ],
      y, 12, 12, 7, 'short',
      {
        description: 'Presión del pool durante ingest/reindex. Ver Overview para detalle.',
        normal: 'acquired << max; empty_acquire≈0.',
      },
    ),
  );
  y += 7;

  panels.push(row('Ingest & sync pipeline', y));
  y += 1;
  panels.push(
    timeseries(
      'Document ingest outcomes',
      [{ expr: 'sum by (outcome) (rate(gratia_ingest_documents_total[5m]))', legend: '{{outcome}}' }],
      y, 0, 12, 7, 'ops',
      {
        description: 'Docs procesados por outcome (ok/skipped/error).',
        normal: 'ok dominante; skipped por MIME/Tika; error ≈0.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Sync enqueue / tombstone by source',
      [
        { expr: 'sum by (source_type) (rate(gratia_sync_enqueued_total[5m]))', legend: 'enq {{source_type}}' },
        { expr: 'sum by (source_type) (rate(gratia_sync_tombstoned_total[5m]))', legend: 'tomb {{source_type}}' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Throughput de sync por source_type (web/git/s3/…).',
        normal: 'Spikes en cron; tombstone cuando desaparecen fuentes.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'Failed data jobs by kind',
      [
        {
          expr: 'sum by (kind) (rate(gratia_failed_jobs_total{kind=~"Ingest.*|Sync.*|Reindex.*|ExtractEntities.*|Discover.*|Graph.*"}[5m]))',
          legend: '{{kind}}',
        },
      ],
      y, 0, 12, 7, 'ops',
      {
        description: 'DLQ rate filtrada a kinds de datos.',
        normal: '0 salvo incidentes.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Background jobs depth',
      [
        { expr: 'background_jobs_pending', legend: 'pending {{component}}' },
        { expr: 'background_jobs_running', legend: 'running {{component}}' },
      ],
      y, 12, 12, 7, 'short',
      {
        description: 'Cola global (incluye no-datos). Complementa failed by kind.',
        normal: 'Pending vuelve a 0 entre picos de sync.',
      },
    ),
  );
  y += 7;

  panels.push(row('Extraction · RAG · Graph', y));
  y += 1;
  panels.push(
    timeseries(
      'Tika & OCR',
      [
        {
          expr: 'rate(gratia_tika_extraction_duration_seconds_sum[5m]) / clamp_min(rate(gratia_tika_extraction_duration_seconds_count[5m]), 1e-9)',
          legend: 'tika_avg_s',
        },
        { expr: 'rate(gratia_tika_extraction_errors_total[5m])', legend: 'tika_err/s' },
        { expr: 'sum by (status) (rate(gratia_extraction_ocr_images_total[5m]))', legend: 'ocr {{status}}' },
      ],
      y, 0, 12, 7, 'ops',
      {
        description: 'Extracción Tika/OCR. Errors sostenidos = Tika down o docs corruptos.',
        normal: 'avg_s <10; errors≈0.',
      },
    ),
  );
  panels.push(
    timeseries(
      'RAG retrieval health',
      [
        { expr: 'rate(rag_retrieval_requests_total[5m])', legend: 'requests' },
        { expr: 'rate(rag_retrieval_errors_total[5m])', legend: 'errors' },
        { expr: 'rate(rag_reranker_degraded_total[5m])', legend: 'degraded' },
        { expr: 'rag_avg_pool_to_kept_ratio', legend: 'pool/kept' },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Salud del path de consumo vectorial (no tamaño índice).',
        normal: 'errors/degraded ≈0.',
      },
    ),
  );
  y += 7;
  panels.push(
    timeseries(
      'Knowledge inventory',
      [
        { expr: 'gratia_knowledge_collections', legend: 'coll {{status}}' },
        { expr: 'gratia_knowledge_documents', legend: 'docs {{status}}' },
        { expr: 'gratia_knowledge_chunks_total', legend: 'chunks' },
        { expr: 'gratia_knowledge_embeddings_total', legend: 'embeddings' },
      ],
      y, 0, 12, 7, 'short',
      {
        description: 'Inventario knowledge (gauges refrescados ~60s).',
        normal: 'embeddings ≈ chunks.',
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
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Pipeline de grafo de conocimiento.',
        normal: 'ok >> fail/invalid.',
      },
    ),
  );
  y += 7;

  panels.push(row('Datasources', y));
  y += 1;
  panels.push(
    timeseries(
      'Datasources by kind / status',
      [
        { expr: 'gratia_datasources', legend: 'kind {{kind}}' },
        { expr: 'gratia_datasources_status', legend: 'status {{status}}' },
      ],
      y, 0, 12, 7, 'short',
      {
        description: 'Inventario de datasources.',
        normal: 'status connected dominante.',
      },
    ),
  );
  panels.push(
    timeseries(
      'Datasource probes',
      [
        { expr: 'sum by (kind,result) (rate(gratia_datasource_probes_total[5m]))', legend: '{{kind}} {{result}}' },
        {
          expr: 'sum by (kind) (rate(gratia_datasource_probe_duration_seconds_sum[5m]) / clamp_min(rate(gratia_datasource_probe_duration_seconds_count[5m]), 1e-9))',
          legend: 'avg_s {{kind}}',
        },
      ],
      y, 12, 12, 7, 'ops',
      {
        description: 'Probes manuales/API. result=error ⇒ credenciales o red.',
        normal: 'ok; latencia <2s tipica.',
      },
    ),
  );

  y += 7;
  panels.push(row('Inventory (Postgres)', y));
  y += 1;
  panels.push(
    sqlTable(
      'Knowledge health',
      `SELECT slug, status, source_type, documents, documents_ready, chunks, updated_at
       FROM gratia_metrics.v_knowledge_health
       ORDER BY updated_at DESC NULLS LAST
       LIMIT 40`,
      y, 0, 14, 9,
      { description: 'Colecciones sin extracted_text.', normal: 'status=ready mayoritario.' },
    ),
  );
  panels.push(
    sqlTable(
      'Ingest/sync jobs (PG)',
      `SELECT status, kind, jobs
       FROM gratia_metrics.v_jobs_status
       WHERE kind ~* 'Ingest|Sync|Reindex|Extract|Graph'
       ORDER BY jobs DESC
       LIMIT 25`,
      y, 14, 10, 9,
      { description: 'Cola de pipeline de datos.', normal: 'failed cerca de 0.' },
    ),
  );

  return dashboard(
    'GratiaMesh / Data Engineer',
    'gratiamesh-data-engineer',
    'Ingest/sync, knowledge+embeddings, PG/S3 size, datasources, RAG/graph + PG inventory.',
    panels,
    DATA_ENGINEER_BANNER,
  );
}

function buildAgent() {
  nextId = 1;
  let y = 3;
  const panels = [];
  const af = agentClause('agent_id');
  const dayRange = `day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date`;
  const tsRange = `created_at BETWEEN $__timeFrom()::timestamptz AND $__timeTo()::timestamptz`;

  panels.push(row('Fleet — review first', y));
  y += 1;
  panels.push(
    sqlTable(
      'Agents to review',
      `SELECT indicator, name, agent_type, enabled, review_hint, last_status,
              last_run_at, tokens_30d, tool_errors_30d, cases_passed, cases_total, pii_policy
       FROM gratia_metrics.v_agent_fleet
       ORDER BY
         CASE review_hint
           WHEN 'review_eval' THEN 0
           WHEN 'review_tools' THEN 1
           WHEN 'review_stale' THEN 2
           WHEN 'review_never_run' THEN 3
           WHEN 'ok' THEN 4
           ELSE 5
         END,
         tokens_30d DESC NULLS LAST
       LIMIT 100`,
      y, 0, 24, 8,
      {
        description: 'Todos los agentes de la instancia: actividad 30d, eval, errores de tools y pista de revisión. No incluye agentes fuera de Gratia.',
        normal: 'review_hint=ok en los agentes que importan.',
      },
    ),
  );
  y += 8;

  panels.push(row('Selected agent', y));
  y += 1;
  panels.push(
    sqlTable(
      'Agent profile',
      `SELECT indicator, name, agent_type, enabled, rag_mode, llm_id::text AS llm_id, updated_at
       FROM gratia_metrics.v_agents_catalog
       WHERE ${agentClause('id')}
       ORDER BY indicator
       LIMIT 50`,
      y, 0, 24, 5,
      { description: 'Metadata del agente (sin system_prompt).', normal: '1 fila si hay selección.' },
    ),
  );
  y += 5;

  panels.push(row('Scorecard (time range)', y));
  y += 1;
  panels.push(
    sqlStat(
      'Tokens (usage_log)',
      `SELECT coalesce(sum(tokens_in + tokens_out),0)::bigint AS value
       FROM gratia_metrics.v_usage_daily
       WHERE ${af} AND ${dayRange}`,
      y, 0, 4, 'short',
      { description: 'Tokens in+out atribuidos al agente en el rango.', normal: 'Variable.' },
    ),
  );
  panels.push(
    sqlStat(
      'LLM requests',
      `SELECT coalesce(sum(requests),0)::bigint AS value
       FROM gratia_metrics.v_usage_daily
       WHERE ${af} AND ${dayRange}`,
      y, 4, 4, 'short',
      { description: 'Filas usage_log del agente.', normal: 'Correlaciona con runs/chat.' },
    ),
  );
  panels.push(
    sqlStat(
      'Runs total',
      `SELECT coalesce(sum(runs),0)::bigint AS value
       FROM gratia_metrics.v_agent_runs_daily
       WHERE ${af} AND ${dayRange}`,
      y, 8, 4, 'short',
      { description: 'agent_runs en el rango.', normal: 'Variable.' },
    ),
  );
  panels.push(
    sqlStat(
      'Runs failed',
      `SELECT coalesce(sum(runs),0)::bigint AS value
       FROM gratia_metrics.v_agent_runs_daily
       WHERE ${af} AND ${dayRange} AND status = 'failed'`,
      y, 12, 4, 'short',
      {
        description: 'Runs con status=failed.',
        normal: '≈0.',
        thresholds: { warn: 1, crit: 10 },
      },
    ),
  );
  panels.push(
    sqlStat(
      'Tool invocations',
      `SELECT coalesce(sum(invocations),0)::bigint AS value
       FROM gratia_metrics.v_agent_tool_daily
       WHERE ${af} AND ${dayRange}`,
      y, 16, 4, 'short',
      { description: 'Invocaciones de tools del agente.', normal: 'Variable.' },
    ),
  );
  panels.push(
    sqlStat(
      'Tool errors',
      `SELECT coalesce(sum(invocations),0)::bigint AS value
       FROM gratia_metrics.v_agent_tool_daily
       WHERE ${af} AND ${dayRange} AND ok = false`,
      y, 20, 4, 'short',
      {
        description: 'Tools con ok=false.',
        normal: 'Bajo.',
        thresholds: { warn: 5, crit: 50 },
      },
    ),
  );
  y += 4;
  panels.push(
    sqlStat(
      'Chat sessions',
      `SELECT coalesce(sum(sessions),0)::bigint AS value
       FROM gratia_metrics.v_agent_sessions_daily
       WHERE ${af} AND ${dayRange}`,
      y, 0, 6, 'short',
      { description: 'Sesiones de chat creadas en el rango.', normal: 'Variable.' },
    ),
  );
  panels.push(
    sqlStat(
      'Chat messages (sum)',
      `SELECT coalesce(sum(messages),0)::bigint AS value
       FROM gratia_metrics.v_agent_sessions_daily
       WHERE ${af} AND ${dayRange}`,
      y, 6, 6, 'short',
      { description: 'Suma message_count de sesiones creadas en el rango.', normal: 'Variable.' },
    ),
  );
  panels.push(
    sqlStat(
      'Eval runs',
      `SELECT count(*)::bigint AS value
       FROM gratia_metrics.v_agent_eval_runs
       WHERE ${af} AND ${tsRange}`,
      y, 12, 6, 'short',
      { description: 'Eval runs de suites con target_agent_id.', normal: '0 si no hay suite.' },
    ),
  );
  panels.push(
    sqlStat(
      'Eval cases passed %',
      `SELECT CASE WHEN coalesce(sum(cases_total),0)=0 THEN 0
              ELSE round(100.0 * sum(cases_passed) / sum(cases_total), 1) END AS value
       FROM gratia_metrics.v_agent_eval_runs
       WHERE ${af} AND ${tsRange}`,
      y, 18, 6, 'percent',
      {
        description: 'Pass rate agregado de evals en el rango.',
        normal: '>80%.',
        decimals: 1,
      },
    ),
  );
  y += 4;

  panels.push(row('Trends', y));
  y += 1;
  panels.push(
    sqlTimeseries(
      'Tokens per day',
      `SELECT day AS time,
              sum(tokens_in)::bigint AS "in",
              sum(tokens_out)::bigint AS "out"
       FROM gratia_metrics.v_usage_daily
       WHERE ${af} AND ${dayRange}
       GROUP BY 1 ORDER BY 1`,
      y, 0, 12, 8, 'short',
      { description: 'usage_log diario del agente.', normal: 'in ≥ out en chat.' },
    ),
  );
  panels.push(
    sqlTimeseries(
      'Runs per day by status',
      `SELECT day AS time, status AS metric, sum(runs)::bigint AS value
       FROM gratia_metrics.v_agent_runs_daily
       WHERE ${af} AND ${dayRange}
       GROUP BY 1, 2 ORDER BY 1`,
      y, 12, 12, 8, 'short',
      { description: 'agent_runs por status.', normal: 'completed dominante.' },
    ),
  );
  y += 8;
  panels.push(
    sqlTimeseries(
      'Tool invocations per day',
      `SELECT day AS time,
              sum(invocations) FILTER (WHERE ok) AS "ok",
              sum(invocations) FILTER (WHERE NOT ok) AS "error"
       FROM gratia_metrics.v_agent_tool_daily
       WHERE ${af} AND ${dayRange}
       GROUP BY 1 ORDER BY 1`,
      y, 0, 12, 8, 'short',
      { description: 'Tools ok vs error.', normal: 'ok >> error.' },
    ),
  );
  panels.push(
    sqlTimeseries(
      'Sessions / messages per day',
      `SELECT day AS time,
              sum(sessions)::bigint AS "sessions",
              sum(messages)::bigint AS "messages"
       FROM gratia_metrics.v_agent_sessions_daily
       WHERE ${af} AND ${dayRange}
       GROUP BY 1 ORDER BY 1`,
      y, 12, 12, 8, 'short',
      { description: 'Carga de chat.', normal: 'Picos en horario útil.' },
    ),
  );
  y += 8;

  panels.push(row('Breakdown', y));
  y += 1;
  panels.push(
    sqlTable(
      'Top tools',
      `SELECT tool_name, tool_type,
              sum(invocations)::bigint AS invocations,
              sum(invocations) FILTER (WHERE ok)::bigint AS ok,
              sum(invocations) FILTER (WHERE NOT ok)::bigint AS errors,
              round(avg(avg_latency_ms)::numeric, 1) AS avg_latency_ms
       FROM gratia_metrics.v_agent_tool_daily
       WHERE ${af} AND ${dayRange}
       GROUP BY 1, 2
       ORDER BY invocations DESC
       LIMIT 20`,
      y, 0, 12, 9,
      { description: 'Tools más usadas por el agente.', normal: 'Pocas tools concentran uso.' },
    ),
  );
  panels.push(
    sqlTable(
      'Top users (tokens)',
      `SELECT user_id::text AS user_id,
              sum(tokens_in + tokens_out)::bigint AS tokens,
              sum(requests)::bigint AS requests
       FROM gratia_metrics.v_usage_daily
       WHERE ${af} AND ${dayRange}
       GROUP BY 1
       ORDER BY tokens DESC
       LIMIT 20`,
      y, 12, 12, 9,
      { description: 'Quién consume este agente (user_id).', normal: 'Distribución según producto.' },
    ),
  );
  y += 9;
  panels.push(
    sqlTable(
      'Models used',
      `SELECT model, operation, source,
              sum(tokens_in + tokens_out)::bigint AS tokens,
              sum(requests)::bigint AS requests
       FROM gratia_metrics.v_usage_daily
       WHERE ${af} AND ${dayRange}
       GROUP BY 1, 2, 3
       ORDER BY tokens DESC
       LIMIT 20`,
      y, 0, 12, 8,
      { description: 'Modelos/ops vía usage_log.', normal: 'Alineado con LLM del agente.' },
    ),
  );
  panels.push(
    sqlTable(
      'Eval runs',
      `SELECT run_id::text, status, triggered_by, cases_passed, cases_total,
              total_tokens, total_cost_usd, created_at
       FROM gratia_metrics.v_agent_eval_runs
       WHERE ${af} AND ${tsRange}
       ORDER BY created_at DESC
       LIMIT 25`,
      y, 12, 12, 8,
      { description: 'Evals del agente (suite target).', normal: 'completed + alto pass.' },
    ),
  );
  y += 8;

  panels.push(row('Recent activity', y));
  y += 1;
  panels.push(
    sqlTable(
      'Recent runs',
      `SELECT run_id::text, status, tokens_in, tokens_out, error_preview, created_at, completed_at
       FROM gratia_metrics.v_agent_runs_safe
       WHERE ${af} AND ${tsRange}
       ORDER BY created_at DESC
       LIMIT 40`,
      y, 0, 12, 10,
      { description: 'Últimos agent_runs (sin input/output).', normal: 'failed con error_preview útil.' },
    ),
  );
  panels.push(
    sqlTable(
      'Recent tool errors',
      `SELECT tool_name, error_code, error_preview, latency_ms, created_at
       FROM gratia_metrics.v_agent_tool_invocations_safe
       WHERE ${af} AND ${tsRange} AND ok = false
       ORDER BY created_at DESC
       LIMIT 40`,
      y, 12, 12, 10,
      { description: 'Últimos tool fails (sin args).', normal: 'Pocos / intermitentes.' },
    ),
  );
  y += 10;

  // —— PublicOps (UC-07): sandboxes / MCP / cold-start signals ——
  panels.push(row('PublicOps — sandboxes & MCP', y));
  y += 1;
  panels.push(
    sqlStat(
      'Sandboxes running',
      `SELECT coalesce(sum(sandboxes),0)::bigint AS value
       FROM gratia_metrics.v_sandboxes_status WHERE status = 'running'`,
      y, 0, 6, 'short',
      { description: 'Sandboxes en estado running (instancia).', normal: '≥1 si UC-07 activo.' },
    ),
  );
  panels.push(
    sqlStat(
      'Sandboxes failed',
      `SELECT coalesce(sum(sandboxes),0)::bigint AS value
       FROM gratia_metrics.v_sandboxes_status WHERE status = 'failed'`,
      y, 6, 6, 'short',
      {
        description: 'Sandboxes en failed.',
        normal: '0.',
        thresholds: { warn: 1, crit: 3 },
      },
    ),
  );
  panels.push(
    sqlStat(
      'MCP invokes (range)',
      `SELECT coalesce(sum(invocations),0)::bigint AS value
       FROM gratia_metrics.v_mcp_invocations_daily
       WHERE ${af} AND day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date`,
      y, 12, 6, 'short',
      { description: 'Invocaciones MCP del agente (o All).', normal: 'Variable.' },
    ),
  );
  panels.push(
    sqlStat(
      'MCP errors (range)',
      `SELECT coalesce(sum(invocations),0)::bigint AS value
       FROM gratia_metrics.v_mcp_invocations_daily
       WHERE ${af} AND ok = false
         AND day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date`,
      y, 18, 6, 'short',
      {
        description: 'MCP fails en el rango.',
        normal: 'Bajo vs invokes.',
        thresholds: { warn: 5, crit: 50 },
      },
    ),
  );
  y += 4;
  panels.push(
    stat(
      'Autoscaler sandbox events 24h',
      'sum(gratiamesh_autoscaling_events_24h{target_type="sandbox"}) or vector(0)',
      y, 0, 8, 'short',
      { description: 'Eventos autoscaler target=sandbox (24h).', normal: 'Puntuales en dry-run.' },
    ),
  );
  panels.push(
    sqlStat(
      'MCP p95 latency (ms)',
      `SELECT coalesce(round(max(p95_latency_ms)::numeric, 0), 0)::bigint AS value
       FROM gratia_metrics.v_mcp_invocations_daily
       WHERE ${af} AND day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date`,
      y, 8, 8, 'ms',
      {
        description: 'Peor p95 diario MCP en el rango (proxy cold start).',
        normal: 'Cientos de ms en caliente; segundos = cold start / MCP lento.',
        thresholds: { warn: 2000, crit: 10000 },
      },
    ),
  );
  panels.push(
    sqlStat(
      'MCP servers enabled',
      `SELECT count(*)::bigint AS value FROM gratia_metrics.v_mcp_servers_catalog WHERE enabled`,
      y, 16, 8, 'short',
      { description: 'Servidores MCP enabled (sin URL).', normal: '≥1 si hay tools MCP.' },
    ),
  );
  y += 4;
  panels.push(
    sqlTimeseries(
      'MCP invokes / errors per day',
      `SELECT day AS time,
              sum(invocations) FILTER (WHERE ok) AS "ok",
              sum(invocations) FILTER (WHERE NOT ok) AS "error"
       FROM gratia_metrics.v_mcp_invocations_daily
       WHERE ${af} AND day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       GROUP BY 1 ORDER BY 1`,
      y, 0, 12, 8, 'short',
      { description: 'MCP ok vs error por día (filtro agent).', normal: 'ok >> error.' },
    ),
  );
  panels.push(
    sqlTimeseries(
      'MCP p95 latency by day',
      `SELECT day AS time, max(p95_latency_ms) AS "p95_ms"
       FROM gratia_metrics.v_mcp_invocations_daily
       WHERE ${af} AND day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       GROUP BY 1 ORDER BY 1`,
      y, 12, 12, 8, 'ms',
      { description: 'p95 MCP diario — picos = cold start o MCP lento.', normal: 'Estable tras warm.' },
    ),
  );
  y += 8;
  panels.push(
    sqlTable(
      'Sandboxes',
      `SELECT name, status, runtime_language, mcp_server_name, commands_enabled, published_at, updated_at
       FROM gratia_metrics.v_sandboxes_catalog
       ORDER BY updated_at DESC
       LIMIT 30`,
      y, 0, 12, 8,
      { description: 'Inventario sandboxes (sin config/URL).', normal: 'running + published para UC-07.' },
    ),
  );
  panels.push(
    sqlTable(
      'MCP top tools',
      `SELECT mcp_server, mcp_tool,
              sum(invocations)::bigint AS invocations,
              sum(invocations) FILTER (WHERE ok)::bigint AS ok,
              sum(invocations) FILTER (WHERE NOT ok)::bigint AS errors,
              round(avg(avg_latency_ms)::numeric, 1) AS avg_latency_ms
       FROM gratia_metrics.v_mcp_invocations_daily
       WHERE ${af} AND day BETWEEN ($__timeFrom() AT TIME ZONE 'UTC')::date AND ($__timeTo() AT TIME ZONE 'UTC')::date
       GROUP BY 1, 2
       ORDER BY invocations DESC
       LIMIT 20`,
      y, 12, 12, 8,
      { description: 'Tools MCP más usadas (filtro agent).', normal: 'Pocas tools concentran uso.' },
    ),
  );

  y += 8;
  panels.push(row('Agent channels', y));
  y += 1;
  panels.push(
    sqlStat(
      'Channels (filtered)',
      `SELECT count(*)::bigint AS value FROM gratia_metrics.v_agent_channels WHERE ${af}`,
      y, 0, 6, 'short',
      { description: 'Canales del agente seleccionado (o todos).', normal: 'api + web_embed.' },
    ),
  );
  panels.push(
    sqlTable(
      'Channel inventory',
      `SELECT agent_indicator, kind, name, enabled, origins_count, last_used_at, updated_at
       FROM gratia_metrics.v_agent_channels
       WHERE ${af}
       ORDER BY updated_at DESC NULLS LAST
       LIMIT 50`,
      y, 6, 18, 8,
      { description: 'api / web_embed sin secretos.', normal: 'last_used_at tras tráfico real.' },
    ),
  );

  return dashboard(
    'GratiaMesh / Agent',
    'gratiamesh-agent',
    'Per-agent usage, runs, tools, sessions, eval + PublicOps sandboxes/MCP + channels.',
    panels,
    AGENT_BANNER,
    { templatingList: [agentVariable()], timeFrom: 'now-7d' },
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
writeDash('data-engineer.json', buildDataEngineer());
writeDash('agent.json', buildAgent());

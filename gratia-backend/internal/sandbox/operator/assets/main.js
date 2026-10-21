#!/usr/bin/env node
'use strict';

const http = require('http');
const fs = require('fs');
const crypto = require('crypto');
const { spawnSync } = require('child_process');

const PROTOCOL_VERSION = '2025-03-26';
const SEED_FILE = process.env.GRATIA_MCP_SEED_FILE || '/app/seed.json';
const SANDBOX_NAME = process.env.GRATIA_MCP_SANDBOX || 'poc-node';
const SNAPSHOT_URL = (process.env.GRATIA_SNAPSHOT_URL || '').trim();
const SNAPSHOT_KEY = process.env.GRATIA_MCP_PUBLISH_KEY || 'dev-mcp-key';
const SNAPSHOT_TTL = Number.parseInt(process.env.GRATIA_SNAPSHOT_TTL_SEC || '30', 10) || 30;
const DEFAULT_EXECUTION_TIMEOUT_SEC = 60;
const MAX_EXECUTION_TIMEOUT_SEC = 120;
const MCP_KEY_HEADER = 'x-gratia-mcp-key';

function authorizeMcp(req) {
  const expected = SNAPSHOT_KEY || '';
  if (!expected) return false;
  const got = req.headers[MCP_KEY_HEADER] || '';
  const a = Buffer.from(String(got));
  const b = Buffer.from(String(expected));
  if (a.length !== b.length) return false;
  return crypto.timingSafeEqual(a, b);
}

let registry = null;
let registryLoadedAt = 0;

function log(...args) {
  console.log('[mcp-runner]', ...args);
}

function validateInput(schema, payload) {
  if (!schema) return;
  if (schema.type === 'object') {
    if (typeof payload !== 'object' || payload === null || Array.isArray(payload)) {
      throw new Error('input must be an object');
    }
    for (const key of schema.required || []) {
      if (!(key in payload)) throw new Error(`missing required field: ${key}`);
    }
    const properties = schema.properties || {};
    for (const [key, value] of Object.entries(payload)) {
      const prop = properties[key];
      if (!prop) continue;
      const expected = prop.type;
      if (expected === 'number' && typeof value !== 'number') throw new Error(`field ${key} must be a number`);
      if (expected === 'integer' && (!Number.isInteger(value))) throw new Error(`field ${key} must be an integer`);
      if (expected === 'string' && typeof value !== 'string') throw new Error(`field ${key} must be a string`);
      if (expected === 'boolean' && typeof value !== 'boolean') throw new Error(`field ${key} must be a boolean`);
    }
  }
}

async function fetchSandboxFromAPI() {
  const res = await fetch(SNAPSHOT_URL, {
    headers: { 'X-Gratia-MCP-Key': SNAPSHOT_KEY },
    signal: AbortSignal.timeout(15000),
  });
  if (!res.ok) throw new Error(`snapshot HTTP ${res.status}`);
  const data = await res.json();
  return { name: data.name || SANDBOX_NAME, commands: data.commands || [] };
}

function loadSandboxFromSeedFile() {
  const seed = JSON.parse(fs.readFileSync(SEED_FILE, 'utf8'));
  if (seed.name === SANDBOX_NAME && Array.isArray(seed.commands)) return seed;
  for (const sandbox of seed.sandboxes || []) {
    if (sandbox.name === SANDBOX_NAME) return sandbox;
  }
  throw new Error(`sandbox ${SANDBOX_NAME} not found in ${SEED_FILE}`);
}

async function loadSandboxDefinition() {
  if (SNAPSHOT_URL) {
    try {
      const sandbox = await fetchSandboxFromAPI();
      log(`loaded snapshot from API commands=${(sandbox.commands || []).length}`);
      return sandbox;
    } catch (exc) {
      log(`snapshot fetch failed, falling back to seed: ${exc}`);
    }
  }
  return loadSandboxFromSeedFile();
}

function normalizeTimeout(raw) {
  let value = Number.parseInt(raw, 10);
  if (!Number.isFinite(value) || value <= 0) value = DEFAULT_EXECUTION_TIMEOUT_SEC;
  if (value > MAX_EXECUTION_TIMEOUT_SEC) value = MAX_EXECUTION_TIMEOUT_SEC;
  return value;
}

const EXECUTE_WORKER = `
const fs = require('fs');
const msg = JSON.parse(fs.readFileSync(0, 'utf8'));
try {
  const fn = new Function('module', 'exports', 'require', msg.source_code + '\\n; return (typeof execute === "function" ? execute : (module.exports && module.exports.execute));');
  const mod = { exports: {} };
  const execute = fn(mod, mod.exports, require);
  if (typeof execute !== 'function') throw new Error('command does not define execute(input)');
  const result = execute(msg.arguments || {});
  Promise.resolve(result).then((value) => {
    process.stdout.write(JSON.stringify({ ok: true, result: value }));
  }).catch((exc) => {
    process.stdout.write(JSON.stringify({ ok: false, error: String(exc && exc.message || exc) }));
    process.exit(1);
  });
} catch (exc) {
  process.stdout.write(JSON.stringify({ ok: false, error: String(exc && exc.message || exc) }));
  process.exit(1);
}
`;

function runExecuteWithTimeout(sourceCode, argumentsObj, timeoutSec) {
  const payload = JSON.stringify({ source_code: sourceCode, arguments: argumentsObj || {} });
  const completed = spawnSync(process.execPath, ['-e', EXECUTE_WORKER], {
    input: payload,
    encoding: 'utf8',
    timeout: timeoutSec * 1000,
    maxBuffer: 4 * 1024 * 1024,
  });
  if (completed.error && completed.error.code === 'ETIMEDOUT') {
    throw new Error(`command execution exceeded ${timeoutSec}s limit`);
  }
  const stdout = (completed.stdout || '').trim();
  if (!stdout) {
    throw new Error((completed.stderr || '').trim() || `command worker exited with code ${completed.status}`);
  }
  const msg = JSON.parse(stdout);
  if (msg.ok) return msg.result;
  throw new Error(msg.error || 'command failed');
}

class CommandRegistry {
  constructor(sandbox) {
    this.sandbox = sandbox;
    this.commands = {};
    for (const item of sandbox.commands || []) {
      if (!item.source_code) throw new Error(`command ${item.name || '?'} missing source_code`);
      if (this.commands[item.name]) throw new Error(`duplicate command name: ${item.name}`);
      this.commands[item.name] = {
        description: item.description || '',
        input_schema: item.input_schema || { type: 'object' },
        source_code: item.source_code,
        execution_timeout_sec: normalizeTimeout(item.execution_timeout_sec ?? DEFAULT_EXECUTION_TIMEOUT_SEC),
      };
    }
  }

  toolsList() {
    return Object.entries(this.commands).map(([name, command]) => ({
      name,
      description: command.description,
      inputSchema: command.input_schema,
    }));
  }

  call(name, argumentsObj) {
    const command = this.commands[name];
    if (!command) throw new Error(`unknown command: ${name}`);
    const payload = argumentsObj && typeof argumentsObj === 'object' ? argumentsObj : {};
    validateInput(command.input_schema, payload);
    return runExecuteWithTimeout(command.source_code, payload, command.execution_timeout_sec);
  }
}

async function getRegistry() {
  const now = Date.now() / 1000;
  if (!registry || (SNAPSHOT_URL && now - registryLoadedAt >= SNAPSHOT_TTL)) {
    registry = new CommandRegistry(await loadSandboxDefinition());
    registryLoadedAt = now;
  }
  return registry;
}

function writeJSON(res, status, body) {
  const encoded = Buffer.from(JSON.stringify(body));
  res.writeHead(status, { 'Content-Type': 'application/json', 'Content-Length': encoded.length });
  res.end(encoded);
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => resolve(Buffer.concat(chunks)));
    req.on('error', reject);
  });
}

const server = http.createServer(async (req, res) => {
  const url = new URL(req.url || '/', `http://${req.headers.host || 'localhost'}`);
  if (req.method === 'GET' && url.pathname === '/health') {
    writeJSON(res, 200, {
      ok: true,
      sandbox: SANDBOX_NAME,
      commands: registry ? Object.keys(registry.commands) : [],
      snapshot_url: SNAPSHOT_URL || null,
      runtime: 'nodejs',
    });
    return;
  }
  if (req.method !== 'POST' || url.pathname !== '/mcp') {
    writeJSON(res, 404, { error: 'not found' });
    return;
  }

  const client = (req.socket && req.socket.remoteAddress) || '?';
  if (!authorizeMcp(req)) {
    log(`POST /mcp unauthorized client=${client}`);
    writeJSON(res, 401, { error: 'unauthorized' });
    return;
  }
  log(`POST /mcp client=${client}`);

  let requestId = null;
  try {
    const raw = await readBody(req);
    const payload = JSON.parse(raw.length ? raw.toString('utf8') : '{}');
    requestId = payload.id;
    const method = payload.method;
    const params = payload.params || {};
    const reg = await getRegistry();

    if (method === 'initialize') {
      log(`initialize client=${client}`);
      writeJSON(res, 200, {
        jsonrpc: '2.0',
        id: requestId,
        result: {
          protocolVersion: PROTOCOL_VERSION,
          serverInfo: { name: SANDBOX_NAME, version: 'phase-0-node' },
          capabilities: { tools: {} },
        },
      });
      return;
    }
    if (method === 'tools/list') {
      writeJSON(res, 200, { jsonrpc: '2.0', id: requestId, result: { tools: reg.toolsList() } });
      return;
    }
    if (method === 'tools/call') {
      const name = params.name || '';
      const args = params.arguments && typeof params.arguments === 'object' ? params.arguments : {};
      log(`tools/call client=${client} tool=${JSON.stringify(name)} args=${JSON.stringify(args)}`);
      try {
        const result = reg.call(name, args);
        const text = JSON.stringify(result);
        const clipped = text.length > 300 ? text.slice(0, 300) + '…' : text;
        log(`tools/call ok tool=${JSON.stringify(name)} result=${clipped}`);
        writeJSON(res, 200, {
          jsonrpc: '2.0',
          id: requestId,
          result: { content: [{ type: 'text', text }], isError: false },
        });
      } catch (callExc) {
        const msg = String(callExc && callExc.message || callExc);
        log(`tools/call error tool=${JSON.stringify(name)} err=${msg}`);
        writeJSON(res, 200, {
          jsonrpc: '2.0',
          id: requestId,
          error: { code: -32000, message: msg },
        });
      }
      return;
    }
    writeJSON(res, 200, {
      jsonrpc: '2.0',
      id: requestId,
      error: { code: -32601, message: `unknown method: ${method}` },
    });
  } catch (exc) {
    writeJSON(res, 200, {
      jsonrpc: '2.0',
      id: requestId,
      error: { code: -32000, message: String(exc && exc.message || exc) },
    });
  }
});

const port = Number.parseInt(process.env.PORT || '8080', 10);
server.listen(port, '0.0.0.0', () => {
  log(`serving sandbox=${SANDBOX_NAME} port=${port} runtime=nodejs snapshot=${SNAPSHOT_URL || 'seed:' + SEED_FILE}`);
});

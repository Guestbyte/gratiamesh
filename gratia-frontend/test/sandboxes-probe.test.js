import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import vm from 'node:vm';

const publicDir = new URL('../public/lib/admin/', import.meta.url);

test('probe mixin installs before g2Sandboxes when Alpine loads after page scripts', async () => {
  const alpineInitListeners = [];
  const document = {
    addEventListener(name, callback) {
      if (name === 'alpine:init') alpineInitListeners.push(callback);
    },
  };
  const window = {};
  const requests = [];
  const context = {
    window,
    document,
    fetch: async (url, options) => {
      requests.push({ url, options });
      return { ok: true, json: async () => ({ probe: { reachable: false, error: 'connection refused' } }) };
    },
  };

  vm.runInNewContext(readFileSync(new URL('sandboxes-probe.js', publicDir), 'utf8'), context);
  vm.runInNewContext(readFileSync(new URL('sandboxes.js', publicDir), 'utf8'), context);

  let sandboxFactory;
  window.Alpine = {
    data(name, callback) {
      if (name === 'g2Sandboxes') sandboxFactory = callback;
    },
  };
  for (const listener of alpineInitListeners) listener();

  assert.equal(typeof sandboxFactory, 'function', 'base sandbox Alpine component should register');
  const component = sandboxFactory();
  assert.equal(typeof component.probeFormURL, 'function');
  assert.equal(typeof component.probeSandbox, 'function');
  component.t = (_key, fallback) => fallback;
  component.form.remoteUrl = 'http://127.0.0.1:1/mcp';
  await component.probeFormURL();
  assert.equal(requests[0].url, '/api/v1/sandboxes/probe-url');
  assert.deepEqual(JSON.parse(requests[0].options.body), { url: 'http://127.0.0.1:1/mcp' });
  assert.equal(component.probeResult.reachable, false);

  component.sandboxes = [
    {
      id: 'sandbox-42',
      name: 'remote-sandbox',
      runtimeLanguage: 'python',
      status: 'draft',
      config: '{}',
      internalBaseUrl: { String: 'http://127.0.0.1:9100/mcp', Valid: true },
    },
  ];
  component.load = async () => {};
  component.openEdit(component.sandboxes[0]);
  assert.equal(component.form.remoteUrl, 'http://127.0.0.1:9100/mcp');
  component.form.remoteUrl = '';
  await component.save();

  assert.equal(requests.length, 2);
  assert.equal(requests[1].url, '/api/v1/sandboxes/sandbox-42');
  assert.equal(requests[1].options.method, 'PUT');
  assert.equal(JSON.parse(requests[1].options.body).internal_base_url, '');
});

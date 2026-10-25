const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const sandbox = {};
const source = fs.readFileSync(path.join(__dirname, '../../public/lib/admin/markdown-safety.js'), 'utf8');
vm.runInNewContext(source, sandbox);
const { isSafeMarkdownHref } = sandbox.GratiaMarkdownSafety;

test('allows http(s), mailto, and same-origin relative links', () => {
  for (const href of [
    'https://example.com/report',
    'http://example.com/report',
    'mailto:ops@example.com',
    '/admin/agents',
    './guide',
    '../guide',
    '#section',
    'report?id=1&amp;view=summary',
  ]) {
    assert.equal(isSafeMarkdownHref(href), true, href);
  }
});

test('rejects executable, non-web, encoded, and ambiguous schemes', () => {
  for (const href of [
    'javascript:alert(1)',
    'JaVaScRiPt:alert(1)',
    'data:text/html,<script>alert(1)</script>',
    'vbscript:msgbox(1)',
    'mailto:ops@example.com?subject=Hi%0D%0ABcc:evil@example.com',
    'javascript\n:alert(1)',
    'javascript&amp;#58;alert(1)',
    'java%73cript:alert(1)',
    '//evil.example/path',
    '\\\\evil.example\\path',
  ]) {
    assert.equal(isSafeMarkdownHref(href), false, href);
  }
});

 test('does not treat entity-encoded schemes as safe', () => {
  assert.equal(isSafeMarkdownHref('javascript&amp;#x3a;alert(1)'), false);
});

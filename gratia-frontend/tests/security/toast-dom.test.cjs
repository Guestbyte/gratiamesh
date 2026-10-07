const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const sandbox = {};
const source = fs.readFileSync(path.join(__dirname, '../../public/lib/ui/toast-dom.js'), 'utf8');
vm.runInNewContext(source, sandbox);

function fakeDocument() {
  return {
    createElement(tag) {
      return {
        tag,
        children: [],
        style: {},
        className: '',
        textContent: '',
        appendChild(child) { this.children.push(child); return child; },
        addEventListener() {},
        setAttribute() {},
        remove() {},
      };
    },
  };
}

test('toast messages are text nodes, not parsed HTML', () => {
  const payload = '<img src=x onerror=alert(1)>';
  const { toast } = sandbox.GratiaToastDOM.createToast(fakeDocument(), 'error', payload);
  const message = toast.children[1];
  assert.equal(message.textContent, payload);
  assert.equal(message.children.length, 0);
  assert.equal(toast.className, 'gm-toast gm-toast--error');
});

test('toast type is restricted to the built-in variants', () => {
  const { toast } = sandbox.GratiaToastDOM.createToast(fakeDocument(), 'evil" onclick="bad', 'notice');
  assert.equal(toast.className, 'gm-toast gm-toast--info');
  assert.equal(toast.children[0].textContent, 'ℹ');
});

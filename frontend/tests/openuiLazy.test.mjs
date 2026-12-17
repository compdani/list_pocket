import test from 'node:test';
import assert from 'node:assert/strict';

import { isOpenUIProgram, lazyOpenUI, routerPath } from '../src/assistant/openui-lazy.mjs';

const text = (content, role = 'assistant') => ({ id: content, type: 'text', role, content });
const program = text('root = Stack([t])\nt = TextContent("Hi")');

test('isOpenUIProgram matches chat-client: assistant text starting with root = Component(', () => {
  assert.ok(isOpenUIProgram(program));
  assert.ok(isOpenUIProgram(text('```openui\nroot = Stack([])\n```')));
  assert.ok(!isOpenUIProgram(text('Plain **markdown**')));
  assert.ok(!isOpenUIProgram(text('root = Stack([])', 'user')));
  assert.ok(!isOpenUIProgram({ type: 'tool', role: 'assistant', content: 'root = Stack([])' }));
});

test('routerPath drops the /admin base', () => {
  assert.equal(routerPath('/admin/campaigns/1'), '/campaigns/1');
  assert.equal(routerPath('/admin'), '/');
  assert.equal(routerPath('/admin?tab=x'), '/?tab=x');
});

test('nothing loads until a transcript holds a program, then it delegates and repaints', async () => {
  let loads = 0;
  let repaints = 0;
  const calls = [];
  const factory = lazyOpenUI({
    load: async () => {
      loads += 1;
      return {
        openUI: (panel, send) => {
          calls.push({ panel, send });
          return { entries: (entries) => entries.map((e) => ({ ...e, type: 'openui' })), dispose() {} };
        },
      };
    },
    repaint: () => { repaints += 1; },
  });
  const panel = {};
  const send = () => {};
  const renderer = factory(panel, send);

  const plain = [text('hello')];
  assert.equal(renderer.entries(plain, {}), plain);
  await new Promise((r) => setTimeout(r));
  assert.equal(loads, 0);

  const mixed = [text('hello'), program];
  assert.equal(renderer.entries(mixed, {}), mixed, 'passes through while loading');
  renderer.entries(mixed, {});
  await new Promise((r) => setTimeout(r));
  assert.equal(loads, 1, 'loads once');
  assert.equal(repaints, 1);
  assert.deepEqual(calls, [{ panel, send }]);
  assert.equal(renderer.entries(mixed, {})[1].type, 'openui');
});

test('a failed load keeps passing entries through, and dispose stops a pending load', async () => {
  const errors = [];
  const failing = lazyOpenUI({ load: async () => { throw new Error('chunk'); }, onError: (e) => errors.push(e) })({}, () => {});
  const entries = [program];
  failing.entries(entries, {});
  await new Promise((r) => setTimeout(r));
  assert.equal(errors.length, 1);
  assert.equal(failing.entries(entries, {}), entries);

  let made = 0;
  const pending = lazyOpenUI({
    load: async () => ({ openUI: () => { made += 1; return { entries: (e) => e, dispose() {} }; } }),
    repaint: () => assert.fail('no repaint after dispose'),
  })({}, () => {});
  pending.entries(entries, {});
  pending.dispose();
  await new Promise((r) => setTimeout(r));
  assert.equal(made, 0);
});

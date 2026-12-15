import test from 'node:test';
import assert from 'node:assert/strict';
import { debounce, visiblePoll } from '../src/utils/visiblePoll.mjs';

function fakeTimers() {
  const intervals = new Map();
  const timeouts = new Map();
  let id = 0;
  return {
    intervals,
    timeouts,
    setInterval(fn) { id += 1; intervals.set(id, fn); return id; },
    clearInterval(t) { intervals.delete(t); },
    setTimeout(fn) { id += 1; timeouts.set(id, fn); return id; },
    clearTimeout(t) { timeouts.delete(t); },
    tick() { [...intervals.values()].forEach((fn) => fn()); },
    flush() { const fns = [...timeouts.values()]; timeouts.clear(); fns.forEach((fn) => fn()); },
  };
}

function fakeDoc() {
  const listeners = new Set();
  return {
    hidden: false,
    addEventListener(_, fn) { listeners.add(fn); },
    removeEventListener(_, fn) { listeners.delete(fn); },
    fire() { listeners.forEach((fn) => fn()); },
    listeners,
  };
}

test('visiblePoll skips hidden ticks and catches up once on return', () => {
  const timers = fakeTimers();
  const doc = fakeDoc();
  let calls = 0;
  const stop = visiblePoll(() => { calls += 1; }, 1000, { doc, timers });

  timers.tick();
  assert.equal(calls, 1);

  doc.hidden = true;
  timers.tick();
  timers.tick();
  assert.equal(calls, 1);

  doc.hidden = false;
  doc.fire();
  assert.equal(calls, 2);
  doc.fire();
  assert.equal(calls, 2, 'no catch-up without a missed tick');

  stop();
  assert.equal(timers.intervals.size, 0);
  assert.equal(doc.listeners.size, 0);
});

test('debounce runs the last call once and can be cancelled', () => {
  const timers = fakeTimers();
  const seen = [];
  const fn = debounce((v) => seen.push(v), 300, timers);
  fn(1);
  fn(2);
  timers.flush();
  assert.deepEqual(seen, [2]);
  fn(3);
  fn.cancel();
  timers.flush();
  assert.deepEqual(seen, [2]);
});

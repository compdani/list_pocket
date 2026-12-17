import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bestWindow, rate, totals, nextSendTime } from '../src/api/campaignInsights.mjs';

test('weighted campaign rates and empty audiences', () => {
  assert.equal(rate(totals([]), 'clicks'), null);
  assert.equal(rate(totals([{ sent: 10, clicks: 10 }, { sent: 90, clicks: 0 }]), 'clicks'), 10);
});

test('send windows need distinct comparable groups and valid timestamps', () => {
  const morning = { sent: 10, clicks: 2, started: '2026-04-01T09:00:00' };
  const evening = { sent: 10, clicks: 4, started: '2026-04-02T20:30:00' };
  const small = [morning, morning, morning, evening, evening, { ...evening, started: '' }];
  assert.equal(bestWindow(small, false), null);
  assert.equal(bestWindow([...small, evening], false).label, '20:00–24:00');
  assert.equal(bestWindow([...small, evening], true).clicks, 12);
  assert.equal(bestWindow([...small, evening, { ...morning, clicks: 10 }], false), null);
});

test('scheduling skips close windows and excludes the selected campaign', () => {
  const morning = { sent: 100, clicks: 20, started: '2026-04-01T09:00:00' };
  const evening = { sent: 100, clicks: 4, started: '2026-04-02T20:30:00' };
  const rows = [morning, morning, morning, evening, evening, evening];
  assert.equal(nextSendTime([...rows.slice(0, 5), { ...evening, selected: true }]), null);
  const now = new Date(2026, 3, 1, 9, 45);
  const { date } = nextSendTime(rows, now);
  assert.equal(date.getDate(), 8);
  assert.equal(date.getHours(), 10);
});

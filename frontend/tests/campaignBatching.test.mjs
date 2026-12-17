import test from 'node:test';
import assert from 'node:assert/strict';

import { isSendingInBatches, sendProgress } from '../src/utils/campaignBatching.mjs';

const listItem = (fields) => ({
  status: 'scheduled', sent: 3000, toSend: 5996, attribs: { batching: { enabled: true, batch_size: 500 } }, ...fields,
});

test('a scheduled batched campaign that has sent some is sending in batches', () => {
  assert.ok(isSendingInBatches(listItem()));
  // Dashboard rows carry a boolean instead of attribs.
  assert.ok(isSendingInBatches({ status: 'scheduled', sent: 1, batching: true }));
});

test('it is not before the first batch, after the last, or without batching', () => {
  assert.ok(!isSendingInBatches(listItem({ sent: 0 })));
  assert.ok(!isSendingInBatches(listItem({ status: 'running' })));
  assert.ok(!isSendingInBatches(listItem({ status: 'finished' })));
  assert.ok(!isSendingInBatches(listItem({ attribs: {} })));
  assert.ok(!isSendingInBatches({ status: 'scheduled', sent: 10, batching: false }));
  assert.ok(!isSendingInBatches(null));
});

test('a subject test waiting for its winner is not a batch', () => {
  assert.ok(!isSendingInBatches(listItem({ subjectTest: { awaiting: true } })));
});

test('sendProgress caps the percent and handles an unknown total', () => {
  assert.deepEqual(sendProgress(listItem()), { sent: 3000, toSend: 5996, percent: (3000 / 5996) * 100 });
  assert.equal(sendProgress({ sent: 10, toSend: 5 }).percent, 100);
  assert.deepEqual(sendProgress({ sent: 3 }), { sent: 3, toSend: 0, percent: 0 });
});

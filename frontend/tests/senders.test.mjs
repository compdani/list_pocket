import test from 'node:test';
import assert from 'node:assert/strict';
import { senderWarning } from '../src/api/senders.mjs';

test('sender warnings distinguish disabled, fallback, empty pool and templates', () => {
  const config = { smtp_senders: [{ from_addresses: ['A <a@example.org>'] }], disabled_senders: ['b@example.org'] };
  assert.equal(senderWarning('x@EXAMPLE.org', config), '');
  assert.equal(senderWarning('b@example.org', config), 'campaigns.senderDisabled');
  assert.equal(senderWarning('x@else.org', config), 'campaigns.senderFallback');
  assert.equal(senderWarning('{{ .Subscriber.Email }}', config), '');
  assert.equal(senderWarning('x@else.org', { ...config, has_default_pool: false }), 'campaigns.senderNoPool');
});

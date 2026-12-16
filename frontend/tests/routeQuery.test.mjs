import test from 'node:test';
import assert from 'node:assert/strict';
import { tableQuery, readQuery, writeQuery } from '../src/composables/useRouteQuery.mjs';

const schema = { ...tableQuery(['name', 'email']), tags: [], subStatus: ['', 'confirmed'], filters: '' };

test('invalid pagination and sort values use safe defaults', () => {
  assert.deepEqual(readQuery(schema, { page: '-1', per_page: '5000', order_by: 'invalid', order: ['asc'] }),
    readQuery(schema, {}));
});

test('bookmarks retain multiple tags, filters, sorting and unrelated route state', () => {
  const state = { page: 3, perPage: 25, tags: ['Résumé', 'A&B'], subStatus: 'confirmed',
    orderBy: 'email', order: 'desc', filters: '{"groups":[]}' };
  const query = writeQuery(schema, state, { c: 'thread' });
  assert.equal(query.subscription_status, 'confirmed');
  assert.equal(query.per_page, '25');
  assert.deepEqual(readQuery(schema, query), state);
  assert.deepEqual(writeQuery(schema, readQuery(schema, {}), query), { c: 'thread' });
});

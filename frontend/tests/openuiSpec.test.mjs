import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

import { agentOpenUISpec, SPEC_FILE } from '../scripts/openui-spec.mjs';
import { sourceLinkPath as clientSourceLinkPath } from '@pocketbase-mcp/chat-client/openui';
import { createLibrary, library, SOURCE_BASE } from '../src/assistant/openui-library.mjs';

const sourceLinkPath = (href) => clientSourceLinkPath(href, SOURCE_BASE);

test('the committed Agent page OpenUI spec matches the component library', async () => {
  const committed = await readFile(SPEC_FILE, 'utf8');
  assert.equal(committed, agentOpenUISpec(), 'stale spec: run npm run gen:openui-spec');
});

test('the library adds chat-client\'s SourceLink to the default components', () => {
  assert.ok(library.components.SourceLink);
  assert.ok(library.components.Stack);
  const spec = JSON.parse(agentOpenUISpec());
  assert.equal(spec.root, 'Stack');
  assert.match(spec.components.SourceLink.signature, /^SourceLink\(/);
  // A navigator changes behavior, not the catalog the server sees.
  assert.deepEqual(createLibrary(() => {}).toSpec(), library.toSpec());
});

test('SourceLink only opens in-app /admin paths (chat-client policy)', () => {
  assert.equal(sourceLinkPath('/admin/campaigns/abc'), '/admin/campaigns/abc');
  assert.equal(sourceLinkPath('/admin'), '/admin');
  assert.equal(sourceLinkPath('/admin/campaigns/analytics?from=2026-01-01&to=2026-02-01'),
    '/admin/campaigns/analytics?from=2026-01-01&to=2026-02-01');
  for (const bad of [
    'https://evil.example/admin/x', '//evil.example/admin', '/administrator', '/api/x',
    'javascript:alert(1)', '/admin\\..\\x', '/admin/ x', '', null, undefined,
    '/admin/%2e%2e/api', '/admin/a%2fb', '/admin/%5cx', '/admin/%252e', '/admin/%zz',
  ]) {
    assert.equal(sourceLinkPath(bad), '', String(bad));
  }
  // Dot segments resolve first, so they can't step outside /admin.
  assert.equal(sourceLinkPath('/admin/../api/x'), '');
  assert.equal(sourceLinkPath('/admin/a/../campaigns/1'), '/admin/campaigns/1');
});

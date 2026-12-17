import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

import { ChatController } from '@pocketbase-mcp/chat-client';
import { bindAgentPanel } from '@pocketbase-mcp/chat-client/agent-panel';

test('the installed chat client exports ChatController and bindAgentPanel', () => {
  assert.equal(typeof ChatController, 'function');
  assert.equal(typeof bindAgentPanel, 'function');
});

function parseSemver(version) {
  const match = String(version).match(/^(\d+)\.(\d+)\.(\d+)/);
  assert.ok(match, `unparseable version ${version}`);
  return match.slice(1).map(Number);
}

test('the installed chat client is compatible with the pocketbase-mcp version in go.mod', async () => {
  const root = new URL('../../', import.meta.url);
  const goMod = await readFile(new URL('go.mod', root), 'utf8');
  const pkg = JSON.parse(await readFile(
    new URL('../node_modules/@pocketbase-mcp/chat-client/package.json', import.meta.url),
    'utf8',
  ));

  const moduleVersion = goMod.match(/^\s*github\.com\/compdani\/pocketbase-mcp\s+v(\S+)/m)?.[1];
  assert.ok(moduleVersion, 'go.mod has no github.com/compdani/pocketbase-mcp require');
  // The client and backend stopped sharing version numbers after v0.1.x:
  // each backend release names the client it ships with. Through v0.1.x they
  // moved in lockstep (same major.minor, client patch >= module patch).
  const minimumClientFor = {
    // pocketbase-mcp v0.3.0 released with chat-client v0.1.10, v0.3.2 with
    // v0.2.0 (the openui entry point), v0.3.3 with v0.3.0 and v0.3.4 with v0.3.1
    // (withSourceLinks, which openui-library.mjs needs).
    '0.3': '0.3.1',
  };
  const [modMajor, modMinor, modPatch] = parseSemver(moduleVersion);
  const client = parseSemver(pkg.version);
  const minimum = minimumClientFor[`${modMajor}.${modMinor}`];
  if (minimum) {
    const min = parseSemver(minimum);
    const cmp = client[0] - min[0] || client[1] - min[1] || client[2] - min[2];
    assert.ok(
      cmp >= 0,
      `@pocketbase-mcp/chat-client ${pkg.version} is older than ${minimum}, the client paired with go.mod v${moduleVersion}`,
    );
    return;
  }
  assert.equal(
    `${client[0]}.${client[1]}`,
    `${modMajor}.${modMinor}`,
    `@pocketbase-mcp/chat-client is ${pkg.version}, but go.mod uses v${moduleVersion}; add a pairing to minimumClientFor`,
  );
  assert.ok(
    client[2] >= modPatch,
    `@pocketbase-mcp/chat-client ${pkg.version} is older than go.mod v${moduleVersion}`,
  );
});

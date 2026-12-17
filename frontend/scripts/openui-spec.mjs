// Writes the trusted OpenUI component catalog the server loads for Agent page
// turns (chat.ParseOpenUI). The runner preloads a few signatures per turn and
// serves the rest through its find_ui tool, so this is not a prompt.
// Run after changing src/assistant/openui-library.mjs or upgrading OpenUI:
//   npm run gen:openui-spec
// tests/openuiSpec.test.mjs fails while the committed file is stale.
import { writeFile } from 'node:fs/promises';
import { library } from '../src/assistant/openui-library.mjs';

export const SPEC_FILE = new URL('../../cmd/assistant_openui_spec.json', import.meta.url);

export function agentOpenUISpec() {
  return `${JSON.stringify(library.toSpec(), null, 1)}\n`;
}

if (import.meta.url === `file://${process.argv[1]}`) {
  await writeFile(SPEC_FILE, agentOpenUISpec());
  console.log(`wrote ${SPEC_FILE.pathname}`);
}

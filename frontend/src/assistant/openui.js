// Loaded on demand (openui-lazy.mjs), so React and the OpenUI library stay out
// of the app's eager bundle.
import '@openuidev/react-ui/index.css'; // Popovers are portalled into the document.
import css from '@openuidev/react-ui/index.css?inline';
import { createOpenUI } from '@pocketbase-mcp/chat-client/openui';
import { createLibrary } from './openui-library.mjs';

/** A renderer whose SourceLinks call `navigate` with the full /admin path. */
export function createRenderer(navigate) {
  return createOpenUI({ css, library: createLibrary(navigate) });
}

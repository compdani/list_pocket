// The OpenUI component library both chat surfaces render: the default library
// plus chat-client's SourceLink, which opens a tool result's source.href
// (always under /admin) in the app. Node imports this file too
// (scripts/openui-spec.mjs) to export the server's catalog, so keep it free of
// Vue, Vite and DOM work at module level.
import { withSourceLinks } from '@pocketbase-mcp/chat-client/openui';

/** The app's route subtree; the router's own base is /admin/. */
export const SOURCE_BASE = '/admin';

/** The library, with `navigate(path)` for SourceLink clicks (a full /admin path). */
export function createLibrary(navigate) {
  return withSourceLinks({ basePath: SOURCE_BASE, navigate });
}

/** The navigator-less library the spec is exported from; same components. */
export const library = createLibrary();

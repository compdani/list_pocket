// Both chat surfaces render OpenUI, but the side panel is mounted on every
// page. This stands in for createOpenUI's renderer and loads React, the
// component library and its CSS only once a transcript holds an OpenUI program.
// Until then (or if loading fails) entries pass through, so the program shows
// as text.

/** chat-client's own test for an OpenUI reply (openui.mjs `program`). */
export function isOpenUIProgram(entry) {
  if (entry?.type !== 'text' || entry.role !== 'assistant') return false;
  const source = String(entry.content ?? '').trim()
    .replace(/^```openui(?:-lang)?\s*\n/i, '').replace(/\n```$/, '');
  return /^root\s*=\s*[A-Z]\w*\s*\(/.test(source);
}

/**
 * An `openUI` option for bindAgentPanel. `load()` resolves to an object with
 * `openUI` (createOpenUI's result); `repaint()` makes the binding write its
 * entries again once that has loaded.
 */
export function lazyOpenUI({ load, repaint, onError } = {}) {
  return (panel, send) => {
    let inner = null;
    let loading = null;
    let disposed = false;
    function start() {
      loading ??= Promise.resolve().then(load).then((mod) => {
        if (disposed) return;
        inner = mod.openUI(panel, send);
        repaint?.();
      }).catch((err) => {
        if (typeof onError === 'function') onError(err);
      });
    }
    return {
      entries(entries, state) {
        if (inner) return inner.entries(entries, state);
        if (!disposed && entries.some(isOpenUIProgram)) start();
        return entries;
      },
      dispose() {
        disposed = true;
        inner?.dispose();
        inner = null;
      },
    };
  };
}

/** A SourceLink path (always under /admin) as a route under the router's /admin/ base. */
export function routerPath(path) {
  const rest = String(path).replace(/^\/admin/, '');
  return rest.startsWith('/') ? rest : `/${rest}`;
}

/**
 * The `openUI` option both chat surfaces pass to bindAgentPanel. Each gets its
 * own renderer and library, whose SourceLinks open with that surface's router.
 */
export function hostOpenUI(chat, router) {
  return lazyOpenUI({
    async load() {
      const mod = await import('./openui.js');
      return { openUI: mod.createRenderer((path) => router.push(routerPath(path))) };
    },
    // The binding writes entries again on every controller change.
    repaint: () => chat.dispatchEvent(new Event('change')),
    onError: (err) => console.warn('OpenUI renderer unavailable', err),
  });
}

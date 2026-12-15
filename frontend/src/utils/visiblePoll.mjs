// visiblePoll runs fn every `ms` while the page is visible. Ticks are skipped
// while the tab is hidden, and one catch-up call runs as soon as it becomes
// visible again (only if a tick was skipped). Returns a stop function.
export function visiblePoll(fn, ms, { doc = globalThis.document, timers = globalThis } = {}) {
  let missed = false;
  const hidden = () => Boolean(doc && doc.hidden);
  const timer = timers.setInterval(() => {
    if (hidden()) {
      missed = true;
      return;
    }
    fn();
  }, ms);
  const onVisibility = () => {
    if (!hidden() && missed) {
      missed = false;
      fn();
    }
  };
  doc?.addEventListener?.('visibilitychange', onVisibility);
  return () => {
    timers.clearInterval(timer);
    doc?.removeEventListener?.('visibilitychange', onVisibility);
  };
}

// debounce delays fn until `ms` have passed without another call. The
// returned function has .cancel() to drop a pending call (e.g. on unmount).
export function debounce(fn, ms, timers = globalThis) {
  let timer = null;
  const wrapped = function debounced(...args) {
    timers.clearTimeout(timer);
    timer = timers.setTimeout(() => {
      timer = null;
      fn.apply(this, args);
    }, ms);
  };
  wrapped.cancel = () => {
    timers.clearTimeout(timer);
    timer = null;
  };
  return wrapped;
}

import React, { useEffect, useMemo, useState } from 'react';
import ReactDOM from 'react-dom/client';
import App, { AppProps, DEFAULT_SOURCE } from './App';
import { setDocument, resetDocument } from './documents/editor/EditorContext';

import { CssBaseline, ThemeProvider } from '@mui/material';
import { createAppTheme, EmailBuilderThemeMode } from './theme';

function isRendered(containerId: string): boolean {
  const container = document.getElementById(containerId);
  if (!container) {
    console.error(`Container with id ${containerId} not found`);
    return false;
  }
  return container.hasChildNodes();
}

function readHostThemeMode(): EmailBuilderThemeMode {
  try {
    const hostWindow = window.parent && window.parent !== window ? window.parent : window;
    const hostDoc = hostWindow.document;
    const themed = [hostDoc.querySelector('.v-application'), hostDoc.documentElement];
    for (const element of themed) {
      if (element?.classList.contains('v-theme--dark')) {
        return 'dark';
      }
      if (element?.classList.contains('v-theme--light')) {
        return 'light';
      }
    }
    const stored = hostWindow.localStorage.getItem('listpocket.theme');
    if (stored === 'dark') {
      return 'dark';
    }
    if (stored === 'light') {
      return 'light';
    }
  } catch {
    // Cross-origin parents can't be read; fall back to the OS preference.
  }
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

function EmailBuilderRoot({ appProps }: { appProps: AppProps }) {
  const [mode, setMode] = useState<EmailBuilderThemeMode>(() => readHostThemeMode());

  useEffect(() => {
    const update = () => setMode(readHostThemeMode());
    const media = window.matchMedia?.('(prefers-color-scheme: dark)');
    media?.addEventListener?.('change', update);

    let observer: MutationObserver | null = null;
    let parentWindow: Window | null = null;
    try {
      if (window.parent && window.parent !== window) {
        parentWindow = window.parent;
        const targets = [
          parentWindow.document.documentElement,
          parentWindow.document.querySelector('.v-application'),
        ].filter(Boolean) as Element[];
        if (targets.length > 0) {
          observer = new MutationObserver(update);
          for (const target of targets) {
            observer.observe(target, { attributes: true, attributeFilter: ['class'] });
          }
        }
        parentWindow.addEventListener?.('storage', update);
      }
    } catch {
      // Parent access is optional; OS preference still applies.
    }

    return () => {
      media?.removeEventListener?.('change', update);
      observer?.disconnect();
      parentWindow?.removeEventListener?.('storage', update);
    };
  }, []);

  const theme = useMemo(() => createAppTheme(mode), [mode]);

  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <App {...appProps} />
    </ThemeProvider>
  );
}

function render(containerId: string, props: AppProps, force: boolean = false) {
  if (!isRendered(containerId) || force) {
    const container = document.getElementById(containerId);
    if (!container) return;

    ReactDOM.createRoot(container).render(
      <React.StrictMode>
        <EmailBuilderRoot appProps={props} />
      </React.StrictMode>,
    );
  }
}

export { App, setDocument, resetDocument, render, isRendered, DEFAULT_SOURCE };

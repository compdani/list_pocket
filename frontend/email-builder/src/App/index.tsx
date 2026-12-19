import { Stack, useMediaQuery, useTheme } from '@mui/material';
import React, { useEffect } from 'react';

import { TEditorConfiguration } from '../documents/editor/core';
import { setDocument, subscribeDocument, useInspectorDrawerOpen } from '../documents/editor/EditorContext';
import { renderHtmlWithMeta } from '../utils';
import InspectorDrawer, { INSPECTOR_DRAWER_WIDTH } from './InspectorDrawer';
import TemplatePanel from './TemplatePanel';

export const DEFAULT_SOURCE: TEditorConfiguration = {
  root: {
    type: 'EmailLayout',
    data: {},
  },
};

export interface AppProps {
  // Initial configuration to load. Optional.
  data?: TEditorConfiguration;
  // Callback for any change in document. Optional.
  onChange?: (json: TEditorConfiguration, html: String) => void;
  // Optional height for the Stack component.
  height?: string;
}

export default function App(props: AppProps) {
  const theme = useTheme();
  const isCompact = useMediaQuery(theme.breakpoints.down('md'), { noSsr: true });
  const inspectorDrawerOpen = useInspectorDrawerOpen();

  useEffect(() => {
    setDocument(props.data ?? DEFAULT_SOURCE);
  }, [props.data]);

  useEffect(() => {
    if (!props.onChange) {
      return undefined;
    }
    return subscribeDocument((document) => {
      props.onChange?.(document, renderHtmlWithMeta(document, { rootBlockId: 'root' }));
    });
  }, [props.onChange]);

  return (
    <>
      <InspectorDrawer compact={isCompact} />

      <Stack
        sx={{
          marginRight: !isCompact && inspectorDrawerOpen ? `${INSPECTOR_DRAWER_WIDTH}px` : 0,
          height: props.height ?? '100%',
          minHeight: 0,
          minWidth: 0,
          boxSizing: 'border-box',
          width: isCompact ? '100%' : 'auto',
        }}
      >
        <TemplatePanel />
      </Stack>
    </>
  );
}

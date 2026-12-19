import React from 'react';

import { ChevronRightOutlined, TuneOutlined } from '@mui/icons-material';
import { IconButton, Tooltip } from '@mui/material';

import { toggleInspectorDrawerOpen, useInspectorDrawerOpen } from '../../documents/editor/EditorContext';

export default function ToggleInspectorPanelButton() {
  const inspectorDrawerOpen = useInspectorDrawerOpen();
  const label = inspectorDrawerOpen ? 'Hide inspector' : 'Show inspector';

  return (
    <Tooltip title={label}>
      <IconButton
        aria-label={label}
        aria-expanded={inspectorDrawerOpen}
        onClick={toggleInspectorDrawerOpen}
        sx={{ width: { xs: 32, sm: 36 }, height: { xs: 44, sm: 48 }, p: 0, flexShrink: 0 }}
      >
        {inspectorDrawerOpen
          ? <ChevronRightOutlined fontSize="small" />
          : <TuneOutlined fontSize="small" />}
      </IconButton>
    </Tooltip>
  );
}

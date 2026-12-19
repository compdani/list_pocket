import React from 'react';

import { CloseOutlined } from '@mui/icons-material';
import {
  Box, Drawer, IconButton, SxProps, Tab, Tabs, Tooltip,
} from '@mui/material';

import {
  setSidebarTab,
  toggleInspectorDrawerOpen,
  useInspectorDrawerOpen,
  useSelectedSidebarTab,
} from '../../documents/editor/EditorContext';

import ConfigurationPanel from './ConfigurationPanel';
import StylesPanel from './StylesPanel';

export const INSPECTOR_DRAWER_WIDTH = 320;

type InspectorDrawerProps = {
  compact?: boolean;
};

export default function InspectorDrawer({ compact = false }: InspectorDrawerProps) {
  const selectedSidebarTab = useSelectedSidebarTab();
  const inspectorDrawerOpen = useInspectorDrawerOpen();

  const renderCurrentSidebarPanel = () => {
    switch (selectedSidebarTab) {
      case 'block-configuration':
        return <ConfigurationPanel />;
      case 'styles':
        return <StylesPanel />;
      default:
        return null;
    }
  };

  if (!compact && !inspectorDrawerOpen) {
    return null;
  }

  const paperBase = {
    maxWidth: '100%',
    boxSizing: 'border-box',
    display: 'flex',
    flexDirection: 'column',
  } as const;
  const paperSx: SxProps = compact
    ? {
      ...paperBase,
      width: { xs: '100%', sm: INSPECTOR_DRAWER_WIDTH },
      boxShadow: 8,
    }
    : {
      ...paperBase,
      width: INSPECTOR_DRAWER_WIDTH,
      position: 'absolute',
      zIndex: 0,
      height: '100%',
      borderLeft: 1,
      borderColor: 'divider',
      boxShadow: 2,
    };

  return (
    <Drawer
      variant={compact ? 'temporary' : 'persistent'}
      anchor="right"
      className="sidebar"
      open={inspectorDrawerOpen}
      onClose={compact ? toggleInspectorDrawerOpen : undefined}
      sx={compact ? undefined : {
        width: inspectorDrawerOpen ? INSPECTOR_DRAWER_WIDTH : 0,
        flexShrink: 0,
      }}
      slotProps={{
        paper: { sx: paperSx },
      }}
    >
      <Box
        sx={{
          width: '100%',
          height: 49,
          flexShrink: 0,
          borderBottom: 1,
          borderColor: 'divider',
          display: 'flex',
          alignItems: 'center',
        }}
      >
        <Box sx={{ px: 2, flex: 1, minWidth: 0 }}>
          <Tabs
            value={selectedSidebarTab}
            onChange={(_, v) => setSidebarTab(v)}
            sx={{ minHeight: 49, '& .MuiTabs-flexContainer': { height: 49 } }}
          >
            <Tab value="styles" label="Styles" />
            <Tab value="block-configuration" label="Inspect" />
          </Tabs>
        </Box>
        {compact && (
          <Tooltip title="Close inspector">
            <IconButton
              aria-label="Close inspector"
              onClick={toggleInspectorDrawerOpen}
              sx={{ mr: 1, flexShrink: 0 }}
            >
              <CloseOutlined fontSize="small" />
            </IconButton>
          </Tooltip>
        )}
      </Box>
      <Box sx={{ width: '100%', flex: 1, minHeight: 0, overflow: 'auto' }}>
        {renderCurrentSidebarPanel()}
      </Box>
    </Drawer>
  );
}

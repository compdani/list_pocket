import React from 'react';

import { MonitorOutlined, PhoneIphoneOutlined } from '@mui/icons-material';
import { Box, Stack, SxProps, ToggleButton, ToggleButtonGroup, Tooltip } from '@mui/material';
import { Reader } from '@usewaypoint/email-builder';

import EditorBlock from '../../documents/editor/EditorBlock';
import {
  setSelectedScreenSize,
  useDocument,
  useSelectedMainTab,
  useSelectedScreenSize,
} from '../../documents/editor/EditorContext';
import ToggleInspectorPanelButton from '../InspectorDrawer/ToggleInspectorPanelButton';

import DownloadJson from './DownloadJson';
import HtmlPanel from './HtmlPanel';
import ImportJson from './ImportJson';
import JsonPanel from './JsonPanel';
import MainTabsGroup from './MainTabsGroup';

export default function TemplatePanel() {
  const document = useDocument();
  const selectedMainTab = useSelectedMainTab();
  const selectedScreenSize = useSelectedScreenSize();

  let mainBoxSx: SxProps = {
    height: '100%',
  };
  if (selectedScreenSize === 'mobile') {
    mainBoxSx = {
      ...mainBoxSx,
      margin: { xs: '16px auto', sm: '32px auto' },
      width: 'min(370px, calc(100% - 16px))',
      height: 800,
      boxShadow: 2,
    };
  }

  const handleScreenSizeChange = (_: unknown, value: unknown) => {
    switch (value) {
      case 'mobile':
      case 'desktop':
        setSelectedScreenSize(value);
        return;
      default:
        setSelectedScreenSize('desktop');
    }
  };

  const renderMainPanel = () => {
    switch (selectedMainTab) {
      case 'editor':
        return (
          <Box sx={mainBoxSx}>
            <EditorBlock id="root" />
          </Box>
        );
      case 'preview':
        return (
          <Box sx={mainBoxSx}>
            <Reader document={document} rootBlockId="root" />
          </Box>
        );
      case 'html':
        return <HtmlPanel />;
      case 'json':
        return <JsonPanel />;
      default:
        return null;
    }
  };

  return (
    <Stack sx={{ height: '100%', flexDirection: 'column', minWidth: 0 }}>
      <Stack
        sx={{
          height: 49,
          flexShrink: 0,
          borderBottom: 1,
          borderColor: 'divider',
          backgroundColor: 'background.paper',
          top: 0,
          px: { xs: 0.75, sm: 1 },
          flexDirection: 'row',
          justifyContent: 'space-between',
          alignItems: 'center',
          gap: 0.5,
        }}
      >
        <Stack
          direction="row"
          sx={{
            flex: 1,
            minWidth: 0,
            px: { xs: 0, sm: 2 },
            gap: { xs: 0.5, sm: 2 },
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <Stack direction="row" sx={{ minWidth: 0, flexShrink: 1 }}>
            <MainTabsGroup />
          </Stack>
          <Stack
            direction="row"
            sx={{
              gap: { xs: 0.5, sm: 2 },
              alignItems: 'center',
              flexShrink: 0,
            }}
          >
            <DownloadJson />
            <ImportJson />
            <ToggleButtonGroup
              value={selectedScreenSize}
              exclusive
              size="small"
              onChange={handleScreenSizeChange}
              sx={{ flexShrink: 0 }}
            >
              <ToggleButton
                value="desktop"
                aria-label="Desktop view"
                title="Desktop view"
                sx={{ width: { xs: 32, sm: 40 }, height: { xs: 44, sm: 48 }, p: 0 }}
              >
                <Tooltip title="Desktop view">
                  <MonitorOutlined fontSize="small" />
                </Tooltip>
              </ToggleButton>
              <ToggleButton
                value="mobile"
                aria-label="Mobile view"
                title="Mobile view"
                sx={{ width: { xs: 32, sm: 40 }, height: { xs: 44, sm: 48 }, p: 0 }}
              >
                <Tooltip title="Mobile view">
                  <PhoneIphoneOutlined fontSize="small" />
                </Tooltip>
              </ToggleButton>
            </ToggleButtonGroup>
          </Stack>
        </Stack>
        <ToggleInspectorPanelButton />
      </Stack>
      <Box sx={{
        flex: 1, minHeight: 0, overflow: 'auto', minWidth: 0, bgcolor: 'background.default',
      }}
      >
        {renderMainPanel()}
      </Box>
    </Stack>
  );
}

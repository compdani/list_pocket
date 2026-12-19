import React from 'react';

import { CodeOutlined, DataObjectOutlined, EditOutlined, PreviewOutlined } from '@mui/icons-material';
import { Tab, Tabs, Tooltip } from '@mui/material';

import { setSelectedMainTab, useSelectedMainTab } from '../../documents/editor/EditorContext';

const tabSx = {
  minWidth: 32,
  px: { xs: 0.75, sm: 1.5 },
};

export default function MainTabsGroup() {
  const selectedMainTab = useSelectedMainTab();
  const handleChange = (_: unknown, v: unknown) => {
    switch (v) {
      case 'json':
      case 'preview':
      case 'editor':
      case 'html':
        setSelectedMainTab(v);
        return;
      default:
        setSelectedMainTab('editor');
    }
  };

  return (
    <Tabs value={selectedMainTab} onChange={handleChange} sx={{ minWidth: 0 }}>
      <Tab
        value="editor"
        aria-label="Edit"
        label={(
          <Tooltip title="Edit">
            <EditOutlined fontSize="small" />
          </Tooltip>
        )}
        sx={tabSx}
      />
      <Tab
        value="preview"
        aria-label="Preview"
        label={(
          <Tooltip title="Preview">
            <PreviewOutlined fontSize="small" />
          </Tooltip>
        )}
        sx={tabSx}
      />
      <Tab
        value="html"
        aria-label="HTML output"
        label={(
          <Tooltip title="HTML output">
            <CodeOutlined fontSize="small" />
          </Tooltip>
        )}
        sx={tabSx}
      />
      <Tab
        value="json"
        aria-label="JSON output"
        label={(
          <Tooltip title="JSON output">
            <DataObjectOutlined fontSize="small" />
          </Tooltip>
        )}
        sx={tabSx}
      />
    </Tabs>
  );
}

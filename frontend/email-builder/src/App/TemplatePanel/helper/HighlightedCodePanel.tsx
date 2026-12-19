import React, { useEffect, useState } from 'react';

import { Box, useTheme } from '@mui/material';

import { html, json } from './highlighters';

type TextEditorPanelProps = {
  type: 'json' | 'html' | 'javascript';
  value: string;
};
export default function HighlightedCodePanel({ type, value }: TextEditorPanelProps) {
  const theme = useTheme();
  const dark = theme.palette.mode === 'dark';
  const [code, setCode] = useState<string | null>(null);

  useEffect(() => {
    switch (type) {
      case 'html':
        html(value).then(setCode);
        return;
      case 'json':
        json(value).then(setCode);
        return;
      default:
        setCode(null);
    }
  }, [setCode, value, type]);

  if (code === null) {
    return null;
  }

  return (
    <Box
      component="pre"
      sx={{
        m: 0,
        p: 2,
        height: '100%',
        overflow: 'auto',
        fontSize: 12,
        lineHeight: 1.55,
        fontFamily: 'monospace, Menlo, Monaco, "Segoe UI Mono", "Roboto Mono"',
        color: 'text.primary',
        bgcolor: 'background.default',
        '& .hljs-comment, & .hljs-quote': { color: dark ? '#8b949e' : '#6a737d' },
        '& .hljs-keyword, & .hljs-selector-tag, & .hljs-subst': { color: dark ? '#ff7b72' : '#d73a49' },
        '& .hljs-string, & .hljs-doctag, & .hljs-regexp': { color: dark ? '#a5d6ff' : '#032f62' },
        '& .hljs-title, & .hljs-section, & .hljs-selector-id': { color: dark ? '#d2a8ff' : '#6f42c1' },
        '& .hljs-type, & .hljs-class .hljs-title': { color: dark ? '#7ee787' : '#22863a' },
        '& .hljs-attr, & .hljs-variable, & .hljs-template-variable, & .hljs-number, & .hljs-symbol, & .hljs-bullet': {
          color: dark ? '#79c0ff' : '#005cc5',
        },
        '& .hljs-tag, & .hljs-name': { color: dark ? '#7ee787' : '#22863a' },
      }}
      dangerouslySetInnerHTML={{ __html: code }}
      onClick={(ev) => {
        const s = window.getSelection();
        if (s === null) {
          return;
        }
        s.selectAllChildren(ev.currentTarget);
      }}
    />
  );
}

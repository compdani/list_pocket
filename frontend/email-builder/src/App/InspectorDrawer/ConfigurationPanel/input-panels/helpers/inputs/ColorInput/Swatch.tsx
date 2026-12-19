import React from 'react';

import { Box, Button, SxProps } from '@mui/material';

type Props = {
  paletteColors: string[];
  value: string;
  onChange: (value: string) => void;
};

const TILE_BUTTON: SxProps = {
  width: 24,
  height: 24,
};
export default function Swatch({ paletteColors, value, onChange }: Props) {
  const renderButton = (colorValue: string) => {
    return (
      <Button
        key={colorValue}
        aria-label={`Use color ${colorValue}`}
        title={colorValue}
        onClick={() => onChange(colorValue)}
        sx={{
          ...TILE_BUTTON,
          backgroundColor: colorValue,
          border: '1px solid',
          borderColor: value === colorValue ? 'text.primary' : 'divider',
          minWidth: 24,
          display: 'inline-flex',
          '&:hover': {
            backgroundColor: colorValue,
            borderColor: 'text.secondary',
          },
        }}
      />
    );
  };
  return (
    <Box sx={{ width: '100%', display: 'grid', gap: 1, gridTemplateColumns: 'repeat(6, 1fr)' }}>
      {paletteColors.map((c) => renderButton(c))}
    </Box>
  );
}

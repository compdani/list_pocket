import React from 'react';

import { AddOutlined } from '@mui/icons-material';
import { ButtonBase, Typography } from '@mui/material';

type Props = {
  onClick: () => void;
};
export default function PlaceholderButton({ onClick }: Props) {
  return (
    <ButtonBase
      aria-label="Add block"
      onClick={(ev) => {
        ev.stopPropagation();
        onClick();
      }}
      sx={{
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        gap: 1,
        height: 48,
        width: '100%',
        bgcolor: 'action.hover',
        color: 'text.secondary',
        '&:hover': { bgcolor: 'action.selected' },
      }}
    >
      <AddOutlined
        sx={{
          p: 0.25,
          borderRadius: '50%',
          bgcolor: 'primary.main',
          color: 'primary.contrastText',
        }}
        fontSize="small"
      />
      <Typography variant="button">Add block</Typography>
    </ButtonBase>
  );
}

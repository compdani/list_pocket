import React, { useEffect, useState } from 'react';

import { AddOutlined } from '@mui/icons-material';
import { IconButton } from '@mui/material';

type Props = {
  buttonElement: HTMLElement | null;
  onClick: () => void;
};
export default function DividerButton({ buttonElement, onClick }: Props) {
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    function listener({ clientX, clientY }: MouseEvent) {
      if (!buttonElement) {
        return;
      }
      const rect = buttonElement.getBoundingClientRect();
      const rectY = rect.y;
      const bottomX = rect.x;
      const topX = bottomX + rect.width;

      if (Math.abs(clientY - rectY) < 20 && bottomX < clientX && clientX < topX) {
        setVisible(true);
        return;
      }
      setVisible(false);
    }
    window.addEventListener('mousemove', listener);
    return () => {
      window.removeEventListener('mousemove', listener);
    };
  }, [buttonElement, setVisible]);

  return (
    <IconButton
      aria-label="Add block"
      title="Add block"
      size="small"
      onFocus={() => setVisible(true)}
      onBlur={() => setVisible(false)}
      onMouseEnter={() => setVisible(true)}
      onClick={(ev) => {
        ev.stopPropagation();
        setVisible(false);
        onClick();
      }}
      sx={{
        p: 0.5,
        position: 'absolute',
        top: '-12px',
        left: '50%',
        transform: 'translateX(-50%)',
        bgcolor: 'primary.main',
        color: 'primary.contrastText',
        width: 24,
        height: 24,
        opacity: visible ? 1 : 0,
        pointerEvents: visible ? 'auto' : 'none',
        transition: 'opacity 150ms, background-color 150ms',
        boxShadow: 1,
        zIndex: 2,
        '&:hover, &:active, &:focus-visible': {
          bgcolor: 'primary.main',
          color: 'primary.contrastText',
        },
        '@media (hover: none)': {
          opacity: 1,
          pointerEvents: 'auto',
        },
      }}
    >
      <AddOutlined fontSize="small" />
    </IconButton>
  );
}

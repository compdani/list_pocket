import {
  alpha, createTheme, lighten,
} from '@mui/material/styles';

const BRAND_NAVY = '#212443';
const BRAND_BLUE = '#0079CC';
const BRAND_YELLOW = '#F6DC9F';
const BRAND_PURPLE = '#6C0E7C';
const BRAND_BROWN = '#CC996C';
const STANDARD_FONT_FAMILY = '"Inter", sans-serif, "Segoe UI", Roboto, Helvetica, Arial';
const MONOSPACE_FONT_FAMILY = 'monospace, Menlo, Monaco, "Segoe UI Mono", "Roboto Mono"';

export type EmailBuilderThemeMode = 'light' | 'dark';

export function createAppTheme(mode: EmailBuilderThemeMode = 'light') {
  const isDark = mode === 'dark';
  const primary = isDark ? '#6cddbd' : '#08735f';
  const primaryContrast = isDark ? '#00382d' : '#ffffff';
  const success = isDark ? '#7dd3a0' : '#1b7f4a';
  const error = isDark ? '#ffb4ab' : '#b3261e';
  const info = isDark ? '#7cc4fa' : '#2867bd';
  const border = isDark ? '#3a4652' : '#DCE4EA';

  const baseTheme = createTheme({
    palette: {
      mode,
      background: {
        default: isDark ? '#101418' : '#f5f7f9',
        paper: isDark ? '#191f25' : '#ffffff',
      },
      text: {
        primary: isDark ? '#edf2f6' : '#1F1F21',
        secondary: isDark ? '#a3b6c6' : '#4F4F4F',
      },
    },
    typography: {
      fontFamily: STANDARD_FONT_FAMILY,
    },
  });

  return createTheme(baseTheme, {
  palette: {
    brand: {
      navy: BRAND_NAVY,
      blue: primary,
      red: error,
      green: success,
      yellow: BRAND_YELLOW,
      purple: BRAND_PURPLE,
      brown: BRAND_BROWN,
    },
    success: {
      main: success,
      light: lighten(success, 0.15),
      dark: isDark ? '#4a9a6f' : '#145f38',
    },
    error: {
      main: error,
      light: lighten(error, 0.15),
      dark: isDark ? '#c76d66' : '#8c1c17',
    },
    cadet: isDark ? {
      100: '#1b232b',
      200: '#222a32',
      300: '#303a45',
      400: '#4c5b6b',
      500: '#8a9bab',
    } : {
      100: '#F9FAFB',
      200: '#F2F5F7',
      300: '#DCE4EA',
      400: '#A8BBCA',
      500: '#6A8BA4',
    },
    highlight: {
      100: lighten(BRAND_YELLOW, 0.8),
      200: lighten(BRAND_YELLOW, 0.6),
      300: lighten(BRAND_YELLOW, 0.4),
      400: lighten(BRAND_YELLOW, 0.2),
      500: BRAND_YELLOW,
    },
    info: {
      main: info,
    },
    primary: {
      main: primary,
      contrastText: primaryContrast,
    },
  },
  components: {
    MuiCssBaseline: {
      styleOverrides: `
        address {
          font-style: normal;
        }
        fieldset {
          border: none;
          padding: 0;
        }
        pre {
          font-family: ${MONOSPACE_FONT_FAMILY};
          white-space: pre-wrap;
          font-size: 12px;
        }
      `,
    },
    MuiAlert: {
      styleOverrides: {
        root: {
          fontSize: baseTheme.typography.pxToRem(14),
          variants: [
            {
              props: { variant: 'filled', color: 'success' },
              style: { backgroundColor: success },
            },
          ],
        },
        action: {
          paddingTop: 0,
          marginRight: 0,
        },
      },
    },
    MuiStepLabel: {
      styleOverrides: {
        label: {
          fontWeight: baseTheme.typography.fontWeightMedium,
        },
      },
    },
    MuiDialog: {
      defaultProps: {
        fullWidth: true,
      },
    },
    MuiDialogContent: {
      styleOverrides: {
        root: {
          paddingTop: baseTheme.spacing(1),
          paddingBottom: baseTheme.spacing(2),
        },
      },
    },
    MuiDialogTitle: {
      defaultProps: {
        variant: 'h4',
      },
      styleOverrides: {
        root: {
          paddingTop: baseTheme.spacing(3),
          paddingBottom: baseTheme.spacing(1),
        },
      },
    },
    MuiDialogActions: {
      styleOverrides: {
        root: {
          borderTop: '1px solid',
          borderTopColor: baseTheme.palette.divider,
          marginTop: baseTheme.spacing(2.5),
          padding: `${baseTheme.spacing(1.5)} ${baseTheme.spacing(3)}`,
        },
      },
    },
    MuiTableCell: {
      styleOverrides: {
        root: {
          ...baseTheme.typography.body2,
          borderColor: baseTheme.palette.divider,
        },
        head: {
          ...baseTheme.typography.overline,
          fontWeight: baseTheme.typography.fontWeightMedium,
          letterSpacing: '0.075em',
          color: baseTheme.palette.text.secondary,
        },
      },
    },
    MuiTableRow: {
      styleOverrides: {
        root: {
          '&:last-child td': {
            borderBottom: 0,
          },
        },
      },
    },
    MuiAvatar: {
      styleOverrides: {
        root: {
          textTransform: 'uppercase',
          fontSize: baseTheme.typography.pxToRem(14),
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          '&.MuiChip-filled.MuiChip-colorError, &.MuiChip-filled.MuiChip-colorSuccess': {
            fill: baseTheme.palette.primary.contrastText,
          },
          '&.MuiChip-sizeSmall > .MuiChip-icon': {
            fontSize: 14,
            marginLeft: baseTheme.spacing(1),
          },
          variants: [
            {
              props: { color: 'secondary' },
              style: {
                borderColor: baseTheme.palette.grey[400],
                color: baseTheme.palette.text.secondary,
              },
            },
          ],
        },
        sizeSmall: {
          borderRadius: baseTheme.spacing(0.5),
          fontSize: 12,
        },
        label: {
          fontWeight: baseTheme.typography.fontWeightMedium,
        },
      },
    },
    MuiDrawer: {
      defaultProps: {
        slotProps: {
          paper: {
            elevation: 2,
          }
        },
      },
    },
    MuiTooltip: {
      styleOverrides: {
        tooltip: {
          fontSize: baseTheme.typography.pxToRem(12),
          backgroundColor: isDark ? '#edf2f6' : alpha(baseTheme.palette.text.primary, 0.9),
            color: isDark ? '#101418' : '#ffffff',
        },
      },
    },
    MuiSlider: {
      styleOverrides: {
        root: {
          height: 1,
        },
        track: {
          height: 1,
          border: 'none',
        },
        rail: {
          height: 1,
          backgroundColor: baseTheme.palette.grey[500],
        },
        mark: {
          backgroundColor: baseTheme.palette.grey[500],
        },
        markActive: {
          height: 0,
        },
        thumb: {
          height: 16,
          width: 16,
          cursor: 'col-resize',
          '&:hover, &.Mui-active, &.Mui-focusVisible': {
            boxShadow: `0 0 0 4px ${alpha(BRAND_BLUE, 0.2)}`,
          },
          '&:before': {
            display: 'none',
          },
        },
      },
    },
    MuiPaper: {
      defaultProps: {
        elevation: 2,
        square: true,
      },
    },
    MuiButtonBase: {
      defaultProps: {
        disableTouchRipple: true,
        focusRipple: true,
      },
      styleOverrides: {
        root: {
          "&.MuiButton-contained.MuiButton-colorSecondary.Mui-disabled": {
            backgroundColor: baseTheme.palette.grey[100],
          },
        },
      },
    },
    MuiButtonGroup: {
      defaultProps: {
        disableElevation: true,
      },
    },
    MuiIconButton: {
      styleOverrides: {
        root: {
          variants: [
            {
              props: { edge: 'start' },
              style: { marginLeft: baseTheme.spacing(-1) },
            },
            {
              props: { color: 'secondary' },
              style: { color: baseTheme.palette.grey[500] },
            },
          ],
        },
      },
    },
    MuiButton: {
      defaultProps: {
        disableElevation: true,
      },
      styleOverrides: {
        root: {
          variants: [
            {
              props: { variant: 'text', color: 'primary' },
              style: { color: baseTheme.palette.text.primary },
            },
            {
              props: { variant: 'text', color: 'secondary' },
              style: { color: baseTheme.palette.text.secondary },
            },
            {
              props: { variant: 'outlined', color: 'primary' },
              style: {
                borderColor: baseTheme.palette.grey[300],
                color: baseTheme.palette.text.primary,
                '&:hover, &:active, &:focus': {
                  borderColor: baseTheme.palette.text.secondary,
                  color: baseTheme.palette.text.primary,
                },
              },
            },
            {
              props: { variant: 'contained', color: 'secondary' },
              style: {
                backgroundColor: baseTheme.palette.background.paper,
                border: `1px solid ${baseTheme.palette.divider}`,
                color: baseTheme.palette.text.primary,
                '&:hover, &:active, &:focus': {
                  backgroundColor: baseTheme.palette.background.paper,
                  borderColor: baseTheme.palette.text.secondary,
                  color: baseTheme.palette.text.primary,
                },
              },
            },
          ],
        },
      },
    },
    MuiToggleButton: {
      styleOverrides: {
        root: {
          paddingLeft: baseTheme.spacing(1.5),
          paddingRight: baseTheme.spacing(1.5),
        },
      },
    },
    MuiInputBase: {
      styleOverrides: {
        root: {
          '&:not(.Mui-disabled, .Mui-error):before': {
            borderBottom: `1px solid ${isDark ? '#5b6670' : baseTheme.palette.grey[400]}`,
          },
          '&:hover:not(.Mui-disabled, .Mui-error):before': {
            borderBottom: `1px solid ${isDark ? '#7b8794' : baseTheme.palette.grey[500]} !important`,
          },
          '&:after': {
            borderBottom: `1px solid ${baseTheme.palette.text.primary} !important`,
          },
          '&.MuiOutlinedInput-root:not(.Mui-error)': {
            '& fieldset': {
              borderColor: border,
              transition: 'border-color 0.2s',
            },
          },
          '&.MuiOutlinedInput-root:not(.Mui-disabled, .Mui-error)': {
            '&:hover fieldset': {
              borderColor: isDark ? '#5b6670' : baseTheme.palette.grey[400],
            },
            '&.Mui-focused fieldset': {
              borderColor: baseTheme.palette.text.secondary,
              borderWidth: 1,
            },
          },
        },
        input: {
          fontSize: baseTheme.typography.pxToRem(14),
          '&.Mui-disabled': {
            WebkitTextFillColor: 'inherit',
            color: baseTheme.palette.text.secondary,
          },
        },
      },
    },
    MuiOutlinedInput: {
      styleOverrides: {
        notchedOutline: {
          '& legend': {
            fontSize: '0.85em',
            maxWidth: '100%',
          },
        },
      },
    },
    MuiInputAdornment: {
      styleOverrides: {
        root: {
          '& .MuiTypography-root': {
            fontSize: baseTheme.typography.pxToRem(14),
            color: baseTheme.palette.text.secondary,
          },
        },
      },
    },
    MuiInputLabel: {
      defaultProps: {
        shrink: true,
      },
      styleOverrides: {
        shrink: {
          transform: 'scale(0.85)',
          fontWeight: baseTheme.typography.fontWeightMedium,
          '&.Mui-focused': {
            color: baseTheme.palette.text.primary,
          },
          '&.MuiInputLabel-standard': {
            transform: 'translate(0, -4px) scale(0.85)',
            color: baseTheme.palette.text.secondary,
          },
          '&.MuiInputLabel-outlined': {
            transform: 'translate(15px, -8px) scale(0.85)',
          },
        },
      },
    },
    MuiTabs: {
      defaultProps: {
        variant: 'scrollable',
      },
      styleOverrides: {
        indicator: {
          height: 1,
          backgroundColor: baseTheme.palette.text.primary,
        },
      },
    },
    MuiTab: {
      styleOverrides: {
        root: {
          textTransform: 'none',
          minWidth: baseTheme.spacing(2),
          paddingLeft: baseTheme.spacing(1.5),
          paddingRight: baseTheme.spacing(1.5),
          fontSize: baseTheme.typography.pxToRem(14),
          fontFamily: baseTheme.typography.fontFamily,
          lineHeight: 1.5,
          fontWeight: baseTheme.typography.fontWeightMedium,
          transition: 'color 0.2s',
          '&.Mui-selected': {
            color: baseTheme.palette.text.primary,
          },
          '&:hover': {
            color: baseTheme.palette.text.primary,
          },
        },
      },
    },
    MuiCard: {
      styleOverrides: {
        root: {
          borderRadius: 0,
        },
      },
    },
    MuiCardHeader: {
      styleOverrides: {
        title: {
          fontSize: baseTheme.typography.pxToRem(18),
          fontWeight: baseTheme.typography.fontWeightMedium,
        },
      },
    },
  },
  typography: {
    fontFamily: baseTheme.typography.fontFamily,
    h1: {
      fontFamily: baseTheme.typography.fontFamily,
      fontSize: baseTheme.typography.pxToRem(40),
      lineHeight: 1.2,
      letterSpacing: '-0.02em',
      fontWeight: baseTheme.typography.fontWeightMedium,
    },
    h2: {
      fontFamily: baseTheme.typography.fontFamily,
      fontSize: baseTheme.typography.pxToRem(32),
      lineHeight: 1.2,
      letterSpacing: '-0.02em',
      fontWeight: baseTheme.typography.fontWeightMedium,
    },
    h3: {
      fontFamily: baseTheme.typography.fontFamily,
      fontSize: baseTheme.typography.pxToRem(24),
      lineHeight: 1.5,
      letterSpacing: '-0.01em',
      fontWeight: baseTheme.typography.fontWeightMedium,
    },
    h4: {
      fontFamily: baseTheme.typography.fontFamily,
      fontSize: baseTheme.typography.pxToRem(20),
      lineHeight: 1.5,
      letterSpacing: '-0.01em',
      fontWeight: baseTheme.typography.fontWeightMedium,
    },
    h5: {
      fontFamily: baseTheme.typography.fontFamily,
      fontSize: baseTheme.typography.pxToRem(18),
      lineHeight: 1.5,
      letterSpacing: '-0.01em',
      fontWeight: baseTheme.typography.fontWeightMedium,
    },
    h6: {
      fontFamily: baseTheme.typography.fontFamily,
      fontSize: baseTheme.typography.pxToRem(16),
      lineHeight: 1.5,
      letterSpacing: '-0.005em',
      fontWeight: baseTheme.typography.fontWeightMedium,
    },
    body1: {
      fontSize: baseTheme.typography.pxToRem(14),
    },
    body2: {
      fontSize: baseTheme.typography.pxToRem(12),
    },
    overline: {
      fontWeight: baseTheme.typography.fontWeightMedium,
      letterSpacing: '0.05em',
    },
    button: {
      textTransform: 'none',
      fontWeight: baseTheme.typography.fontWeightMedium,
      lineHeight: 1.5,
    },
    caption: {
      letterSpacing: 0,
      lineHeight: 1.5,
    },
  },
  shadows: [
    'none',
    '0px 4px 15px rgba(33, 36, 67, 0.04), 0px 0px 2px rgba(33, 36, 67, 0.04), 0px 0px 1px rgba(33, 36, 67, 0.04)',
    '0px 10px 20px rgba(33, 36, 67, 0.04), 0px 2px 6px rgba(33, 36, 67, 0.04), 0px 0px 1px rgba(33, 36, 67, 0.04)',
    '0px 16px 24px rgba(33, 36, 67, 0.05), 0px 2px 6px rgba(33, 36, 67, 0.05), 0px 0px 1px rgba(33, 36, 67, 0.05)',
    '0px 24px 32px rgba(33, 36, 67, 0.06), 0px 16px 24px rgba(33, 36, 67, 0.06), 0px 4px 8px rgba(33, 36, 67, 0.06)',
    ...Array(20).fill(isDark ? '0px 12px 28px rgba(0, 0, 0, 0.45), 0px 4px 10px rgba(0, 0, 0, 0.32)' : '0px 12px 28px rgba(33, 36, 67, 0.16), 0px 4px 10px rgba(33, 36, 67, 0.10)'),
  ],
  });
}

export default createAppTheme();

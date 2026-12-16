import 'vuetify/styles';

import { h } from 'vue';
import { createVuetify } from 'vuetify';
import { aliases, mdi } from 'vuetify/iconsets/mdi-svg';
import iconPaths from './icons';

// Theme choice ('system' follows the OS setting), remembered per browser.
const THEME_KEY = 'listpocket.theme';
export const THEME_CHOICES = ['system', 'light', 'dark'];

export function storedThemeChoice() {
  try {
    const v = localStorage.getItem(THEME_KEY);
    return THEME_CHOICES.includes(v) ? v : 'system';
  } catch {
    return 'system';
  }
}

export function saveThemeChoice(choice) {
  try {
    localStorage.setItem(THEME_KEY, choice);
  } catch {
    // Storage unavailable (private mode); the choice lasts for this session.
  }
}

// Resolve `mdi-*` names to bundled SVG paths instead of loading the full
// Material Design Icons webfont. Vuetify's own aliases are already SVG paths.
const mdiNamed = {
  component: (props) => {
    const path = iconPaths[props.icon];
    if (!path && import.meta.env.DEV && String(props.icon).startsWith('mdi-')) {
      console.warn(`Icon "${props.icon}" is not in src/plugins/icons.js`);
    }
    return h(mdi.component, { ...props, icon: path || props.icon });
  },
};

export default createVuetify({
  icons: {
    defaultSet: 'mdi',
    aliases,
    sets: {
      mdi: mdiNamed,
    },
  },
  theme: {
    defaultTheme: storedThemeChoice(),
    themes: {
      light: {
        colors: {
          primary: '#08735f',
          secondary: '#526678',
          background: '#f5f7f9',
          surface: '#ffffff',
          'on-surface': '#182636',
          'on-background': '#182636',
          'surface-light': '#f1f4f7',
          info: '#2867bd',
          error: '#b3261e',
          success: '#1b7f4a',
          warning: '#9a6700',
          // Palette colors used by name in templates (the color pack is off).
          grey: '#757575',
          orange: '#e65100',
          'deep-purple': '#5e35b1',
        },
      },
      dark: {
        dark: true,
        colors: {
          primary: '#6cddbd',
          secondary: '#a3b6c6',
          background: '#101418',
          surface: '#191f25',
          'on-surface': '#edf2f6',
          'on-background': '#edf2f6',
          'surface-light': '#222a32',
          error: '#ffb4ab',
          success: '#7dd3a0',
          warning: '#f0c060',
          info: '#7cc4fa',
          grey: '#9e9e9e',
          orange: '#ffb74d',
          'deep-purple': '#b39ddb',
        },
      },
    },
  },
  defaults: {
    global: {
      density: 'comfortable',
    },
    VCard: {
      rounded: 'lg',
      elevation: 0,
    },
    VBtn: {
      rounded: 'lg',
      variant: 'outlined',
      style: 'text-transform: none; letter-spacing: normal;',
    },
    VTextField: {
      color: 'primary',
      variant: 'outlined',
      density: 'comfortable',
    },
    VTextarea: {
      color: 'primary',
      variant: 'outlined',
      density: 'comfortable',
    },
    VSelect: {
      color: 'primary',
      variant: 'outlined',
      density: 'comfortable',
    },
    VCombobox: {
      color: 'primary',
      variant: 'outlined',
      density: 'comfortable',
    },
    VAutocomplete: {
      color: 'primary',
      variant: 'outlined',
      density: 'comfortable',
    },
    VSheet: {
      rounded: 'lg',
    },
    VChip: {
      rounded: 'lg',
      size: 'small',
    },
  },
});

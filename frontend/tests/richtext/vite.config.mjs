import vue from '@vitejs/plugin-vue';
import vuetify from 'vite-plugin-vuetify';
import path from 'node:path';

export default {
  base: './',
  resolve: { alias: { '@': path.resolve('../../src') } },
  plugins: [vue(), vuetify({ autoImport: true })],
};

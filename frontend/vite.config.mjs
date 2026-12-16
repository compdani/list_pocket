import vue from '@vitejs/plugin-vue';
import { defineConfig, loadEnv } from 'vite';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vuetify from 'vite-plugin-vuetify';

const __dirname = path.dirname(fileURLToPath(import.meta.url));

// https://vitejs.dev/config/
export default defineConfig(({ _, mode }) => {
  const env = loadEnv(mode, process.cwd(), '');
  const apiTarget = env.LISTPOCKET_API_URL || 'http://127.0.0.1:9000';
  return {
    plugins: [
      // Login can return /admin. Match Go's canonical redirect before Vite
      // rejects a path missing its configured base's trailing slash.
      {
        name: 'admin-base-redirect',
        configureServer(server) {
          server.middlewares.use((req, res, next) => {
            if (!/^\/admin(?:\?|$)/.test(req.url)) return next();
            res.writeHead(302, { Location: req.url.replace('/admin', '/admin/') });
            res.end();
          });
        },
      },
      // The agent panel is a framework-free custom element (the agent-panel package).
      vue({ template: { compilerOptions: { isCustomElement: (tag) => ['agent-panel', 'agent-page', 'lp-agent-panel', 'lp-agent-page'].includes(tag) } } }),
      vuetify({ autoImport: true, styles: { configFile: 'src/styles/settings.scss' } }),
    ],
    base: '/admin/',
    mode,
    resolve: {
      alias: [
        { find: '@', replacement: path.resolve(__dirname, './src') },
      ],
    },
    define: {
      __VUE_OPTIONS_API__: true,
      __VUE_PROD_DEVTOOLS__: false,
      __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: false,
    },
    build: {
      assetsDir: 'static',
      rollupOptions: {
        output: {
          manualChunks(id) {
            if (!id.includes('node_modules')) {
              return undefined;
            }
            if (id.includes('grapesjs')) {
              return 'grapesjs';
            }
            // Language packs are imported on demand by CodeEditor; forcing them
            // into the shared chunk would load every grammar up front anyway.
            if (id.includes('@codemirror/lang-')) {
              return undefined;
            }
            if (id.includes('@codemirror') || id.includes('/codemirror/')) {
              return 'codemirror';
            }
            // Keep the Vue runtime in its own chunk; otherwise it gets merged
            // into vue-flow and that whole chunk is preloaded on every page.
            if (/node_modules\/(@vue\/|vue\/|vue-router|vuex|vue-i18n|@intlify)/.test(id)) {
              return 'vue';
            }
            if (id.includes('@vue-flow')) {
              return 'vue-flow';
            }
            if (id.includes('chart.js') || id.includes('vue-chartjs')) {
              return 'charts';
            }
            return undefined;
          },
        },
      },
    },
    server: {
      port: env.LISTPOCKET_FRONTEND_PORT || 8080,
      proxy: {
        '^/$': {
          target: apiTarget,
        },
        '^/(api|mailapi|webhooks|subscription|public|health)': {
          target: apiTarget,
        },
        '^/admin/setup': {
          target: apiTarget,
        },
        '^/admin/plugin-assets': {
          target: apiTarget,
        },
        '^/(admin\/custom\.(css|js))': {
          target: apiTarget,
        },
        // Built-in docs site + OpenAPI (same origin as API in production)
        '^/docs': {
          target: apiTarget,
        },
        '^/openapi.yaml': {
          target: apiTarget,
        },
        '^/swagger': {
          target: apiTarget,
        },
      },
    },
  };
});

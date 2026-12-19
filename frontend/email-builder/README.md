# List Pocket email builder

This directory contains List Pocket's visual email block editor. It adapts [`@usewaypoint/email-builder`](https://github.com/usewaypoint/email-builder-js) with React and MUI and builds a UMD bundle that the admin UI mounts in an iframe (`src/components/VisualEditor.vue`).

## Build

```bash
npm install
npx vite build
cp dist/email-builder.umd.js ../public/static/email-builder/email-builder.umd.js
```

The admin serves the copied bundle at `/admin/static/email-builder/email-builder.umd.js`; `VisualEditor.vue` calls its `render`, `setDocument`, and `resetDocument` exports. The built file is committed, so update it whenever the editor source or dependencies change.

The editor adapts its light/dark theme to the host List Pocket application when embedded (and to the OS preference in the standalone preview), uses the host's teal primary palette, and exposes an accessible narrow-screen inspector.

For local UI work, run `npx vite` (or `npm run dev`) in this directory and open the URL it prints.

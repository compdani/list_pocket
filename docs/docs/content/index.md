# Introduction

[![List Pocket](images/logo.svg)](https://github.com/compdani/list_pocket)

**List Pocket** is a self-hosted newsletter, messaging, and contact platform. Campaigns, lists, and subscribers remain the core, with an inbox, CRM boards and tasks, workflows, an AI agent and assistant, WhatsApp, and a plugin host on top. It runs entirely on **embedded [PocketBase](https://pocketbase.io)** — auth, collections, realtime, and the app’s SQL layer (SQLite under the hood). There is no separate PostgreSQL or other external database server.

The admin UI is a **Vue 3 + Vuetify 3** app served at `/admin/`; the server is a single **Go** binary. Public subscription, tracking, archive, documentation, OpenAPI/Swagger, chat, and MCP routes are served from the same process.

## Developers

List Pocket is free and open source software licensed under AGPLv3. See the [GitHub repository](https://github.com/compdani/list_pocket) and the [developer setup](developer-setup.md). The backend is Go; the frontend is Vue with Vuetify.

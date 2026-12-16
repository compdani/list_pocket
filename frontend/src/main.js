import { createApp, h } from 'vue';
import { createI18n } from 'vue-i18n';

import App from './App.vue';
import router from './router';
import store from './store';
import * as api from './api';
import Utils from './utils';
import { docsUrl } from './utils/docs';
import { isSuperAdmin } from './utils/auth';
import { events } from './utils/events';
import vuetify from './plugins/vuetify';
import { initPluginHost, mergePluginMessages } from './pluginHost';
import PluginSlot from './pluginHost/PluginSlot.vue';

const i18n = createI18n({
  legacy: false,
  locale: 'en',
  fallbackLocale: 'en',
  flatJson: true,
  messages: {},
});
const eventBus = events;

const NAMED_PLACEHOLDER_RE = /\{([A-Za-z_][A-Za-z0-9_]*)\}/g;
const SIMPLE_PLACEHOLDER_RE = /\{([^{}]+)\}/g;
const PLACEHOLDER_TOKEN_PREFIX = '__LISTPOCKET_I18N_PLACEHOLDER_';

function isNamedPlaceholderName(value) {
  return /^[A-Za-z_][A-Za-z0-9_]*$/.test(value);
}

function isPlaceholderCandidate(value) {
  return /^[^"'`:[\].,{}\s]+$/.test(value);
}

function extractNamedPlaceholders(message) {
  const placeholders = [];
  if (typeof message !== 'string') {
    return placeholders;
  }

  message.replace(NAMED_PLACEHOLDER_RE, (_, name) => {
    placeholders.push(name);
    return _;
  });

  return placeholders;
}

function normalizeLocaleMessage(message, referenceMessage) {
  if (typeof message !== 'string' || message.length === 0) {
    return message;
  }

  const referencePlaceholders = extractNamedPlaceholders(referenceMessage);
  let placeholderIndex = 0;

  let normalized = message.replace(SIMPLE_PLACEHOLDER_RE, (match, inner) => {
    const token = inner.trim();
    const expected = referencePlaceholders[placeholderIndex];

    if (isNamedPlaceholderName(token)) {
      placeholderIndex += 1;
      if (expected && !referencePlaceholders.includes(token)) {
        return `{${expected}}`;
      }
      return match;
    }

    if (!expected || !isPlaceholderCandidate(token)) {
      return match;
    }

    placeholderIndex += 1;
    return `{${expected}}`;
  });

  const protectedPlaceholders = [];
  normalized = normalized.replace(NAMED_PLACEHOLDER_RE, (match) => {
    const token = `${PLACEHOLDER_TOKEN_PREFIX}${protectedPlaceholders.length}__`;
    protectedPlaceholders.push(match);
    return token;
  });

  normalized = normalized
    .replace(/\{/g, "{'{'}")
    .replace(/\}/g, "{'}'}")
    .replace(/@/g, "{'@'}");

  protectedPlaceholders.forEach((placeholder, index) => {
    normalized = normalized.replace(`${PLACEHOLDER_TOKEN_PREFIX}${index}__`, placeholder);
  });

  return normalized;
}

function normalizeLocaleMessages(messages, referenceMessages = {}) {
  if (Array.isArray(messages)) {
    return messages.map((value, index) => normalizeLocaleMessages(
      value,
      Array.isArray(referenceMessages) ? referenceMessages[index] : undefined,
    ));
  }

  if (!messages || typeof messages !== 'object') {
    return messages;
  }

  return Object.fromEntries(Object.entries(messages).map(([key, value]) => {
    const referenceValue = referenceMessages && typeof referenceMessages === 'object'
      ? referenceMessages[key]
      : undefined;

    if (typeof value === 'string') {
      return [
        key,
        normalizeLocaleMessage(value, typeof referenceValue === 'string' ? referenceValue : ''),
      ];
    }

    if (value && typeof value === 'object') {
      return [key, normalizeLocaleMessages(value, referenceValue)];
    }

    return [key, value];
  }));
}

// Boot loads English twice (the auth-page preload, then the configured
// locale's fallback), so share one in-flight/settled request per locale.
// Failed requests are forgotten so a later call can retry.
const langRequests = new Map();
function fetchLang(locale) {
  if (!langRequests.has(locale)) {
    const req = api.getLang(locale);
    langRequests.set(locale, req);
    req.catch(() => langRequests.delete(locale));
  }
  return langRequests.get(locale);
}

async function loadLocaleMessages(locale) {
  const [localeResult, defaultLocaleResult] = await Promise.allSettled([
    fetchLang(locale),
    locale === 'en' ? Promise.resolve(null) : fetchLang('en'),
  ]);

  if (localeResult.status !== 'fulfilled') {
    throw localeResult.reason;
  }

  const rawLocaleMessages = localeResult.value;
  const rawDefaultMessages = locale === 'en' || defaultLocaleResult.status !== 'fulfilled'
    ? rawLocaleMessages
    : defaultLocaleResult.value;

  const defaultMessages = normalizeLocaleMessages(rawDefaultMessages, rawDefaultMessages);
  const localeMessages = locale === 'en'
    ? defaultMessages
    : normalizeLocaleMessages(rawLocaleMessages, defaultMessages);

  return { defaultMessages, localeMessages };
}

function getRawLocaleMessage(messages, key) {
  if (!messages || !key) {
    return null;
  }

  if (Object.prototype.hasOwnProperty.call(messages, key)) {
    return messages[key];
  }

  return key.split('.').reduce((value, segment) => {
    if (!value || typeof value !== 'object') {
      return null;
    }

    return value[segment];
  }, messages);
}

function renderRawLocaleMessage(rawMessage, methodName, args) {
  if (typeof rawMessage !== 'string') {
    return rawMessage;
  }

  let namedValues = {};
  if (methodName === 'tc') {
    namedValues = args.find((arg, index) => index > 0 && arg && typeof arg === 'object' && !Array.isArray(arg)) || {};
  } else {
    namedValues = args.find((arg) => arg && typeof arg === 'object' && !Array.isArray(arg)) || {};
  }

  return rawMessage
    .replace(NAMED_PLACEHOLDER_RE, (match, name) => (
      Object.prototype.hasOwnProperty.call(namedValues, name) ? String(namedValues[name]) : match
    ))
    .replace(/\{'@'\}/g, '@')
    .replace(/\{'\{'\}/g, '{')
    .replace(/\{'\}'\}/g, '}');
}

function isI18nSyntaxError(err) {
  if (!err) {
    return false;
  }

  const message = String(err.message || err);
  return err.name === 'SyntaxError'
    || message.includes('placeholder')
    || message.includes('linked format')
    || message.includes('lexical')
    || message.includes('Unexpected');
}

function withI18nFallback(methodName) {
  const translate = methodName === 'tc'
    ? (key, choice, named) => i18n.global.t(key, choice, named)
    : i18n.global[methodName];
  const fallbackTarget = methodName === 'tc' ? i18n.global.t : null;
  let original = (key) => key;
  if (typeof translate === 'function') {
    original = translate.bind(i18n.global);
  } else if (typeof fallbackTarget === 'function') {
    original = fallbackTarget.bind(i18n.global);
  }

  return (key, ...args) => {
    try {
      if (methodName === 'tc' && typeof translate !== 'function') {
        return original(key);
      }
      return original(key, ...args);
    } catch (err) {
      if (!isI18nSyntaxError(err)) {
        throw err;
      }

      const { locale } = i18n.global;
      const localeKey = typeof locale === 'string' ? locale : locale && locale.value;
      const messages = localeKey ? i18n.global.getLocaleMessage(localeKey) : {};
      const rawMessage = getRawLocaleMessage(messages, key);
      return typeof rawMessage === 'string'
        ? renderRawLocaleMessage(rawMessage, methodName, args)
        : key;
    }
  };
}

function setI18nLocale(locale) {
  if (typeof i18n.global.locale === 'string') {
    i18n.global.locale = locale;
    return;
  }

  i18n.global.locale.value = locale;
}

function applyLocaleMessages(locale, defaultMessages, localeMessages) {
  i18n.global.setLocaleMessage('en', defaultMessages);
  setI18nLocale(locale);
  i18n.global.setLocaleMessage(locale, localeMessages);
  mergePluginMessages(locale);
  sharedUtils.updateRelativeTimeLocale();
}

i18n.global.t = withI18nFallback('t');
i18n.global.tc = withI18nFallback('tc');

const sharedUtils = new Utils(i18n.global);
let vueApp = null;
let configLocaleApplied = false;

async function preloadEnglishMessages() {
  const { defaultMessages, localeMessages } = await loadLocaleMessages('en');
  if (configLocaleApplied) {
    return;
  }
  applyLocaleMessages('en', defaultMessages, localeMessages);
}

async function initConfig(rootProxy) {
  const proxy = rootProxy;
  if (!api.isAuthenticated()) {
    const unauthorized = new Error('missing auth profile');
    unauthorized.status = 401;
    throw unauthorized;
  }

  // Refresh grants after role edits and migrations, even for existing sessions.
  const [cfg, profile] = await Promise.all([api.getServerConfig(), api.refreshUserProfile()]);
  const { defaultMessages, localeMessages } = await loadLocaleMessages(cfg.lang);
  applyLocaleMessages(cfg.lang, defaultMessages, localeMessages);
  configLocaleApplied = true;

  proxy.$utils = sharedUtils;
  proxy.$api = api;
  proxy.$events = eventBus;
  proxy.$t = i18n.global.t;
  proxy.$tc = i18n.global.tc;
  proxy.$isSuperAdmin = () => isSuperAdmin(profile);
  proxy.$can = (...perms) => {
    if (isSuperAdmin(profile)) {
      return true;
    }

    const userPerms = Array.isArray(profile.userRole && profile.userRole.permissions)
      ? profile.userRole.permissions
      : [];

    return perms.some((perm) => {
      if (perm.endsWith('*')) {
        const group = `${perm.split(':')[0]}:`;
        return userPerms.some((p) => p.startsWith(group));
      }
      return userPerms.includes(perm);
    });
  };

  proxy.$canList = (id, perm) => {
    if (isSuperAdmin(profile)) {
      return true;
    }

    const can = proxy.$can('lists:get_all', 'lists:manage_all');
    if (can) {
      return true;
    }
    const listPerms = Array.isArray(profile.listRole && profile.listRole.lists)
      ? profile.listRole.lists
      : [];
    const targetID = typeof id === 'string' ? id : String(id);
    return listPerms.some((list) => String(list.id) === targetID && list.permissions.includes(perm));
  };

  if (vueApp) {
    vueApp.config.globalProperties.$utils = sharedUtils;
    vueApp.config.globalProperties.$api = api;
    vueApp.config.globalProperties.$events = eventBus;
    vueApp.config.globalProperties.$t = i18n.global.t;
    vueApp.config.globalProperties.$tc = i18n.global.tc;
    vueApp.config.globalProperties.$can = proxy.$can;
    vueApp.config.globalProperties.$canList = proxy.$canList;
    vueApp.config.globalProperties.$isSuperAdmin = proxy.$isSuperAdmin;
    vueApp.config.globalProperties.$docsUrl = docsUrl;
  }

  const to = router.currentRoute.value;
  const title = resolveRouteTitle(to);
  document.title = title ? `${title} listpocket` : 'listpocket';

  proxy.isLoaded = true;
}

function getAdminBasePath() {
  const baseURL = import.meta.env.BASE_URL || '/';
  if (baseURL === '/') {
    return '';
  }
  return baseURL.replace(/\/$/, '');
}

function isAuthPath(pathname = window.location.pathname) {
  const adminBase = getAdminBasePath();
  const normalizedPath = pathname || '/';

  if (!adminBase) {
    return normalizedPath === '/login'
      || normalizedPath === '/login/twofa'
      || normalizedPath === '/forgot'
      || normalizedPath === '/confirm-email'
      || normalizedPath === '/reset';
  }

  return normalizedPath === `${adminBase}/login`
    || normalizedPath === `${adminBase}/login/twofa`
    || normalizedPath === `${adminBase}/forgot`
    || normalizedPath === `${adminBase}/confirm-email`
    || normalizedPath === `${adminBase}/reset`;
}

function getLoginRedirectTarget() {
  if (isAuthPath()) {
    return '/';
  }

  const adminBase = getAdminBasePath();
  const { pathname = '/', search = '', hash = '' } = window.location;
  let nextPath = pathname;

  if (adminBase && nextPath.startsWith(`${adminBase}/`)) {
    nextPath = nextPath.slice(adminBase.length);
  } else if (adminBase && nextPath === adminBase) {
    nextPath = '/';
  }

  const next = `${nextPath || '/'}${search}${hash}`;
  return next || '/';
}

function redirectToLogin() {
  if (isAuthPath()) {
    return;
  }

  const adminBase = getAdminBasePath();
  const next = getLoginRedirectTarget();
  window.location.href = `${adminBase}/login?next=${encodeURIComponent(next)}`;
}

function resolveRouteTitle(to) {
  if (!to || !to.meta || !to.meta.title) {
    return '';
  }

  if (typeof to.meta.title === 'string' && i18n.global.te(to.meta.title)) {
    return `${i18n.global.tc(to.meta.title, 0)} /`;
  }

  // Never expose translation keys while the locale is still loading.
  if (typeof to.meta.title === 'string' && !/^[\w-]+(?:\.[\w-]+)+$/.test(to.meta.title)) {
    return `${to.meta.title} /`;
  }

  return '';
}

router.afterEach((to) => {
  const title = resolveRouteTitle(to);
  document.title = title ? `${title} listpocket` : 'listpocket';
});

const Root = {
  data() {
    return {
      isLoaded: false,
      isRestarting: false,
      initError: '',
    };
  },
  methods: {
    async loadConfig() {
      this.initError = '';
      await initConfig(this);
    },
    async retryInit() {
      this.initError = '';
      try {
        await this.loadConfig();
      } catch (err) {
        this.initError = (err && err.response && err.response.message) || (err && err.message)
          || i18n.global.t('globals.messages.initFailed');
      }
    },
    awaitRestart(response) {
      return new Promise((resolve) => {
        if (response && typeof response === 'object' && response.needsRestart) {
          this.loadConfig();
          resolve({ needsRestart: true });
          return;
        }

        this.$utils.toast(i18n.global.t('settings.messengers.messageSaved'));
        this.isRestarting = true;
        api.waitForHealth().then((ok) => {
          this.isRestarting = false;
          if (ok) {
            this.loadConfig();
          } else {
            this.$utils.toast(i18n.global.t('globals.messages.restartTimeout'), 'error', -1);
          }
          resolve({ needsRestart: false, timedOut: !ok });
        });
      });
    },
  },
  render() {
    return h(App);
  },
};

const app = createApp(Root);
vueApp = app;
initPluginHost({
  app,
  router,
  i18n,
  normalizeMessages: (raw) => normalizeLocaleMessages(raw, raw),
});
app.component('PluginSlot', PluginSlot);
app.use(router);
app.use(store);
app.use(i18n);
app.use(vuetify);

app.config.globalProperties.$api = api;
app.config.globalProperties.$utils = sharedUtils;
app.config.globalProperties.$events = eventBus;
app.config.globalProperties.$t = i18n.global.t;
app.config.globalProperties.$tc = i18n.global.tc;
app.config.globalProperties.$can = () => false;
app.config.globalProperties.$canList = () => false;
app.config.globalProperties.$isSuperAdmin = () => false;
app.config.globalProperties.$docsUrl = docsUrl;

const rootProxy = app.mount('#app');
const englishReady = preloadEnglishMessages().catch(() => {
  // Auth pages still render with fallback keys if language files are unavailable.
});
initConfig(rootProxy).catch(async (err) => {
  if (err && (err.status === 401 || (err.response && err.response.status === 401))) {
    if (isAuthPath() || (router.currentRoute.value.meta && router.currentRoute.value.meta.authPage)) {
      await englishReady;
      rootProxy.isLoaded = true;
      return;
    }
    redirectToLogin();
    return;
  }
  const msg = (err && err.response && err.response.message) || (err && err.message)
    || 'Failed to initialize the app';
  rootProxy.initError = msg;
  sharedUtils.toast(msg, 'error', 5000, false);
});

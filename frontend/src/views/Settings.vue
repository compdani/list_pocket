<template>
  <v-form @submit.prevent="onSubmit">
    <section class="settings-page">
      <v-overlay
        :model-value="loading.settings || isLoading"
        class="align-center justify-center"
        contained
      >
        <v-progress-circular indeterminate color="primary" size="56" />
      </v-overlay>

      <div class="settings-header">
        <div>
          <h1 class="text-h5 font-weight-semibold mb-1">
            {{ $t('settings.title') }}
          </h1>
          <p class="text-medium-emphasis">
            {{ serverConfig.version }}
          </p>
        </div>

        <settings-search v-if="form" :index="searchIndex" @select="selectSetting" />

        <v-btn
          v-if="$can('settings:manage') && !['ai', 'whatsapp', 'textMessaging'].includes(tab)"
          type="submit"
          color="primary"
          prepend-icon="mdi-content-save-outline"
          :disabled="!hasFormChanged"
          variant="flat"
          class="isSaveEnabled"
          data-cy="btn-save"
        >
          {{ $t('globals.buttons.save') }}
        </v-btn>
      </div>

      <v-card v-if="form" variant="outlined" :class="['settings-shell', { 'settings-shell--mobile': mobileSettings }]">
        <v-select v-if="mobileSettings" :model-value="tab" @update:model-value="selectTab" :items="settingsTabs" item-title="label" item-value="key" :label="$t('settings.title')" hide-details class="settings-picker" />
        <v-tabs
          v-else
          direction="vertical"
          :model-value="tab"
          @update:model-value="selectTab"
          color="primary"
          density="comfortable"
          class="settings-tabs"
          align-tabs="start"
          show-arrows
        >
          <v-tab
            v-for="item in settingsTabs"
            :key="item.key"
            :value="item.key"
            :prepend-icon="item.icon || 'mdi-puzzle-outline'"
            hide-slider
          >
            {{ item.label }}
          </v-tab>
        </v-tabs>

        <v-card-text class="settings-body">
          <v-window v-model="tab" :touch="false">
            <v-window-item value="general">
              <general-settings :form="form" :key="key" />
            </v-window-item>
            <v-window-item value="performance">
              <performance-settings :form="form" :key="key" />
            </v-window-item>
            <v-window-item value="privacy">
              <privacy-settings :target="target" :form="form" :key="key" />
            </v-window-item>
            <v-window-item value="security">
              <security-settings :form="form" :key="key" />
            </v-window-item>
            <v-window-item value="smtp">
              <smtp-settings :target="target" :form="form" :key="key" />
            </v-window-item>
            <v-window-item value="textMessaging">
              <text-messaging-settings />
            </v-window-item>
            <v-window-item value="whatsapp">
              <whatsapp-settings />
            </v-window-item>
            <v-window-item value="ai">
              <ai-settings />
            </v-window-item>
            <v-window-item value="bounces">
              <bounce-settings :form="form" :key="key" />
            </v-window-item>
            <v-window-item value="messengers">
              <messenger-settings :form="form" :key="key" />
            </v-window-item>
            <v-window-item value="appearance">
              <appearance-settings :target="target" :form="form" :key="key" />
            </v-window-item>
            <v-window-item v-for="item in pluginTabs" :key="item.key" :value="item.key">
              <component :is="item.component" v-bind="item.props" />
            </v-window-item>
          </v-window>
        </v-card-text>
      </v-card>
    </section>
  </v-form>
</template>

<script>
import { mapState } from 'vuex';
import { useDisplay } from 'vuetify';
import { defineAsyncComponent } from 'vue';
import SettingsSearch from './settings/SettingsSearch.vue';
import { settingsIndex, parentAnchor } from './settings/search.mjs';
import GeneralSettings from './settings/general.vue';

// Only the default tab ships with the page; the rest load when first opened
// (v-window-item renders only the active tab).
const AppearanceSettings = defineAsyncComponent(() => import('./settings/appearance.vue'));
const BounceSettings = defineAsyncComponent(() => import('./settings/bounces.vue'));
const MessengerSettings = defineAsyncComponent(() => import('./settings/messengers.vue'));
const PerformanceSettings = defineAsyncComponent(() => import('./settings/performance.vue'));
const PrivacySettings = defineAsyncComponent(() => import('./settings/privacy.vue'));
const SecuritySettings = defineAsyncComponent(() => import('./settings/security.vue'));
const SmtpSettings = defineAsyncComponent(() => import('./settings/smtp.vue'));
const TextMessagingSettings = defineAsyncComponent(() => import('./settings/text-messaging.vue'));
const WhatsappSettings = defineAsyncComponent(() => import('./settings/whatsapp.vue'));
const AiSettings = defineAsyncComponent(() => import('./settings/ai.vue'));
import PluginSettingsTab from '../pluginHost/PluginSettingsTab.vue';
import { pluginRegistry } from '../pluginHost';

const SETTINGS_TAB_KEYS = [
  'general',
  'performance',
  'privacy',
  'security',
  'smtp',
  'textMessaging',
  'whatsapp',
  'ai',
  'bounces',
  'messengers',
  'appearance',
];

export default {
  setup() { const { smAndDown } = useDisplay(); return { mobileSettings: smAndDown }; },
  components: {
    SettingsSearch,
    GeneralSettings,
    PerformanceSettings,
    PrivacySettings,
    SecuritySettings,
    SmtpSettings,
    TextMessagingSettings,
    WhatsappSettings,
    AiSettings,
    BounceSettings,
    MessengerSettings,
    AppearanceSettings,
  },

  data() {
    return {
      key: 0,
      isLoading: false,
      formCopy: '',
      formChanged: false,
      form: null,
      tab: 'general',
      target: null,
    };
  },

  methods: {
    selectTab(tab) {
      if (!tab) return;
      this.tab = tab;
      if (this.$route.hash) this.$router.replace({ query: this.$route.query, hash: '' });
    },

    selectSetting(row, q) {
      const hash = `#${row.id}`;
      if (hash === this.$route.hash) {
        this.revealSetting(row);
      } else {
        this.$router.replace({ query: { ...this.$route.query, q }, hash });
      }
    },

    revealSetting(row) {
      this.stopReveal?.();
      this.stopReveal = null;
      this.target = row ? { ...row } : null;
      if (!row) return;
      this.tab = row.tab;
      // Lazy tabs and teleported SMTP dialogs mount independently. Wait for
      // the requested control rather than guessing a network delay.
      let timer;
      let frame;
      const observer = new MutationObserver(locate);
      const stop = () => {
        observer.disconnect();
        clearTimeout(timer);
        cancelAnimationFrame(frame);
      };
      this.stopReveal = stop;
      const find = (anchor) => {
        if (!anchor) return null;
        const attr = row.tab.startsWith('plugin:') ? 'data-cy' : 'data-setting';
        const scope = row.tab.startsWith('plugin:') ? this.$el.querySelector('.v-window-item--active') : document;
        if (!scope) return null;
        const fields = scope.querySelectorAll(`[${attr}="${CSS.escape(anchor)}"]`);
        return fields[anchor === 'smtp-enabled' ? row.index : 0];
      };
      const highlight = (node) => {
        stop();
        const field = node.closest('.toggle-field, .section-head') || node.closest('.v-input') || node;
        if (field.tagName === 'SUMMARY') field.parentElement.open = true;
        field.scrollIntoView({ block: 'center', behavior: 'instant' });
        const control = field.querySelector('input:not(:disabled):not([type=hidden]), textarea:not(:disabled)') || field;
        if (control.tabIndex < 0 && !control.hasAttribute('tabindex')) control.tabIndex = -1;
        control.focus({ preventScroll: true });
        field.setAttribute('data-setting-highlight', '');
        setTimeout(() => field.removeAttribute('data-setting-highlight'), 2000);
      };
      function locate() {
        cancelAnimationFrame(frame);
        frame = requestAnimationFrame(() => {
          const node = find(row.anchor);
          if (node?.getClientRects().length) highlight(node);
        });
      }
      this.$nextTick(() => {
        if (this.stopReveal !== stop) return;
        observer.observe(document.body, { childList: true, subtree: true });
        locate();
        timer = setTimeout(() => {
          const fallback = find(parentAnchor(row.anchor || '')) || this.$el.querySelector('.settings-body');
          if (fallback) highlight(fallback);
          else stop();
        }, 2500);
      });
    },

    normalizeSettings(data) {
      const d = data || {};

      d.smtp = Array.isArray(d.smtp) ? d.smtp : [];
      if (d.smtp.length === 0) {
        d.smtp = [{
          enabled: true,
          host: '',
          hello_hostname: '',
          port: 25,
          auth_protocol: 'login',
          username: '',
          password: '',
          email_headers: [],
          from_addresses: [],
          default_from_email: '',
          max_conns: 10,
          max_msg_retries: 2,
          idle_timeout: '15s',
          wait_timeout: '5s',
          tls_type: 'none',
          tls_skip_verify: false,
          name: '',
        }];
      }
      d.messengers = Array.isArray(d.messengers) ? d.messengers : [];
      d['bounce.mailboxes'] = Array.isArray(d['bounce.mailboxes']) ? d['bounce.mailboxes'] : [{
        enabled: false,
        type: 'pop',
        host: '',
        port: 110,
        auth_protocol: 'userpass',
        username: '',
        password: '',
        tls_enabled: false,
        tls_skip_verify: false,
        scan_interval: '15m',
      }];

      d['privacy.domain_blocklist'] = Array.isArray(d['privacy.domain_blocklist'])
        ? d['privacy.domain_blocklist']
        : [];
      d['privacy.domain_allowlist'] = Array.isArray(d['privacy.domain_allowlist'])
        ? d['privacy.domain_allowlist']
        : [];

      d['bounce.ses_topic_arns'] = Array.isArray(d['bounce.ses_topic_arns'])
        ? d['bounce.ses_topic_arns']
        : [];

      d['bounce.actions'] = d['bounce.actions'] || {};
      ['soft', 'hard', 'complaint'].forEach((typ) => {
        d['bounce.actions'][typ] = d['bounce.actions'][typ] || { count: 1, action: 'none' };
      });

      d['bounce.postmark'] = d['bounce.postmark'] || {
        enabled: false,
        username: '',
        password: '',
      };

      d['bounce.forwardemail'] = d['bounce.forwardemail'] || {
        enabled: false,
        key: '',
      };

      d['bounce.brevo'] = d['bounce.brevo'] || {
        enabled: false,
        token: '',
      };

      d['security.captcha'] = d['security.captcha'] || {};
      d['security.captcha'].altcha = d['security.captcha'].altcha || {
        enabled: true,
        complexity: 50000,
      };
      d['security.captcha'].hcaptcha = d['security.captcha'].hcaptcha || { enabled: false, key: '', secret: '' };

      return d;
    },

    async onSubmit() {
      const form = this.normalizeSettings(JSON.parse(JSON.stringify(this.form)));

      let hasDummy = '';
      for (let i = 0; i < form.smtp.length; i += 1) {
        form.smtp[i].host = form.smtp[i].host?.trim();

        if (this.isDummy(form.smtp[i].password)) {
          form.smtp[i].password = '';
        } else if (this.hasDummy(form.smtp[i].password)) {
          hasDummy = `smtp #${i + 1}`;
        }

        if (form.smtp[i].strEmailHeaders && form.smtp[i].strEmailHeaders !== '[]') {
          form.smtp[i].email_headers = JSON.parse(form.smtp[i].strEmailHeaders);
        } else {
          form.smtp[i].email_headers = [];
        }
      }

      for (let i = 0; i < form['bounce.mailboxes'].length; i += 1) {
        form['bounce.mailboxes'][i].host = form['bounce.mailboxes'][i].host?.trim();

        if (this.isDummy(form['bounce.mailboxes'][i].password)) {
          form['bounce.mailboxes'][i].password = '';
        } else if (this.hasDummy(form['bounce.mailboxes'][i].password)) {
          hasDummy = `bounce #${i + 1}`;
        }
      }

      if (this.isDummy(form['upload.s3.aws_secret_access_key'])) {
        form['upload.s3.aws_secret_access_key'] = '';
      } else if (this.hasDummy(form['upload.s3.aws_secret_access_key'])) {
        hasDummy = 's3';
      }

      if (this.isDummy(form['bounce.sendgrid_key'])) {
        form['bounce.sendgrid_key'] = '';
      } else if (this.hasDummy(form['bounce.sendgrid_key'])) {
        hasDummy = 'sendgrid';
      }

      if (this.isDummy(form['security.captcha'].hcaptcha.secret)) {
        form['security.captcha'].hcaptcha.secret = '';
      } else if (this.hasDummy(form['security.captcha'].hcaptcha.secret)) {
        hasDummy = 'captcha';
      }

      if (this.isDummy(form['bounce.postmark'].password)) {
        form['bounce.postmark'].password = '';
      } else if (this.hasDummy(form['bounce.postmark'].password)) {
        hasDummy = 'postmark';
      }

      if (this.isDummy(form['bounce.forwardemail'].key)) {
        form['bounce.forwardemail'].key = '';
      } else if (this.hasDummy(form['bounce.forwardemail'].key)) {
        hasDummy = 'forwardemail';
      }

      if (this.isDummy(form['bounce.brevo'].token)) {
        form['bounce.brevo'].token = '';
      } else if (this.hasDummy(form['bounce.brevo'].token)) {
        hasDummy = 'brevo';
      }

      for (let i = 0; i < form.messengers.length; i += 1) {
        if (this.isDummy(form.messengers[i].password)) {
          form.messengers[i].password = '';
        } else if (this.hasDummy(form.messengers[i].password)) {
          hasDummy = `messenger #${i + 1}`;
        }
      }

      if (hasDummy) {
        this.$utils.toast(this.$t('globals.messages.passwordChangeFull', { name: hasDummy }), 'is-danger');
        return false;
      }

      form['privacy.domain_blocklist'] = (Array.isArray(form['privacy.domain_blocklist'])
        ? form['privacy.domain_blocklist']
        : String(form['privacy.domain_blocklist'] || '').split('\n'))
        .map((v) => String(v).trim().toLowerCase())
        .filter((v) => v !== '');
      form['bounce.ses_topic_arns'] = (Array.isArray(form['bounce.ses_topic_arns'])
        ? form['bounce.ses_topic_arns']
        : String(form['bounce.ses_topic_arns'] || '').split('\n'))
        .map((v) => String(v).trim())
        .filter((v) => v !== '');
      form['privacy.domain_allowlist'] = (Array.isArray(form['privacy.domain_allowlist'])
        ? form['privacy.domain_allowlist']
        : String(form['privacy.domain_allowlist'] || '').split('\n'))
        .map((v) => String(v).trim().toLowerCase())
        .filter((v) => v !== '');

      this.isLoading = true;
      try {
        const data = await this.$api.updateSettings(form);
        await this.$root.awaitRestart(data);
        this.getSettings();
      } finally {
        this.isLoading = false;
      }

      return false;
    },

    checkFormChanged() {
      clearTimeout(this.formChangedTimer);
      this.formChanged = !!this.formCopy && JSON.stringify(this.form) !== this.formCopy;
    },

    getSettings() {
      this.isLoading = true;
      this.$api.getSettings().then((data) => {
        let d = {};
        try {
          d = JSON.parse(JSON.stringify(data));
        } catch (err) {
          return;
        }

        d = this.normalizeSettings(d);

        for (let i = 0; i < d.smtp.length; i += 1) {
          d.smtp[i].email_headers = Array.isArray(d.smtp[i].email_headers) ? d.smtp[i].email_headers : [];
          d.smtp[i].from_addresses = Array.isArray(d.smtp[i].from_addresses) ? d.smtp[i].from_addresses : [];
          d.smtp[i].strEmailHeaders = JSON.stringify(d.smtp[i].email_headers, null, 4);
        }

        d['privacy.domain_blocklist'] = d['privacy.domain_blocklist'].join('\n');
        d['privacy.domain_allowlist'] = d['privacy.domain_allowlist'].join('\n');
        d['bounce.ses_topic_arns'] = d['bounce.ses_topic_arns'].join('\n');

        this.key += 1;
        this.form = d;
        this.formCopy = JSON.stringify(d);
        this.formChanged = false;

        this.$nextTick(() => {
          this.isLoading = false;
        });
      });
    },

    isDummy(pwd) {
      return !pwd || (pwd.match(/•/g) || []).length === pwd.length;
    },

    hasDummy(pwd) {
      return pwd.includes('•');
    },
  },

  computed: {
    ...mapState(['serverConfig', 'loading']),

    // Each plugin with manifest settings gets a generated tab, plus any tabs it adds.
    pluginTabs() {
      const generated = pluginRegistry.manifests
        .filter((m) => Array.isArray(m.settings) && m.settings.length > 0)
        .map((m) => ({
          key: `plugin:${m.id}`,
          label: m.name,
          component: PluginSettingsTab,
          props: { pluginId: m.id, fields: m.settings },
        }));
      return [...generated, ...pluginRegistry.settingsTabs];
    },

    settingsTabs() {
      return [
        { key: 'general', icon: 'mdi-cog-outline', label: this.$t('settings.general.name') },
        { key: 'performance', icon: 'mdi-speedometer', label: this.$t('settings.performance.name') },
        { key: 'privacy', icon: 'mdi-shield-account-outline', label: this.$t('settings.privacy.name') },
        { key: 'security', icon: 'mdi-shield-check-outline', label: this.$t('settings.security.name') },
        { key: 'smtp', icon: 'mdi-email-fast-outline', label: this.$t('settings.smtp.name') },
        { key: 'textMessaging', icon: 'mdi-cellphone-message', label: this.$t('settings.textMessaging.name') },
        { key: 'whatsapp', icon: 'mdi-whatsapp', label: this.$t('settings.whatsapp.name') },
        { key: 'ai', icon: 'mdi-creation-outline', label: this.$t('settings.ai.name') },
        { key: 'bounces', icon: 'mdi-email-outline', label: this.$t('settings.bounces.name') },
        { key: 'messengers', icon: 'mdi-forum-outline', label: this.$t('settings.messengers.name') },
        { key: 'appearance', icon: 'mdi-theme-light-dark', label: this.$t('settings.appearance.name') },
        ...this.pluginTabs,
      ];
    },

    searchIndex() {
      return settingsIndex(this.settingsTabs, (key) => this.$t(key), this.form?.smtp?.length || 1, this.$can('settings:manage'));
    },

    linkedSetting() {
      if (!this.form || !this.$route.hash) return null;
      return this.searchIndex.find((row) => row.id === this.$route.hash.slice(1)) || null;
    },

    // Serializing the whole settings form on every keystroke was costly, so
    // the comparison runs debounced (see the form watcher) and on leave.
    hasFormChanged() {
      return this.formChanged;
    },
  },

  beforeRouteLeave() {
    this.checkFormChanged();
    if (this.hasFormChanged) {
      return new Promise((resolve) => {
        this.$utils.confirm(
          this.$t('globals.messages.confirmDiscard'),
          () => resolve(true),
          () => resolve(false),
        );
      });
    }
    return true;
  },

  mounted() {
    const storedTab = this.$utils.getPref('settings.tab');
    this.tab = SETTINGS_TAB_KEYS.includes(storedTab) || this.pluginTabs.some((t) => t.key === storedTab)
      ? storedTab
      : SETTINGS_TAB_KEYS[Number.isInteger(storedTab) ? storedTab : 0] || 'general';
    this.getSettings();
  },

  beforeUnmount() {
    this.stopReveal?.();
    this.stopReveal = null;
    clearTimeout(this.formChangedTimer);
  },

  watch: {
    linkedSetting(row, previous) {
      if (row?.id !== previous?.id) this.revealSetting(row);
    },

    tab(t) {
      this.$utils.setPref('settings.tab', t);
    },

    form: {
      deep: true,
      handler() {
        clearTimeout(this.formChangedTimer);
        this.formChangedTimer = setTimeout(() => this.checkFormChanged(), 250);
      },
    },
  },
};
</script>

<style scoped>
:global([data-setting-highlight]) {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: 3px;
  border-radius: 6px;
  background: rgba(var(--v-theme-primary), 0.08);
}

.settings-page {
  position: relative;
}

.settings-body :deep(.v-messages__message),
.settings-body :deep(.form-help) {
  hyphens: manual;
  overflow-wrap: anywhere;
}

.settings-header {
  position: sticky;
  top: var(--v-layout-top, 56px);
  z-index: 5;
  background: rgb(var(--v-theme-background));
  padding-block: 10px;
  align-items: center;
  display: flex;
  gap: 16px;
  justify-content: space-between;
  margin-bottom: 10px;
}

.settings-shell {
  display: grid;
  grid-template-columns: 216px minmax(0, 1fr);
  border-radius: 14px;
  overflow: visible;
}

.settings-tabs {
  position: sticky;
  top: calc(var(--v-layout-top, 56px) + 88px);
  align-self: start;
  max-height: calc(100dvh - var(--v-layout-top, 56px) - 104px);
  padding: 10px;
  border-start-start-radius: inherit;
  background: rgba(var(--v-theme-on-surface), .018);
  border-inline-end: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}

.settings-tabs :deep(.v-tab) {
  justify-content: flex-start;
  border-radius: 8px;
  padding-inline: 14px;
  height: auto;
  min-height: 42px;
  white-space: normal;
  text-align: start;
  font-size: .875rem;
}
.settings-tabs :deep(.v-tab--selected) {
  background: rgba(var(--v-theme-primary), .1);
  font-weight: 600;
}
.settings-tabs :deep(.v-btn__content) { flex: 1; justify-content: start; overflow-wrap: anywhere; }
.settings-body { min-width: 0; }
.settings-shell--mobile { grid-template-columns: minmax(0, 1fr); }
.settings-picker { margin: 16px 16px 0; }

.settings-body {
  padding: 24px;
}

:deep(.v-window-item) {
  padding-top: 6px;
}

@media (max-width: 768px) {
  .settings-body {
    padding: 16px;
  }

  .settings-header {
    flex-wrap: wrap;
    gap: 8px;
  }
}
</style>

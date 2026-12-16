<template>
  <div class="settings-section">
    <v-row>
      <v-col cols="12" md="6">
        <div class="toggle-field">
          <div>
            <div class="text-subtitle-2">{{ $t('settings.privacy.disableTracking') }}</div>
            <div class="text-body-2 text-medium-emphasis">{{ $t('settings.privacy.disableTrackingHelp') }}</div>
          </div>
          <v-switch data-setting="privacy-disable-tracking"
            v-model="data['privacy.disable_tracking']"
            color="primary"
            hide-details
            inset
            name="privacy.disable_tracking"
          />
        </div>
      </v-col>
      <v-col cols="12" md="6">
        <div class="toggle-field" :class="{ 'is-disabled': data['privacy.disable_tracking'] }">
          <div>
            <div class="text-subtitle-2">{{ $t('settings.privacy.individualSubTracking') }}</div>
            <div class="text-body-2 text-medium-emphasis">{{ $t('settings.privacy.individualSubTrackingHelp') }}</div>
          </div>
          <v-switch data-setting="privacy-individual-sub-tracking"
            v-model="data['privacy.individual_tracking']"
            color="primary"
            :disabled="data['privacy.disable_tracking']"
            hide-details
            inset
            name="privacy.individual_tracking"
          />
        </div>
      </v-col>
    </v-row>

    <div v-for="item in privacyToggles" :data-setting="item.key" :key="item.key" class="toggle-field">
      <div>
        <div class="text-subtitle-2">{{ $t(item.label) }}</div>
        <div class="text-body-2 text-medium-emphasis">{{ $t(item.help) }}</div>
      </div>
      <v-switch
        v-model="data[item.key]"
        color="primary"
        hide-details
        inset
        :name="item.key"
      />
    </div>

    <v-text-field data-setting="privacy-optin-throttle"
      v-model.number="data['privacy.optin_throttle_minutes']"
      name="privacy.optin_throttle_minutes"
      type="number"
      min="1"
      max="1440"
      step="1"
      :label="$t('settings.privacy.optinThrottle')"
      :hint="$t('settings.privacy.optinThrottleHelp')"
      :rules="[(v) => (Number.isInteger(v) && v >= 1 && v <= 1440) || $t('settings.privacy.invalidThrottle')]"
      persistent-hint
      class="my-4"
    />

    <v-divider class="my-2" />

    <v-tabs
      v-model="tab"
      color="primary"
      density="comfortable"
      align-tabs="start"
    >
      <v-tab value="blocklist">
        {{ `${$t('settings.privacy.domainBlocklist')} (${numBlocked})` }}
      </v-tab>
      <v-tab value="allowlist">
        {{ `${$t('settings.privacy.domainAllowlist')} (${numAllowed})` }}
      </v-tab>
    </v-tabs>

    <v-window v-model="tab" :touch="false">
      <v-window-item value="blocklist">
        <v-textarea data-setting="privacy-domain-blocklist"
          v-model="data['privacy.domain_blocklist']"
          :hint="$t('settings.privacy.domainBlocklistHelp')"
          auto-grow
          name="privacy.domain_blocklist"
          persistent-hint
          rows="8"
        />
      </v-window-item>
      <v-window-item value="allowlist">
        <v-textarea data-setting="privacy-domain-allowlist"
          v-model="data['privacy.domain_allowlist']"
          :hint="$t('settings.privacy.domainAllowlistHelp')"
          auto-grow
          name="privacy.domain_allowlist"
          persistent-hint
          rows="8"
        />
      </v-window-item>
    </v-window>
  </div>
</template>

<script>
export default {
  props: {
    target: { type: Object, default: null },
    form: {
      type: Object, default: () => {},
    },
  },

  data() {
    return {
      data: this.form,
      tab: 'blocklist',
      privacyToggles: [
        {
          key: 'privacy.require_signed_links',
          label: 'settings.privacy.requireSignedLinks',
          help: 'settings.privacy.requireSignedLinksHelp',
        },
        {
          key: 'privacy.unsubscribe_header',
          label: 'settings.privacy.listUnsubHeader',
          help: 'settings.privacy.listUnsubHeaderHelp',
        },
        {
          key: 'privacy.allow_blocklist',
          label: 'settings.privacy.allowBlocklist',
          help: 'settings.privacy.allowBlocklistHelp',
        },
        {
          key: 'privacy.allow_preferences',
          label: 'settings.privacy.allowPrefs',
          help: 'settings.privacy.allowPrefsHelp',
        },
        {
          key: 'privacy.allow_export',
          label: 'settings.privacy.allowExport',
          help: 'settings.privacy.allowExportHelp',
        },
        {
          key: 'privacy.allow_wipe',
          label: 'settings.privacy.allowWipe',
          help: 'settings.privacy.allowWipeHelp',
        },
        {
          key: 'privacy.record_optin_ip',
          label: 'settings.privacy.recordOptinIP',
          help: 'settings.privacy.recordOptinIPHelp',
        },
      ],
    };
  },

  methods: {
    countItems(str = '') {
      return String(str).split('\n').filter((line) => line.trim()).length;
    },
  },

  mounted() {
    this.tab = this.target?.anchor?.startsWith('privacy-domain-')
      ? this.target.anchor.split('-')[2]
      : this.$utils.getPref('settings.privacyDomainTab') || 'blocklist';
  },

  computed: {
    numBlocked() {
      return this.countItems(this.form['privacy.domain_blocklist']);
    },
    numAllowed() {
      return this.countItems(this.form['privacy.domain_allowlist']);
    },
  },

  watch: {
    target(row) {
      if (row?.anchor?.startsWith('privacy-domain-')) this.tab = row.anchor.split('-')[2];
    },

    tab(t) {
      this.$utils.setPref('settings.privacyDomainTab', t);
    },
  },
};
</script>

<style scoped>
.settings-section {
  display: grid;
  gap: 20px;
}

.toggle-field {
  align-items: start;
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 16px;
  display: flex;
  gap: 16px;
  justify-content: space-between;
  padding: 18px 20px;
}

.toggle-field.is-disabled {
  opacity: 0.65;
}
</style>

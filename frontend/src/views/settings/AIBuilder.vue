<template>
  <section class="settings-group">
    <h2 class="text-h6 mb-4">
      {{ $t('settings.ai.builderTitle') }}
    </h2>
    <v-row>
      <v-col cols="12">
        <v-combobox data-setting="ai-builder-models"
          :disabled="!$can('settings:manage')"
          v-model="aiAvailableModels"
          :label="$t('settings.ai.builderModels')"
          :hint="$t('settings.ai.builderModelsHelp')"
          persistent-hint
          multiple
          chips
          closable-chips
          clearable
        />
      </v-col>
      <v-col cols="12" md="8">
        <v-select data-setting="ai-builder-model"
          :disabled="!$can('settings:manage')"
          v-model="aiBuilderModel"
          :items="aiAvailableModels"
          :label="$t('settings.ai.builderModel')"
          :hint="$t('settings.ai.builderModelHelp')"
          persistent-hint
        />
      </v-col>
      <v-col cols="12" md="4">
        <v-text-field data-setting="ai-builder-timeout"
          :disabled="!$can('settings:manage')"
          v-model.number="aiBuilderTimeoutSeconds"
          :label="$t('settings.ai.builderTimeout')"
          type="number"
          min="30"
          max="900"
          :hint="$t('settings.ai.builderTimeoutHelp')"
          persistent-hint
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12" md="4" class="d-flex align-end">
        <v-btn
          v-if="$can('settings:manage')"
          type="button"
          color="primary"
          variant="outlined"
          block
          :loading="isSavingAIModel"
          :disabled="!aiBuilderModel || !isValidAIBuilderTimeout || !hasAvailableModels"
          @click="saveAIBuilderModel"
        >
          {{ $t('settings.ai.saveBuilder') }}
        </v-btn>
      </v-col>
    </v-row>
  </section>

</template>

<script>
export default {
  data() {
    return {
      aiBuilderModel: '',
      aiBuilderTimeoutSeconds: 180,
      isSavingAIModel: false,
      aiAvailableModels: ['gpt-5.4-mini', 'gpt-5.4-nano', 'gpt-5.4'],
    };
  },

  methods: {
    sanitizeModelList(models) {
      const input = Array.isArray(models) ? models : [];
      const seen = new Set();
      const out = [];

      input.forEach((name) => {
        const cleaned = String(name || '').trim();
        if (!cleaned || seen.has(cleaned)) {
          return;
        }
        seen.add(cleaned);
        out.push(cleaned);
      });

      return out;
    },
    async loadAIBuilderSettings() {
      try {
        const out = await this.$api.getAIBuilderSettings();
        const available = this.sanitizeModelList(out?.availableModels);
        this.aiAvailableModels = available.length > 0 ? available : ['gpt-5.4-mini', 'gpt-5.4-nano', 'gpt-5.4'];
        this.aiBuilderModel = out?.model || this.aiAvailableModels[0];
        if (!this.aiAvailableModels.includes(this.aiBuilderModel)) {
          this.aiBuilderModel = this.aiAvailableModels[0];
        }
        this.aiBuilderTimeoutSeconds = Number(out?.timeoutSeconds || 180);
      } catch {
        this.aiAvailableModels = ['gpt-5.4-mini', 'gpt-5.4-nano', 'gpt-5.4'];
        this.aiBuilderModel = 'gpt-5.4-mini';
        this.aiBuilderTimeoutSeconds = 180;
      }
    },
    async saveAIBuilderModel() {
      if (!this.aiBuilderModel) {
        return;
      }
      const availableModels = this.sanitizeModelList(this.aiAvailableModels);
      if (availableModels.length === 0) {
        this.$utils.toast('Add at least one available model.', 'is-danger');
        return;
      }
      if (!availableModels.includes(this.aiBuilderModel)) {
        this.aiBuilderModel = availableModels[0];
      }
      if (!this.isValidAIBuilderTimeout) {
        this.$utils.toast('Timeout must be between 30 and 900 seconds.', 'is-danger');
        return;
      }
      this.isSavingAIModel = true;
      try {
        await this.$api.updateAIBuilderSettings({
          model: this.aiBuilderModel,
          timeoutSeconds: Number(this.aiBuilderTimeoutSeconds),
          availableModels,
        });
        this.aiAvailableModels = availableModels;
        this.$utils.toast('AI Builder settings updated.');
      } finally {
        this.isSavingAIModel = false;
      }
    },
  },

  mounted() {
    this.loadAIBuilderSettings();
  },

  computed: {
    isValidAIBuilderTimeout() {
      const value = Number(this.aiBuilderTimeoutSeconds);
      return Number.isFinite(value) && value >= 30 && value <= 900;
    },
    hasAvailableModels() {
      return this.sanitizeModelList(this.aiAvailableModels).length > 0;
    },
  },
};
</script>

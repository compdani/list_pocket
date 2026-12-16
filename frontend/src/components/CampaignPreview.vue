<template>
  <v-dialog v-model="isVisible" @update:model-value="close" max-width="1100">
    <v-card class="preview-card">
      <v-card-title class="preview-title">
        <span class="preview-title__text" :title="title">{{ title || $t('campaigns.preview') }}</span>
        <v-btn-toggle v-if="!previewError" v-model="phone" mandatory density="compact" color="primary" variant="text"
          class="preview-width" :aria-label="$t('campaigns.preview')">
          <v-btn :value="false" icon="mdi-monitor" :aria-label="$t('campaigns.preview') + ' · 900 px'"
            :aria-pressed="!phone" title="900 px" data-cy="preview-wide" />
          <v-btn :value="true" icon="mdi-cellphone" :aria-label="$t('campaigns.preview') + ' · 390 px'"
            :aria-pressed="phone" title="390 px" data-cy="preview-phone" />
        </v-btn-toggle>
        <v-btn icon="mdi-close" variant="text" :aria-label="$t('globals.buttons.close')" @click="close" />
      </v-card-title>
      <v-card-text class="preview-content">
        <v-overlay v-if="isLoading" contained persistent>
          <v-progress-circular indeterminate />
        </v-overlay>
        <v-alert v-if="previewError" type="error" variant="tonal">{{ previewError }}</v-alert>
        <div v-else-if="!isLoading" class="preview-stage" :class="{ 'preview-stage--phone': phone }">
          <iframe
            id="iframe"
            name="iframe"
            ref="iframe"
            :title="title || $t('campaigns.preview')"
            :srcdoc="previewHTML"
            sandbox="allow-scripts"
            class="preview-iframe"
          />
        </div>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script>
import { uris } from '../constants';
import { pb } from '../api';

export default {
  name: 'CampaignPreview',

  props: {
    isPost: { type: Boolean, default: false },

    // Template or campaign ID.
    id: { type: [String, Number], default: '' },
    title: { type: String, default: '' },

    // campaign | template.
    type: { type: String, default: '' },

    // campaign | tx.
    templateType: { type: String, default: '' },

    archiveMeta: { type: String, default: null },

    body: { type: String, default: '' },
    preheader: { type: [String, null], default: null },
    contentType: { type: String, default: '' },
    templateId: { type: [String, Number, null], default: null },
    isArchive: { type: Boolean, default: false },
  },

  data() {
    return {
      phone: false,
      isVisible: true,
      isLoading: true,
      previewError: '',
      previewHTML: '',
    };
  },

  methods: {
    close() {
      this.$emit('close');
      this.isVisible = false;
    },

    async loadPreview() {
      this.isLoading = true;
      this.previewError = '';

      const { token } = pb.authStore;
      const options = {
        method: this.isPost ? 'POST' : 'GET',
        headers: {
          Accept: 'text/html',
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
      };

      if (this.isPost) {
        const form = new URLSearchParams();
        if (this.templateId) {
          form.set('template_id', this.templateId);
        }
        if (this.contentType) {
          form.set('content_type', this.contentType);
        }
        if (this.templateType) {
          form.set('template_type', this.templateType);
        }
        if (this.archiveMeta) {
          form.set('archive_meta', this.archiveMeta);
        }
        if (this.body) {
          form.set('body', this.body);
        }
        if (this.preheader !== null && this.preheader !== undefined) {
          form.set('preheader', this.preheader);
        }
        options.body = form;
      }

      try {
        const response = await fetch(this.previewURL, {
          ...options,
          credentials: 'omit',
        });
        const html = await response.text();
        if (response.ok) {
          this.previewHTML = html;
        } else {
          this.previewError = html || `${response.status} ${response.statusText}`;
          try {
            this.previewError = JSON.parse(html).message || this.previewError;
          } catch {
            // Some preview endpoints respond with plain text.
          }
        }
      } catch (err) {
        this.previewError = err.message || String(err);
      } finally {
        this.isLoading = false;
      }
    },
  },

  computed: {
    previewURL() {
      let uri = 'about:blank';

      if (this.type === 'campaign') {
        uri = this.isArchive ? uris.previewCampaignArchive : uris.previewCampaign;
      } else if (this.type === 'template') {
        if (this.id) {
          uri = uris.previewTemplate;
        } else {
          uri = uris.previewRawTemplate;
        }
      }

      return uri.replace(':id', this.id);
    },
  },

  mounted() {
    this.$nextTick(() => {
      this.loadPreview();
    });
  },
};
</script>

<style scoped>
.preview-card {
  display: flex;
  flex-direction: column;
  min-height: min(88dvh, 1100px, calc(100dvh - 48px));
  overflow: hidden;
}
.preview-card .preview-title {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  gap: 12px;
  padding: 12px 16px 12px 22px;
  border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.preview-title__text {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.preview-width {
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}
.preview-card .preview-content {
  background: rgb(var(--v-theme-background));
  min-height: 0;
  padding: 20px !important;
  position: relative;
}
.preview-width .v-btn { min-width: 40px; }
.preview-stage {
  position: absolute;
  inset: 20px;
  display: flex;
  justify-content: center;
}
.preview-iframe {
  background: white;
  outline: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border: 0;
  border-radius: 8px;
  box-shadow: 0 3px 12px rgba(15, 23, 42, .06);
  width: 100%;
  max-width: 900px;
  min-width: 0;
}
.preview-stage--phone .preview-iframe { max-width: 390px; }
@media (max-width: 500px) {
  .preview-width { display: none; }
  .preview-stage { inset: 0; }
  .preview-card .preview-content { padding: 12px !important; }
  .preview-iframe { border: none; border-radius: 0; }
}
</style>

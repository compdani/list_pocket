<template>
  <v-btn variant="text" size="small" color="primary" class="mt-1" data-cy="message-library" @click="open">
    {{ campaignId ? 'Presets & history' : 'Use a preset' }}
  </v-btn>
  <v-dialog v-model="visible" max-width="620" scrollable :persistent="busy">
    <v-card>
      <v-card-title class="d-flex align-center">Email messages
        <v-spacer />
        <v-btn aria-label="Close" icon="mdi-close" variant="text" :disabled="busy" @click="visible = false" />
      </v-card-title>
      <v-card-text>
        <v-progress-linear v-if="busy" indeterminate />
        <template v-else-if="preview">
          <h3>{{ preview.subject || 'Untitled' }}</h3>
          <p class="text-medium-emphasis">{{ preview.preheader }}</p>
          <pre class="message-source my-4">{{ previewText || '(Empty message)' }}</pre>
          <v-alert v-if="deleting" type="warning" variant="tonal">Delete “{{ deleting.name }}” from your presets?</v-alert>
          <template v-else-if="editable">
            <p>This replaces the primary subject, preheader, template and message, including unsaved edits.
              Your audience, attachments, delivery settings and subject B stay unchanged.</p>
            <v-alert v-if="preview.templateId && !templates.some(t => t.id === preview.templateId)" type="warning" variant="tonal">
              The original template is unavailable.
            </v-alert>
          </template>
          <div class="d-flex justify-space-between mt-4">
            <v-btn variant="text" @click="preview = null">Back</v-btn>
            <v-btn v-if="deleting" color="error" @click="remove">Delete preset</v-btn>
            <v-btn v-else-if="editable" color="primary" data-cy="replace-message"
              :disabled="!!preview.templateId && !templates.some(t => t.id === preview.templateId)"
              @click="$emit('apply', preview); visible = false">Replace message</v-btn>
          </div>
        </template>
        <template v-else>
          <h3>My presets</h3>
          <p class="text-body-2 mb-4">Private copies of email content. Recipients and delivery settings are excluded.</p>
          <v-form v-if="campaignId" class="d-flex align-center flex-wrap ga-2 mb-3" @submit.prevent="save">
            <v-text-field v-model="name" label="Preset name" variant="outlined" density="compact" hide-details maxlength="100" />
            <v-btn type="submit" variant="tonal" :disabled="!name.trim() || dirty">Save as preset</v-btn>
          </v-form>
          <p v-if="dirty && campaignId" class="text-caption">Save your changes before creating a preset.</p>
          <p v-if="!presets.length" class="text-medium-emphasis">Open a saved campaign to create your first preset.</p>
          <div v-for="p in presets" :key="p.id" class="d-flex align-center ga-2 py-1">
            <span class="flex-grow-1 text-break">{{ p.name }}</span>
            <v-btn variant="text" size="small" color="error" @click="inspect(p, true)">Delete</v-btn>
            <v-btn variant="tonal" size="small" @click="inspect(p)">Preview</v-btn>
          </div>
          <template v-if="campaignId">
            <v-divider class="my-5" />
            <h3>Message history</h3>
            <p class="text-body-2 mb-3">The last 20 previous messages, dated when they were replaced. Only drafts can be restored.</p>
            <p v-if="!versions.length" class="text-medium-emphasis">No previous messages yet.</p>
            <div v-for="v in versions" :key="v.id" class="d-flex align-center ga-2 py-2">
              <div class="flex-grow-1 text-break">{{ v.subject || 'Untitled' }}
                <div class="text-caption">{{ new Date(v.captured).toLocaleString() }}</div>
              </div>
              <v-btn variant="tonal" size="small" data-cy="preview-version" @click="inspect(v, false, true)">Preview</v-btn>
            </div>
          </template>
        </template>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>
<script>
export default {
  props: { campaignId: String, editable: Boolean, dirty: Boolean, templates: Array },
  emits: ['apply'],
  data: () => ({ visible: false, busy: false, presets: [], versions: [], preview: null, deleting: null, name: '' }),
  computed: {
    previewText() {
      if (!this.preview || ['plain', 'markdown'].includes(this.preview.contentType)) return this.preview?.body;
      // A detached template keeps remote images and tracking pixels inactive.
      const node = document.createElement('template');
      node.innerHTML = this.preview.body;
      node.content.querySelectorAll('style, script, title').forEach(el => el.remove());
      node.content.querySelectorAll('img').forEach(el => el.replaceWith(el.alt || '[Image]'));
      node.content.querySelectorAll('p, div, tr, br, h1, h2, h3, li').forEach(el => el.after('\n'));
      return node.content.textContent.trim().replace(/\n{3,}/g, '\n\n');
    },
  },
  methods: {
    async open() {
      this.visible = true;
      this.busy = true;
      this.preview = null;
      this.presets = [];
      this.versions = [];
      this.name = '';
      try {
        this.presets = (await this.$api.getCampaignLibrary()).presets;
        if (this.campaignId) this.versions = (await this.$api.getCampaignOrganization(this.campaignId)).versions;
      } finally { this.busy = false; }
    },
    async inspect(item, deleting = false, history = false) {
      this.busy = true;
      this.deleting = deleting ? item : null;
      try {
        this.preview = history ? await this.$api.getCampaignOrganization(this.campaignId, item.id)
          : await this.$api.getCampaignPreset(item.id);
      } finally { this.busy = false; }
    },
    async save() {
      if (this.busy || this.dirty || !this.name.trim()) return;
      this.busy = true;
      try {
        await this.$api.saveCampaignPreset({ name: this.name.trim(), campaign_id: this.campaignId });
        await this.open();
      } finally { this.busy = false; }
    },
    async remove() {
      this.busy = true;
      try {
        await this.$api.deleteCampaignPreset(this.deleting.id);
        this.presets = this.presets.filter(p => p.id !== this.deleting.id);
        this.preview = null;
      } finally { this.busy = false; }
    },
  },
};
</script>
<style scoped>
.message-source { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 32vh; overflow: auto; font-size: 0.85rem; }
</style>

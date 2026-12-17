<template>
  <div class="draft-layout">
    <aside>
      <h3>Campaign details</h3>
      <v-text-field v-model="message.name" label="Campaign name" :readonly="!pending" variant="outlined" density="compact" hide-details />
      <v-textarea v-if="details.email" v-model="message.subject" label="Subject" :readonly="!pending" variant="outlined"
        density="compact" rows="2" auto-grow hide-details data-cy="agent-review-subject" />
      <dl>
        <template v-for="[label, value] in fields" :key="label">
          <dt>{{ label }}</dt><dd>{{ value }}</dd>
        </template>
      </dl>
      <div class="reach" v-if="hasAudience">
        <v-icon icon="mdi-account-multiple-outline" size="20" />
        {{ count === null ? 'Counting recipients…' : count === false ? 'Estimate unavailable' : count.toLocaleString() + ' estimated recipients' }}
      </div>
    </aside>
    <section>
      <div class="toolbar">
        <v-tabs v-model="tab" density="compact" color="primary">
          <v-tab value="preview" class="text-none">Preview</v-tab>
          <v-tab value="body" class="text-none">{{ pending ? 'Edit body' : 'Body' }}</v-tab>
        </v-tabs>
        <v-btn-toggle v-if="details.email && tab === 'preview'" v-model="width" mandatory density="compact" color="primary" variant="tonal">
          <v-btn value="desktop" icon="mdi-monitor" title="Desktop preview" aria-label="Desktop preview" />
          <v-btn value="phone" icon="mdi-cellphone" title="Phone preview" aria-label="Phone preview" />
        </v-btn-toggle>
      </div>
      <v-textarea v-if="tab === 'body'" v-model="message.body" :readonly="!pending" label="Message body"
        variant="outlined" rows="18" hide-details class="ma-4" />
      <div v-else class="canvas" :class="{ phone: width === 'phone' }">
        <v-progress-linear v-if="loading" indeterminate color="primary" />
        <v-alert v-if="error" type="warning" density="compact" variant="tonal" class="mb-2">{{ error }}</v-alert>
        <pre v-if="!details.email || (message.content_type === 'plain' && !message.template_id)">{{ message.body }}</pre>
        <email-body-frame v-else-if="!loading" show-images-by-default :html="html" :title="message.subject || 'Campaign preview'" data-cy="agent-review-frame" />
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue';
import { agentPost } from '../../agent/client';
import { campaignDetails } from '../../agent/parts.mjs';
import EmailBodyFrame from '../EmailBodyFrame.vue';

const props = defineProps({ draft: { type: Object, required: true }, pending: Boolean });
// ReviewModal owns this editable copy. Closing the dialog discards changes.
const message = computed(() => props.draft);
const details = computed(() => campaignDetails(message.value));
const fields = computed(() => [
  ['From', message.value.from_email],
  ...details.value.rows,
].filter(([, value]) => value));
const width = ref('desktop');
const tab = ref('preview');
const count = ref(null);
const error = ref('');
const loading = ref(false);
const html = ref('');
const hasAudience = computed(() => details.value.ids.length || message.value.include_tags?.length);

if (hasAudience.value) {
  const d = message.value;
  agentPost('campaigns/audience', {
    type: d.type || 'regular', messenger: d.messenger || 'email', list_record_ids: details.value.ids,
    include_tags: d.include_tags, exclude_tags: d.exclude_tags, activity_rules: d.activity_rules,
    delivery_rules: d.delivery_rules, non_opener_source: d.non_opener_source, engagement: d.engagement,
  }).then((result) => { count.value = result.count ?? false; }).catch(() => { count.value = false; });
}

watch([tab, () => message.value.subject, () => message.value.body], ([mode], _, cleanup) => {
  const d = message.value;
  if (mode !== 'preview' || !details.value.email || (d.content_type === 'plain' && !d.template_id)) return;
  loading.value = true;
  error.value = '';
  let current = true;
  const timer = setTimeout(async () => {
    try {
      const result = await agentPost('campaigns/draft-preview', {
        subject: d.subject, body: d.body, template_id: d.template_id,
        content_type: d.content_type || 'richtext', preheader: d.attribs?.preheader,
      });
      if (typeof result.html !== 'string') throw new Error('Missing preview');
      if (current) html.value = result.html;
    } catch {
      if (current) {
        error.value = 'Could not render the full email. Showing the original message only.';
        html.value = d.body || '';
      }
    } finally {
      if (current) loading.value = false;
    }
  }, 250);
  cleanup(() => { current = false; clearTimeout(timer); });
}, { immediate: true });
</script>

<style scoped>
.draft-layout { display: grid; grid-template-columns: minmax(260px, 30%) minmax(0, 1fr); gap: 16px; align-items: start; }
aside, section { background: rgb(var(--v-theme-surface)); border-radius: 12px; min-width: 0; }
aside { padding: 18px; display: grid; gap: 16px; }
h3 { font-size: 15px; }
dl { overflow-wrap: anywhere; }
dt { font-size: 12px; opacity: .72; }
dd { margin: 2px 0 12px; font-weight: 500; }
dd:last-child { margin-bottom: 0; }
.reach { display: flex; align-items: center; gap: 8px; color: rgb(var(--v-theme-primary)); background: rgba(var(--v-theme-primary), .08); border-radius: 8px; padding: 12px; font-weight: 600; }
.toolbar { display: flex; gap: 6px; justify-content: space-between; align-items: center; padding: 8px; flex-wrap: wrap; }
.canvas { padding: 10px; margin: auto; }
.phone { max-width: 395px; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; padding: 16px; }
@media (max-width: 800px) { .draft-layout { grid-template-columns: minmax(0, 1fr); } }
</style>

<template>
  <v-card variant="outlined" class="mb-6" data-cy="campaign-insights">
    <v-card-text>
      <div class="d-flex align-center ga-2 flex-wrap mb-2">
        <h2 class="text-h6">Campaign insights</h2>
        <v-chip size="small">Lifetime</v-chip>
        <v-spacer />
        <v-btn v-if="campaign.contentType !== 'plain'" variant="outlined" color="primary"
          data-cy="open-heatmap" @click="showMap">Click heatmap</v-btn>
      </div>
      <v-progress-linear v-if="loading" indeterminate />
      <v-alert v-else-if="!current" type="info" variant="tonal">Performance data unavailable.</v-alert>
      <template v-else>
        <p v-if="history.length" class="text-body-2 text-medium-emphasis">
          Compared with {{ history.length }} earlier {{ campaign.nonOpenerSource ? 'follow-up' : 'original' }}
          {{ history.length === 1 ? 'email' : 'emails' }} sharing a list. Rates use total sends and unique people per email.
        </p>
        <p v-else>No earlier comparable campaigns yet.</p>
        <v-table density="comfortable">
          <thead><tr><th>Metric</th><th>This email</th><th>Previous</th><th>Difference</th></tr></thead>
          <tbody>
            <tr v-for="metric in metrics" :key="metric.key">
              <td>{{ metric.title }}</td>
              <td><strong>{{ percent(current, metric.key) }}</strong></td>
              <td>{{ percent(baseline, metric.key) }}</td>
              <td :class="metric.delta > 0 ? 'text-success' : ''">{{ metric.delta === null ? '—' :
                (metric.delta > 0 ? '+' : '') + metric.delta.toFixed(1) + ' pp' }}</td>
            </tr>
          </tbody>
        </v-table>
        <p class="text-caption text-medium-emphasis">Up to 50 previous completed emails, ordered by creation. Suspected privacy opens excluded. Differences in percentage points.</p>
        <h3 class="text-subtitle-1 font-weight-bold mt-4">Best send times by click rate</h3>
        <div class="d-flex flex-wrap ga-6 my-2">
          <div v-for="slot in windows" :key="slot.title">
            <div class="text-caption text-medium-emphasis">{{ slot.title }}</div>
            <template v-if="slot.best">
              <strong class="text-h6">{{ slot.best.label }}</strong>
              <div>{{ percent(slot.best, 'clicks') }} click rate · {{ slot.best.count }} campaigns</div>
            </template>
            <span v-else>No clear leader yet</span>
          </div>
        </div>
        <p class="text-caption text-medium-emphasis">Send times in {{ zone }}. Days and four-hour windows are ranked separately.
          Only known send times count. Each comparison needs at least two groups with three campaigns each.</p>
        <v-sheet v-if="suggestion" color="surface-light" rounded class="mt-3 pa-3">{{ suggestion }}</v-sheet>
      </template>
    <campaign-conversions :id="campaign.id" :sent="current?.sent" />
    </v-card-text>
    <v-dialog v-model="dialog" max-width="940">
      <v-card>
        <v-card-title class="d-flex align-center">Click heatmap<v-spacer />
          <v-btn variant="text" icon="mdi-close" aria-label="Close heatmap" @click="dialog = false" />
        </v-card-title>
        <v-card-text>
          <v-progress-linear v-if="mapping" indeterminate />
          <p v-else-if="mapError">The email preview could not be rendered.</p>
          <p v-else-if="!mapHTML">No tracked links were found in this sample.</p>
          <template v-else>
            <p class="mb-2">Darker labels show more clicks. Repeated destinations share one total.
              This sample hides remote images and may miss personalized links.</p>
            <iframe sandbox="" title="Tracked link clicks" :srcdoc="mapHTML" class="heatmap" />
          </template>
        </v-card-text>
      </v-card>
    </v-dialog>
  </v-card>
</template>

<script>
import CampaignConversions from './CampaignConversions.vue';
import DOMPurify from 'dompurify';
import { totals, rate, bestWindow } from '../api/campaignInsights.mjs';

export default {
  components: { CampaignConversions },
  props: { campaign: { type: Object, required: true } },
  data: () => ({ rows: [], loading: true, dialog: false, mapHTML: '', mapping: false, mapError: false,
    zone: Intl.DateTimeFormat().resolvedOptions().timeZone }),
  computed: {
    current() { return this.rows.find(row => row.selected); },
    history() { return this.rows.filter(row => !row.selected); },
    baseline() { return totals(this.history); },
    metrics() {
      return [{ key: 'opens', title: 'Confirmed open rate' }, { key: 'clicks', title: 'Unique click rate' }]
        .map(m => ({ ...m, delta: this.baseline.sent && this.current?.sent
          ? rate(this.current, m.key) - rate(this.baseline, m.key) : null }));
    },
    windows() {
      return [{ title: 'Send day', best: bestWindow(this.history, true) },
        { title: 'Local send time', best: bestWindow(this.history, false) }];
    },
    suggestion() {
      if (this.campaign.status !== 'finished' || !this.current?.sent || this.history.length < 3) return '';
      if (this.metrics[0].delta < -1) return 'Try testing a different subject line on the next send. Confirmed opens are below your previous rate.';
      if (this.metrics[1].delta < -1) return 'Clicks are below your previous rate. Try moving the main call to action higher in your next email.';
      if (this.windows[1].best) return `Try a send during ${this.windows[1].best.label} and compare results with your usual time.`;
      return '';
    },
  },
  async mounted() {
    try { this.rows = await this.$api.campaignInsights(this.campaign.id); }
    catch { this.rows = []; }
    finally { this.loading = false; }
  },
  methods: {
    percent(row, key) {
      const value = rate(row, key);
      return value === null ? '—' : value.toFixed(1) + '%';
    },
    async showMap() {
      this.dialog = true;
      if (this.mapping) return;
      this.mapping = true;
      this.mapError = false;
      this.mapHTML = '';
      try {
        const { html, counts } = await this.$api.campaignInsights(this.campaign.id, true);
        const root = DOMPurify.sanitize(html, { RETURN_DOM: true, USE_PROFILES: { html: true },
          FORBID_TAGS: ['style', 'form', 'base', 'meta', 'link'], FORBID_ATTR: ['src', 'srcset', 'background', 'ping'] });
        const max = counts.reduce((n, v) => Math.max(n, v), 1);
        let links = 0;
        for (const el of root.querySelectorAll('[href]')) {
          const match = /^https:\/\/heatmap\.invalid\/(\d+)$/.exec(el.getAttribute('href'));
          el.removeAttribute('href');
          if (!match || el.tagName !== 'A') continue;
          const count = counts[Number(match[1])];
          if (!Number.isInteger(count)) continue;
          links++;
          const badge = document.createElement('span');
          const shade = count ? 55 - Math.round(26 * count / max) : 88;
          badge.style.cssText = `display:inline-block;padding:3px 8px;border-radius:12px;margin:3px;background:hsl(252 65% ${shade}%);color:${count ? 'white' : '#28204a'};font:bold 13px sans-serif`;
          badge.textContent = count + (count === 1 ? ' click' : ' clicks');
          el.after(badge);
        }
        if (links) this.mapHTML = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">${root.innerHTML}`;
      } catch { this.mapError = true; }
      finally { this.mapping = false; }
    },
  },
};
</script>
<style scoped>
.heatmap { width: 100%; height: 62vh; border: 0; background: white; }
</style>

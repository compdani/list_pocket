<template>
  <section v-if="failed || campaigns || system" class="widgets" :class="{ paired: campaigns && system }">
    <v-btn v-if="failed" variant="tonal" @click="load">{{ $t('globals.buttons.retry') }}</v-btn>
    <article v-if="campaigns" class="panel">
      <header>
        <h2 class="text-subtitle-1 font-weight-semibold">{{ $t('globals.terms.recent', { name: $t('globals.terms.campaigns').toLocaleLowerCase() }) }}</h2>
        <router-link :to="{ name: 'campaigns' }">{{ $t('globals.terms.campaigns') }} →</router-link>
      </header>
      <p v-if="!campaigns.length" class="text-medium-emphasis my-4">{{ $t('globals.messages.emptyState') }}</p>
      <div v-for="row in campaigns" :key="row.id" class="campaign">
        <entity-avatar :record-id="row.id" :name="row.name" :status="row.status" />
        <div class="identity">
          <router-link :to="{ name: 'campaign', params: { id: row.id } }">{{ row.name }}</router-link>
          <div v-if="isSendingInBatches(row)" class="text-caption text-medium-emphasis" data-cy="dashboard-batch-progress">
            {{ $t('campaigns.batchProgress', {
              sent: $utils.formatNumber(sendProgress(row).sent),
              total: $utils.formatNumber(sendProgress(row).toSend),
            }) }}
            · {{ $t('campaigns.nextBatchAt', { time: $utils.niceDate(row.sendAt, true) }) }}
            <v-progress-linear :model-value="sendProgress(row).percent" color="success" rounded height="3"
              class="mt-1 batch-bar" :aria-label="$t('campaigns.status.sendingBatches')" />
          </div>
          <div v-else class="text-caption text-medium-emphasis">
            {{ $t(scheduled(row) ? 'campaigns.scheduled' : 'globals.fields.createdAt') }}
            {{ $utils.niceDate(scheduled(row) || row.created, true) }}
          </div>
        </div>
        <v-chip :to="{ name: 'campaigns', query: { status: row.status } }" size="small"
          :color="isSendingInBatches(row) ? statusColors.running : statusColors[row.status]" variant="tonal">
          {{ isSendingInBatches(row) ? $t('campaigns.status.sendingBatches') : $t('campaigns.status.' + row.status) }}
        </v-chip>
        <v-btn v-if="$can('campaigns:get_analytics')" :to="{ name: 'campaignAnalytics', query: { id: row.id } }"
          icon="mdi-chart-bar" size="small" variant="text" :aria-label="$t('globals.terms.analytics') + ' · ' + row.name" />
      </div>
    </article>
    <article v-if="system" class="panel">
      <h2 class="text-subtitle-1 font-weight-semibold">{{ $t('globals.terms.system') }}</h2>
      <dl>
        <div><dt>{{ $t('dashboard.uptime') }}</dt><dd>{{ uptime }}</dd></div>
        <div><dt>{{ $t('dashboard.appMemory') }} (Go heap)</dt><dd>{{ mib(system.heap) }} MiB</dd></div>
        <div><dt>{{ $t('dashboard.cpuCores') }}</dt><dd>{{ system.cpus }}</dd></div>
        <div v-if="system.memoryTotal">
          <dt>{{ $t('dashboard.systemMemory') }}</dt>
          <dd>{{ mib(system.memoryUsed) }} / {{ mib(system.memoryTotal) }} MiB</dd>
          <v-progress-linear :model-value="100 * system.memoryUsed / system.memoryTotal"
            color="primary" rounded :aria-label="$t('dashboard.systemMemory')" />
        </div>
        <div v-if="system.load">
          <dt>{{ $t('dashboard.cpuLoad') }} (1 / 5 / 15 min)</dt>
          <dd>{{ system.load.map((n) => n.toFixed(2)).join(' / ') }}</dd>
        </div>
      </dl>
    </article>
  </section>
</template>

<script>
import EntityAvatar from './EntityAvatar.vue';
import { isSendingInBatches, sendProgress } from '../utils/campaignBatching.mjs';

export default {
  components: { EntityAvatar },
  props: { refresh: Number },
  data() {
    return {
      campaigns: null, system: null, failed: false, requestId: 0,
      statusColors: { running: 'success', scheduled: 'primary', paused: 'warning', cancelled: 'error' },
    };
  },
  computed: {
    uptime() {
      const seconds = this.system.uptime;
      const parts = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60];
      return parts.map((v) => String(v).padStart(2, '0')).join(':');
    },
  },
  watch: { refresh: 'load' },
  methods: {
    isSendingInBatches,
    sendProgress,
    scheduled(row) { return row.status === 'scheduled' && row.sendAt; },
    mib(bytes) { return Math.round(bytes / 1048576).toLocaleString(); },
    async load() {
      const id = ++this.requestId;
      this.failed = false;
      try {
        const data = await this.$api.getDashboardWidgets();
        if (id !== this.requestId) return;
        this.campaigns = data.campaigns;
        this.system = data.system;
      } catch {
        if (id === this.requestId) this.failed = true;
      }
    },
  },
  mounted() { this.load(); },
};
</script>

<style scoped>
.widgets { display: grid; gap: 16px; margin-bottom: 16px; align-items: stretch; font-size: 14px; }
.widgets.paired { grid-template-columns: minmax(0, 2fr) minmax(240px, 1fr); }
.panel { background: rgb(var(--v-theme-surface)); border: 1px solid var(--dashboard-border); border-radius: 12px; min-width: 0; padding: 14px; }
header, dl > div, .campaign { display: flex; align-items: center; gap: 8px; }
header, dl > div { flex-wrap: wrap; justify-content: space-between; }
h2, dd, dl { margin: 0; }
dl > div, .campaign { padding: 10px 0; border-bottom: 1px solid var(--dashboard-border); }
dl > div:last-child, .campaign:last-child { border: 0; padding-bottom: 0; }
.identity { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.identity a { color: inherit; text-decoration: none; font-weight: 500; }
.identity a:hover { text-decoration: underline; }
.batch-bar { max-width: 16rem; }
dd { font-variant-numeric: tabular-nums; font-weight: 500; }
@media (max-width: 960px) { .widgets.paired { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 480px) {
  .campaign { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; }
  .campaign .v-chip { grid-column: 2; justify-self: start; }
  .campaign .v-btn { grid-column: 3; grid-row: 1; }
}
</style>

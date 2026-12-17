<template>
  <v-dialog :model-value="true" max-width="640" scrollable @update:model-value="!$event && $emit('close')">
    <v-card>
      <v-card-title class="d-flex align-center">
        {{ fatigue ? 'Frequently emailed recipients' : 'Eligible recipients' }}
        <v-spacer />
        <v-btn variant="text" icon="mdi-close" aria-label="Close recipients" @click="$emit('close')" />
      </v-card-title>
      <div class="px-6 pb-3">
        <p class="text-body-2 text-medium-emphasis mb-4">
          Based on your current filters. Eligibility can change before delivery.
        </p>
        <v-text-field v-model="search" :label="audience.messenger === 'quo' ? 'Search by name or phone' : 'Search by name or email'"
          data-cy="recipient-search" variant="outlined" density="compact" clearable hide-details maxlength="500" />
      </div>
      <v-card-text class="pt-0" aria-live="polite">
        <v-progress-linear v-if="loading" indeterminate color="primary" />
        <v-alert v-else-if="failed" type="warning" variant="tonal">
          Couldn’t load recipients.
          <v-btn variant="text" @click="load(page)">Retry</v-btn>
        </v-alert>
        <p v-else-if="!rows.length" class="py-6 text-center">
          {{ search ? 'No eligible recipients match this search.' : 'No eligible recipients on this page.' }}
        </p>
        <ul v-else class="recipient-list">
          <li v-for="(row, index) in rows" :key="index" class="py-3">
            <div v-if="row.name" class="font-weight-medium">{{ row.name }}</div>
            <div class="text-body-2">{{ row.address }}</div>
            <div v-if="fatigue" class="text-caption">{{ row.emails }} campaign emails in the last 7 days</div>
          </li>
        </ul>
      </v-card-text>
      <v-card-actions>
        <v-btn :disabled="loading || page === 1" @click="load(page - 1)">Previous</v-btn>
        <v-spacer />
        <span class="text-caption">Page {{ page }}</span>
        <v-spacer />
        <v-btn :disabled="loading || !hasMore" @click="load(page + 1)">Next</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script>
export default {
  props: { fatigue: Boolean, audience: { type: Object, required: true } },
  emits: ['close'],
  data() {
    return { search: '', page: 1, rows: [], hasMore: false, loading: false, failed: false, seq: 0, timer: null };
  },
  watch: {
    audience: { deep: true, immediate: true, handler() { this.load(1); } },
    search() { this.load(1, 250); },
  },
  beforeUnmount() {
    clearTimeout(this.timer);
    this.seq += 1;
  },
  methods: {
    load(page, delay = 0) {
      clearTimeout(this.timer);
      const seq = ++this.seq;
      this.page = page;
      this.rows = [];
      this.loading = true;
      this.failed = false;
      this.hasMore = false;
      this.timer = setTimeout(async () => {
        try {
          const data = await this.$api.estimateCampaignAudience({
            ...this.audience, preview: { fatigue: this.fatigue, search: (this.search || '').trim(), page },
          });
          if (seq !== this.seq) return;
          this.rows = data.results;
          this.hasMore = data.hasMore;
        } catch {
          if (seq === this.seq) this.failed = true;
        } finally {
          if (seq === this.seq) this.loading = false;
        }
      }, delay);
    },
  },
};
</script>

<style scoped>
.recipient-list { list-style: none; padding: 0; overflow-wrap: anywhere; }
.recipient-list li + li { border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); }
</style>

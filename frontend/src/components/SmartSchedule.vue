<template>
  <v-sheet rounded="lg" color="surface-light" class="pa-3 mb-4" data-cy="smart-schedule">
    <div class="d-flex align-center flex-wrap ga-2">
      <strong>Suggested send time</strong>
      <v-spacer />
      <v-btn v-if="!result" variant="text" size="small" color="primary" :loading="busy" @click="suggest">Find a time</v-btn>
      <v-btn v-else variant="tonal" size="small" color="primary" data-cy="apply-time" @click="apply">Use this time</v-btn>
    </div>
    <template v-if="result">
      <p class="font-weight-medium">{{ result.date.toLocaleString() }} · {{ zone }}</p>
      <p class="text-body-2">{{ result.window.label }} had a {{ rate(result.window, 'clicks').toFixed(1) }}% click rate
        across {{ result.window.count }} comparable sends. {{ result.day ? 'Weekdays were ranked separately.' : 'No clear weekday winner yet.' }}</p>
      <p class="text-caption">This fills the date and time. Review and confirm scheduling separately.</p>
    </template>
    <p v-else class="text-body-2">{{ message || 'Based on click rates for earlier emails sharing a saved list.' }}</p>
  </v-sheet>
</template>

<script>
import { nextSendTime, rate } from '../api/campaignInsights.mjs';

export default {
  props: { id: String },
  emits: ['apply'],
  data: () => ({ rate, busy: false, result: null, message: '', zone: Intl.DateTimeFormat().resolvedOptions().timeZone }),
  methods: {
    async suggest() {
      this.busy = true;
      try {
        this.result = nextSendTime(await this.$api.campaignInsights(this.id));
        if (!this.result) this.message = 'No clear best time yet. Two time windows need at least three sends each and different click rates.';
      } catch { this.message = 'Could not load send history. Try again.'; }
      finally { this.busy = false; }
    },
    apply() {
      if (this.result.date <= new Date()) { this.suggest(); return; }
      this.$emit('apply', this.result.date);
      this.message = 'Time applied to draft. Review and confirm scheduling separately.';
      this.result = null;
    },
  },
};
</script>

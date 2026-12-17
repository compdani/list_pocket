<template>
  <v-card v-if="test" variant="outlined" class="mb-6" data-cy="subject-results">
    <v-card-text>
      <div class="d-flex align-center flex-wrap ga-2 mb-2">
        <h2 class="text-h6">Subject line test</h2>
        <v-chip v-if="test.winner" size="small" color="success">Subject {{ test.winner }} selected</v-chip>
        <v-chip v-else-if="waiting" size="small" color="warning">Waiting for a decision</v-chip>
      </div>
      <p v-if="campaign.status === 'cancelled' && !test.winner">Campaign cancelled.</p>
      <p v-else-if="waiting">Delivery is paused. {{ canChoose ? 'Choose a subject to send to the remaining eligible recipients.' : 'A sender must choose a subject to continue.' }}</p>
      <p v-else-if="!test.winner">{{ test.decideAt ? 'Measuring engagement until ' + cutoff : 'Sending the test groups.' }}</p>
      <p v-if="!test.decideAt && (test.winner || waiting)">Fewer than three recipients were available for testing.</p>
      <template v-if="test.decideAt && (test.winner || test.awaiting)">
        <v-table>
          <thead><tr><th>Subject</th><th>Sent</th><th>Unique opens</th><th v-if="test.clicksMeasured">Unique clicks</th></tr></thead>
          <tbody>
            <tr v-for="arm in ['A', 'B']" :key="arm">
              <td class="text-wrap">{{ arm }} · {{ subject(arm) }}</td>
              <td>{{ test['sent' + arm] }}</td>
              <td :class="{ 'font-weight-bold': metric === 'opens' }">{{ performanceFor('opens', arm) }}</td>
              <td v-if="test.clicksMeasured" :class="{ 'font-weight-bold': metric === 'clicks' }">{{ performanceFor('clicks', arm) }}</td>
            </tr>
          </tbody>
        </v-table>
        <p class="text-caption text-medium-emphasis mt-2">
          Test groups through {{ cutoff }}. Suspected privacy opens excluded.
          {{ metric === 'manual' ? 'Manual selection.' : 'Winner by unique ' + (metric === 'clicks' ? 'click' : 'open') + ' rate. A wins ties.' }}
        </p>
      </template>
      <div v-if="canChoose" class="d-flex flex-wrap ga-2 mt-4">
        <v-btn v-for="arm in ['A', 'B']" :key="arm" :data-cy="'choose-' + arm" color="primary"
          variant="outlined" @click="choice = arm">Choose {{ arm }}</v-btn>
      </div>
    </v-card-text>
    <v-dialog :model-value="!!choice" :persistent="sending" max-width="500" @update:model-value="choice = ''">
      <v-card v-if="choice">
        <v-card-title>Send subject {{ choice }}?</v-card-title>
        <v-card-text>
          <strong class="text-wrap">{{ subject(choice) }}</strong>
          <p class="mt-3">This starts delivery to the remaining eligible recipients. Test recipients are excluded. You cannot change the winner afterward.</p>
          <p v-if="campaign.resendDays" class="mt-2">Automatic follow-ups will begin after this campaign finishes.</p>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn :disabled="sending" @click="choice = ''">Cancel</v-btn>
          <v-btn color="primary" variant="flat" data-cy="send-winner" :loading="sending" @click="sendWinner">Send subject {{ choice }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-card>
</template>

<script>
export default {
  props: { campaign: { type: Object, required: true } },
  data: () => ({ choice: '', sending: false }),
  computed: {
    test() { return this.campaign.subjectTest; },
    metric() { return this.campaign.subjectSettings?.metric || 'opens'; },
    cutoff() { return new Date(this.test.decideAt).toLocaleString(); },
    waiting() { return this.test.awaiting && this.campaign.status === 'paused'; },
    canChoose() { return this.waiting && this.$can('campaigns:send') && this.$can('campaigns:manage', 'campaigns:manage_all'); },
  },
  methods: {
    subject(arm) { return arm === 'A' ? this.campaign.subject : this.campaign.subjectB; },
    performanceFor(key, arm) {
      const sent = this.test['sent' + arm];
      const count = this.test[key + arm];
      return sent ? `${count} (${(100 * count / sent).toFixed(1)}%)` : '—';
    },
    async sendWinner() {
      if (!this.canChoose || this.sending || !this.choice) return;
      this.sending = true;
      try {
        await this.$api.changeCampaignStatus(this.campaign.id, 'running', this.choice);
        this.choice = '';
        this.$router.push({ name: 'campaigns' });
      } finally {
        this.sending = false;
      }
    },
  },
};
</script>

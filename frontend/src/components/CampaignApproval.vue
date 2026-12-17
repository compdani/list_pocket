<template>
  <v-sheet border rounded="lg" class="pa-4 mb-4" data-cy="team-review">
    <div class="d-flex align-center flex-wrap ga-2">
      <h3 class="text-subtitle-1 font-weight-bold">Team review</h3>
      <v-chip v-if="review.state" size="small" :color="review.state === 'approved' ? 'success' : 'primary'">
        {{ labels[review.state] }}
      </v-chip>
      <v-spacer />
      <v-btn size="small" variant="text" :disabled="busy" @click="load()">Refresh</v-btn>
    </div>
    <v-progress-linear v-if="busy" indeterminate />
    <p v-if="review.required" class="text-body-2 my-2">Approval required. Saving a draft again clears approval.
      Scheduled campaigns must return to draft for edits.</p>
    <p v-else class="text-body-2 my-2">Optional feedback from campaign managers. Delivery is still available.</p>
    <p v-if="draft && review.state === 'pending' && !review.canDecide" class="text-body-2">
      Waiting for a teammate with send permission. Share the link to this Review tab with them.
    </p>
    <p v-if="draft && dirty" class="text-body-2 text-warning">Save your edits before requesting or deciding a review.</p>
    <v-checkbox v-if="draft && !review.required && review.state !== 'pending'" v-model="required"
      label="Require approval before sending or scheduling" density="compact" hide-details :disabled="busy" />
    <p v-if="required && !review.required" class="text-caption mb-3">Once requested, this stays on for this campaign. A second account with send permission is needed.</p>
    <v-textarea v-model="comment" label="Internal comment" rows="2" auto-grow maxlength="2000" variant="outlined"
      density="compact" hide-details class="my-3" :disabled="busy" data-cy="review-comment" />
    <div class="d-flex flex-wrap ga-2">
      <v-btn variant="outlined" size="small" :disabled="busy || !comment.trim()" @click="load('comment')">Comment</v-btn>
      <v-btn v-if="draft && review.state !== 'pending'" size="small" color="primary" variant="tonal"
        data-cy="request-review" :disabled="blocked" @click="load('request')">Request review</v-btn>
      <template v-if="draft && review.canDecide">
        <v-btn size="small" variant="outlined" :disabled="blocked || !comment.trim()" @click="load('changes')">Request changes</v-btn>
        <v-btn size="small" color="primary" :disabled="blocked" data-cy="approve-review" @click="load('approve')">Approve</v-btn>
      </template>
    </div>
    <div v-if="events.length" class="mt-4 overflow-y-auto" style="max-height: 240px">
      <div v-for="event in events" :key="event.id" class="py-2 text-body-2">
        <strong>{{ event.author }}</strong> {{ actions[event.action] }}
        <span class="text-caption text-medium-emphasis">{{ new Date(event.created).toLocaleString() }}</span>
        <div class="text-break" style="white-space: pre-wrap">{{ event.comment }}</div>
      </div>
    </div>
  </v-sheet>
</template>

<script>
export default {
  props: { campaign: Object, dirty: Boolean, active: Boolean },
  emits: ['status'],
  data: () => ({
    busy: false, required: false, comment: '', events: [], review: {},
    labels: { pending: 'Awaiting review', approved: 'Approved', changes: 'Changes requested', revised: 'Edited since review' },
    actions: { comment: 'commented', request: 'requested review', approve: 'approved', changes: 'requested changes' },
  }),
  computed: {
    draft() { return this.campaign.status === 'draft'; },
    blocked() { return this.busy || this.dirty || this.review.revision == null; },
  },
  watch: {
    active: { immediate: true, handler(value) { if (value) this.load(); } },
    'campaign.updatedAt'() { if (this.active) this.load(); },
  },
  methods: {
    async load(action) {
      if (this.busy) return;
      this.busy = true;
      try {
        const { id, updatedAt } = this.campaign;
        const { review, events } = action
          ? await this.$api.postCampaignReview(id, {
            action, required: this.required, comment: this.comment, revision: this.review.revision, updated: updatedAt,
          }) : await this.$api.getCampaignReview(id);
        if (action) this.comment = '';
        this.review = review;
        this.events = events;
        this.$emit('status', review);
      } finally { this.busy = false; }
    },
  },
};
</script>

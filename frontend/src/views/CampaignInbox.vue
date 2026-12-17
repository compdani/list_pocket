<template>
  <section>
    <page-header title="Campaign inbox" :count="items.length">
      <template #subtitle>Reviews, decisions, delivery problems and sends due in the next 24 hours. Times shown in {{ zone }}.</template>
      <template #actions>
        <v-btn variant="outlined" :to="{ name: 'campaigns' }">Campaigns</v-btn>
        <v-btn variant="outlined" :to="{ name: 'campaignCalendar' }">Calendar</v-btn>
        <v-btn icon="mdi-refresh" variant="text" aria-label="Refresh inbox" :loading="loading" @click="refresh" />
      </template>
    </page-header>
    <div class="d-flex align-center flex-wrap ga-2 mb-4">
      <v-tabs v-model="category" color="primary" show-arrows aria-label="Inbox category" class="flex-grow-1">
        <v-tab v-for="tab in tabs" :key="tab.id" :value="tab.id" :data-cy="'inbox-' + tab.id">
          {{ tab.name }} · {{ totals[tab.id] || 0 }}
        </v-tab>
      </v-tabs>
      <v-switch v-model="unreadOnly" :label="'Unread only (' + unread + ')'" color="primary" density="compact"
        hide-details class="flex-grow-0" data-cy="inbox-unread" />
    </div>
    <v-alert v-if="error" variant="tonal" type="warning" class="mb-3">Couldn’t refresh the inbox. Try refreshing again.</v-alert>
    <v-progress-linear v-if="loading && !items.length" indeterminate />
    <v-card v-else-if="filtered.length" variant="outlined">
      <article v-for="item in visible" :key="item.id" class="inbox-row d-flex align-center flex-wrap ga-3 pa-4"
        :class="{ unread: !item.seen }" data-cy="inbox-row">
        <div class="flex-grow-1 detail">
          <div class="d-flex align-center flex-wrap ga-2">
            <v-chip :color="types[item.kind].color" size="small">{{ types[item.kind].label }}</v-chip>
            <time class="text-caption text-medium-emphasis" :datetime="item.stamp">{{ new Date(item.stamp).toLocaleString() }}</time>
            <span v-if="!item.seen" class="text-caption text-primary font-weight-bold">Unread</span>
          </div>
          <h2 class="text-subtitle-1 font-weight-bold text-break mt-1">{{ item.name }}</h2>
          <p class="text-body-2 text-medium-emphasis">{{ item.status === 'cancelled' ? 'Delivery was cancelled because the sending channel was unavailable.' : types[item.kind].help }}</p>
        </div>
        <div class="d-flex align-center flex-wrap ga-2">
          <v-btn variant="text" size="small" :disabled="!!busy" @click="mark(item, !item.seen)">
            {{ item.seen ? 'Mark unread' : 'Mark read' }}
          </v-btn>
          <v-btn color="primary" variant="tonal" size="small"
            :to="{ name: 'campaign', params: { id: item.id }, hash: '#review' }"
            @click="!item.seen && mark(item, true)">{{ types[item.kind].action }}</v-btn>
        </div>
      </article>
    </v-card>
    <v-sheet v-else-if="!error" border rounded="lg" class="text-center pa-8" role="status">
      <h2 class="text-h6">{{ unreadOnly ? 'No unread items here' : 'You’re all caught up' }}</h2>
      <p class="text-body-2 mt-1">Items disappear when the campaign moves to the next stage.</p>
    </v-sheet>
    <v-pagination v-if="filtered.length > 20" v-model="page" :length="Math.ceil(filtered.length / 20)" class="mt-3" />
    <p class="text-caption text-medium-emphasis mt-4">Refreshes every minute. Marking an item as read only updates your inbox.</p>
  </section>
</template>

<script>
import PageHeader from '../components/PageHeader.vue';

const types = {
  pending: { tab: 'review', label: 'Review requested', color: 'primary', help: 'A teammate is waiting for your decision.', action: 'Review draft' },
  approved: { tab: 'decisions', label: 'Approved', color: 'success', help: 'Your draft was approved. Check delivery settings before sending.', action: 'Open draft' },
  changes: { tab: 'decisions', label: 'Changes requested', color: 'warning', help: 'Read the feedback and submit an updated draft.', action: 'See feedback' },
  revised: { tab: 'decisions', label: 'Edited since review', color: 'warning', help: 'The saved draft changed. Request a fresh review.', action: 'Open draft' },
  failure: { tab: 'failures', label: 'Delivery interrupted', color: 'error', help: 'Sending paused automatically. Check the channel and delivery logs before resuming.', action: 'Investigate' },
  scheduled: { tab: 'scheduled', label: 'Scheduled', color: 'primary', help: 'Delivery is due within 24 hours.', action: 'View schedule' },
};

export default {
  components: { PageHeader },
  data: () => ({
    types, category: 'all', unreadOnly: false, items: [], loading: false, busy: '', error: false,
    timer: null, page: 1, zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    tabs: [{ id: 'all', name: 'All' }, { id: 'review', name: 'To review' }, { id: 'decisions', name: 'My requests' },
      { id: 'scheduled', name: 'Upcoming' }, { id: 'failures', name: 'Delivery issues' }],
  }),
  computed: {
    unread() { return this.items.filter(item => !item.seen).length; },
    matches() { return this.unreadOnly ? this.items.filter(item => !item.seen) : this.items; },
    totals() {
      const counts = { all: this.matches.length };
      for (const item of this.matches) {
        const key = types[item.kind].tab;
        counts[key] = (counts[key] || 0) + 1;
      }
      return counts;
    },
    filtered() { return this.matches.filter(item => this.category === 'all' || types[item.kind].tab === this.category); },
    visible() { return this.filtered.slice((this.page - 1) * 20, this.page * 20); },
  },
  watch: {
    category() { this.page = 1; },
    unreadOnly() { this.page = 1; },
    filtered(rows) { this.page = Math.max(1, Math.min(this.page, Math.ceil(rows.length / 20))); },
  },
  mounted() {
    this.refresh();
    this.timer = setInterval(this.refresh, 60000);
    document.addEventListener('visibilitychange', this.refresh);
  },
  beforeUnmount() {
    clearInterval(this.timer);
    document.removeEventListener('visibilitychange', this.refresh);
  },
  methods: {
    async refresh() {
      if (document.hidden || this.loading || this.busy) return;
      this.loading = true;
      try {
        this.items = await this.$api.campaignInbox();
        this.error = false;
      } catch {
        this.error = true;
      } finally { this.loading = false; }
    },
    async mark(item, seen) {
      if (this.busy) return;
      this.busy = item.id;
      try {
        await this.$api.markCampaignInbox(item.id, item.token, seen);
        const current = this.items.find(row => row.id === item.id && row.token === item.token);
        if (current) current.seen = seen;
      } catch {
        this.error = true;
      } finally { this.busy = ''; }
    },
  },
};
</script>

<style scoped>
.detail { min-width: 0; flex-basis: 300px; }
.inbox-row { border-inline-start: 3px solid transparent; }
.inbox-row + .inbox-row { border-top: 1px solid rgba(var(--v-theme-on-surface), .12); }
.unread { border-inline-start-color: rgb(var(--v-theme-primary)); background: rgba(var(--v-theme-primary), .035); }
</style>

<template>
  <section>
    <page-header title="Campaign calendar">
      <template #subtitle>Times shown in {{ zone }}. Follow-ups appear when scheduled.</template>
      <template #actions>
        <v-btn variant="outlined" :to="{ name: 'campaigns' }" prepend-icon="mdi-format-list-bulleted">List view</v-btn>
        <v-btn v-if="$can('campaigns:manage', 'campaigns:manage_all')" color="primary" prepend-icon="mdi-plus"
          :to="{ name: 'campaign', params: { id: 'new' } }">New campaign</v-btn>
      </template>
    </page-header>
    <div class="d-flex flex-wrap align-center ga-2 mb-3">
      <v-btn variant="outlined" size="small" @click="anchor = dayjs()">Today</v-btn>
      <v-btn icon="mdi-chevron-left" variant="text" size="small" aria-label="Previous period" @click="shift(-1)" />
      <v-btn icon="mdi-chevron-right" variant="text" size="small" aria-label="Next period" @click="shift(1)" />
      <h2 class="text-h6" aria-live="polite">{{ heading }}</h2>
      <v-spacer />
      <v-btn icon="mdi-refresh" aria-label="Refresh calendar" size="small" variant="text" @click="load" />
      <v-btn-toggle v-model="view" mandatory variant="outlined" density="compact" color="primary">
        <v-btn value="month">Month</v-btn><v-btn value="week">Week</v-btn>
      </v-btn-toggle>
    </div>
    <p class="text-body-2 text-medium-emphasis mb-3">Select a campaign for details. Drag a scheduled campaign to another date to review a move.</p>
    <v-alert v-if="error" type="warning" variant="tonal" class="mb-3">Calendar unavailable. Refresh to try again.</v-alert>
    <v-progress-linear v-if="loading" indeterminate />
    <div class="calendar" :class="view">
      <div v-for="d in days.slice(0,7)" :key="d.key + '-header'" class="weekday">{{ d.date.format('ddd') }}</div>
      <div v-for="d in days" :key="d.key" class="day" :data-date="d.key"
        :class="{ muted: view === 'month' && !d.date.isSame(anchor, 'month'), target: hover === d.key }"
        @dragover.prevent="hover = dragged ? d.key : ''" @dragleave.self="hover = ''" @drop.prevent="drop(d)">
        <div class="date"><span :class="{ today: d.date.isSame(dayjs(), 'day') }">{{ d.date.format('D') }}</span>
          <span class="mobile">{{ d.date.format('ddd, MMM') }}</span></div>
        <button v-for="event in d.events" :key="event.id" type="button" class="event"
          :class="[event.status, { follow: event.followUp, movable: event.movable }]" :title="event.name"
          :draggable="event.movable" @dragstart="drag(event, $event)" @dragend="clearDrag" @click="open(event)">
          <small>{{ dayjs(event.at).format('HH:mm') }} · {{ label(event) }}</small>
          <strong>{{ event.name }}</strong>
        </button>
        <span v-if="view === 'week' && !d.events.length" class="text-caption text-medium-emphasis">No campaigns</span>
      </div>
    </div>
    <v-dialog :model-value="!!selected" max-width="510" :persistent="saving" @update:model-value="close">
      <v-card v-if="selected">
        <v-card-title class="text-wrap">{{ selected.name }}</v-card-title>
        <v-card-text>
          <div>{{ label(selected) }} · {{ selected.messenger }} · {{ format(selected.at) }}</div>
          <template v-if="selected.movable">
            <v-text-field v-model="localTime" label="Delivery time" type="datetime-local" variant="outlined" class="mt-5"
              :disabled="saving" :hint="zone" persistent-hint :error-messages="validTime ? [] : ['Choose a valid future time.']" />
            <template v-if="email && validTime">
              <v-progress-linear v-if="checking" indeterminate class="mt-3" />
              <v-alert v-else-if="checkError" type="warning" variant="tonal" class="mt-3">Audience comparison unavailable.</v-alert>
              <v-alert v-else-if="overlaps.length" type="warning" variant="tonal" class="mt-3" data-cy="overlaps">
                <strong>Estimated audience overlap</strong>
                <p v-for="row in overlaps" :key="row.id" class="mt-2">{{ row.name }} · {{ format(row.at) }} · {{ row.shared }} shared</p>
              </v-alert>
              <p v-else class="mt-3">No shared recipients found.</p>
              <p class="text-caption mt-2">Based on current eligibility for scheduled emails you can send within 24 hours on either side. Audiences can change.</p>
            </template>
          </template>
          <p v-else-if="selected.testing" class="mt-3">Test timing is managed by the A/B test.</p>
          <v-alert v-if="saveError" class="mt-3" type="warning">Could not move this campaign. Refresh to check its schedule.</v-alert>
        </v-card-text>
        <v-card-actions class="flex-wrap">
          <v-btn :disabled="saving" :to="{ name: 'campaign', params: { id: selected.id }, hash: '#review' }">Open campaign</v-btn>
          <v-spacer />
          <v-btn :disabled="saving" @click="close">Cancel</v-btn>
          <v-btn v-if="selected.movable" color="primary" variant="flat" data-cy="confirm-move" :loading="saving"
            :disabled="checking || !validTime || localTime === local(selected.at)" @click="save">Move send</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </section>
</template>
<script>
import dayjs from 'dayjs';
import PageHeader from '../components/PageHeader.vue';

const local = date => dayjs(date).format('YYYY-MM-DDTHH:mm');
export default {
  components: { PageHeader },
  data: () => ({
    anchor: dayjs(), view: 'month', rows: [], loading: false, error: false, seq: 0,
    zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    selected: null, localTime: '', dragged: null, hover: '', checking: false, checkError: false,
    overlaps: [], timer: null, comparison: 0, saving: false, saveError: false,
  }),
  computed: {
    start() { return (this.view === 'month' ? this.anchor.startOf('month') : this.anchor).startOf('week'); },
    end() { return this.view === 'month' ? this.anchor.endOf('month').endOf('week').add(1, 'day').startOf('day') : this.start.add(7, 'day'); },
    heading() {
      return this.view === 'month' ? this.anchor.format('MMMM YYYY')
        : this.start.format('MMM D') + ' – ' + this.end.subtract(1, 'day').format('MMM D, YYYY');
    },
    days() {
      const groups = new Map();
      for (const row of this.rows) {
        const key = dayjs(row.at).format('YYYY-MM-DD');
        if (!groups.has(key)) groups.set(key, []);
        groups.get(key).push(row);
      }
      return Array.from({ length: this.end.diff(this.start, 'day') }, (_, i) => {
        const date = this.start.add(i, 'day');
        const key = date.format('YYYY-MM-DD');
        return { date, key, events: groups.get(key) || [] };
      });
    },
    email() { return /^email(-|$)/.test(this.selected?.messenger); },
    validTime() { return local(this.localTime) === this.localTime && dayjs(this.localTime).isAfter(dayjs()); },
  },
  watch: {
    start: { immediate: true, handler: 'load' },
    localTime: 'compare',
  },
  beforeUnmount() { clearTimeout(this.timer); this.comparison++; this.seq++; },
  methods: {
    dayjs, local,
    format(date) { return dayjs(date).format('MMM D, YYYY HH:mm'); },
    label(row) {
      if (row.testing && row.status === 'scheduled') return 'A/B cutoff';
      return (row.followUp ? 'Follow-up · ' : '') + row.status;
    },
    shift(n) { this.anchor = this.anchor.add(n, this.view); },
    async load() {
      const seq = ++this.seq;
      this.loading = true;
      this.rows = [];
      this.error = false;
      try {
        const rows = await this.$api.campaignCalendar({ from: this.start.toISOString(), to: this.end.toISOString() });
        if (seq === this.seq) this.rows = rows;
      } catch { if (seq === this.seq) this.error = true; }
      finally { if (seq === this.seq) this.loading = false; }
    },
    drag(row, e) {
      if (!row.movable) return;
      this.dragged = row;
      e.dataTransfer.setData('text/plain', row.id);
      e.dataTransfer.effectAllowed = 'move';
    },
    clearDrag() { this.dragged = null; this.hover = ''; },
    drop(day) {
      if (this.dragged) this.open(this.dragged, day.key);
      this.clearDrag();
    },
    open(row, key) {
      this.selected = row;
      this.saveError = false;
      this.localTime = key ? key + local(row.at).slice(10) : local(row.at);
    },
    close() { this.selected = null; this.localTime = ''; },
    compare() {
      clearTimeout(this.timer);
      const token = ++this.comparison;
      this.overlaps = [];
      this.checkError = false;
      this.checking = !!this.selected?.movable && this.email && this.validTime;
      if (!this.checking) return;
      const date = dayjs(this.localTime);
      const compare = this.selected.id;
      this.timer = setTimeout(async () => {
        try {
          const rows = await this.$api.campaignCalendar({ compare, from: date.subtract(24, 'hour').toISOString(), to: date.add(24, 'hour').toISOString() });
          if (token === this.comparison) this.overlaps = rows;
        } catch { if (token === this.comparison) this.checkError = true; }
        finally { if (token === this.comparison) this.checking = false; }
      }, 250);
    },
    async save() {
      if (this.saving || !this.selected?.movable || !this.validTime || this.checking) return;
      this.saving = true;
      try {
        const date = dayjs(this.localTime);
        await this.$api.moveCampaign(this.selected.id, date.toISOString(), this.selected.revision);
        this.close();
        this.anchor = date;
        this.$utils.toast('Campaign rescheduled.');
      } catch { this.saveError = true; }
      finally { this.saving = false; }
    },
  },
};
</script>
<style scoped>
.calendar { display:grid; grid-template-columns:repeat(7,minmax(0,1fr)); border:1px solid rgba(var(--v-border-color),var(--v-border-opacity)); border-radius:12px; overflow:hidden; }
.weekday,.day { padding:8px; box-shadow:inset -1px -1px rgba(var(--v-border-color),var(--v-border-opacity)); }
.weekday { text-align:center; font-size:13px; font-weight:600; background:rgb(var(--v-theme-surface-light)); }
.day { min-height:112px; }
.week .day { min-height:340px; }
.muted { background:rgba(var(--v-theme-on-surface),.035); }
.date { display:flex; gap:4px; align-items:center; margin-bottom:4px; font-size:13px; }
.today { background:rgb(var(--v-theme-primary)); border-radius:50%; width:24px; line-height:24px; text-align:center; color:rgb(var(--v-theme-on-primary)); }
.event { display:block; width:100%; margin:4px 0; padding:5px 7px; text-align:left; font-size:13px; border-left:3px solid currentColor; border-radius:5px; overflow-wrap:anywhere; color:rgb(var(--v-theme-primary)); background:rgba(var(--v-theme-primary),.09); }
.event small,.event strong { display:block; }
.event.finished { color:rgb(var(--v-theme-on-surface)); background:rgba(var(--v-theme-on-surface),.06); }
.event.follow { color:rgb(var(--v-theme-secondary)); background:rgba(var(--v-theme-secondary),.12); }
.event.running { color:rgb(var(--v-theme-success)); }
.event.paused { color:rgb(var(--v-theme-warning)); }
.event.movable { cursor:grab; }
.event:hover,.target { outline:2px solid rgb(var(--v-theme-primary)); outline-offset:-2px; }
.mobile { display:none; }
@media(max-width:800px) {
  .calendar { display:block; }
  .weekday { display:none; }
  .mobile { display:inline; }
  .day,.week .day { min-height:42px; }
}
</style>

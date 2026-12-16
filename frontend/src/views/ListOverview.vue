<template>
  <section class="list-overview">
    <router-link :to="{ name: 'lists' }">← {{ $t('globals.terms.lists') }}</router-link>
    <v-btn v-if="failed" class="ma-4" @click="load">{{ $t('globals.buttons.retry') }}</v-btn>
    <v-skeleton-loader v-else-if="!list" type="heading, article" />
    <template v-else>
      <page-header :title="list.name" />
      <v-tabs :model-value="editing ? 'edit' : 'view'" color="primary" class="mb-5">
        <v-tab value="view" @click="changeTab(false)">{{ $t('globals.buttons.view') }}</v-tab>
        <v-tab v-if="canEdit" value="edit" @click="changeTab(true)">{{ $t('globals.buttons.edit') }}</v-tab>
      </v-tabs>
      <list-form v-if="editing" class="editor" :data="list" is-editing @finished="saved" @close="changeTab(false)" />
      <template v-else>
        <div class="d-flex flex-wrap ga-2 align-center">
          <v-chip size="small">{{ $t('lists.types.' + list.type) }}</v-chip>
          <v-chip size="small">{{ $t('lists.optin') }} · {{ $t('lists.optins.' + list.optin) }}</v-chip>
          <v-chip v-if="list.status === 'archived'" color="warning" size="small">{{ $t('lists.archived') }}</v-chip>
          <v-chip v-for="tag in list.tags" :key="tag" :to="{ name: 'lists', query: { tags: tag, status: list.status } }"
            color="primary" size="small">{{ tag }}</v-chip>
        </div>
        <p v-if="list.description" class="mt-3">{{ list.description }}</p>
        <div class="d-flex flex-wrap ga-4 text-caption text-medium-emphasis my-3">
          <span>{{ $t('globals.fields.id') }} <copy-text :text="list.id" /></span>
          <span>{{ $t('globals.fields.uuid') }} <copy-text :text="list.uuid" /></span>
        </div>
        <div class="stats">
          <v-card v-for="stat in stats" :key="stat.label" variant="outlined" class="panel pa-4"
            :to="$can('subscribers:get_all', 'subscribers:get') ? stat.to : undefined">
            <div class="text-body-2 text-medium-emphasis">{{ stat.label }}</div>
            <strong class="text-h5">{{ $utils.formatNumber(stat.count) }}</strong>
          </v-card>
        </div>
        <form class="range" @submit.prevent="refresh(1)">
          <v-text-field v-model="range.from" type="date" :label="$t('analytics.fromDate') + ' (UTC)'" density="compact" hide-details />
          <v-text-field v-model="range.to" type="date" :label="$t('analytics.toDate') + ' (UTC)'" density="compact" hide-details />
          <v-select v-model="range.interval" :items="intervals" :label="$t('lists.interval')" density="compact" hide-details />
          <v-btn type="submit" :disabled="!valid" :loading="busy" variant="tonal" color="primary">{{ $t('globals.buttons.refresh') }}</v-btn>
        </form>
        <p v-if="!valid" role="alert">{{ $t('lists.dateHint') }}</p>
        <v-btn v-if="analyticsFailed" @click="refresh(1)">{{ $t('globals.buttons.retry') }}</v-btn>
        <v-skeleton-loader v-else-if="!analytics" type="image" />
        <template v-else>
          <div :key="revision" class="charts">
            <div v-for="plot in plots" :key="plot.title" class="panel pa-4">
              <h2 class="text-h6">{{ plot.title }}</h2>
              <div class="d-flex flex-wrap ga-4 text-body-2 my-2">
                <span v-for="series in plot.data.datasets" :key="series.label">
                  <i :style="{ background: series.borderColor }" /> {{ series.label }}
                </span>
              </div>
              <chart :data="plot.data" />
              <p class="text-caption text-medium-emphasis mt-3">{{ plot.hint }}</p>
            </div>
          </div>
          <template v-if="campaigns">
            <h2 class="text-h6 mt-6 mb-2">{{ $t('globals.terms.campaigns') }} · {{ campaigns.total }}</h2>
            <p v-if="!campaigns.total">{{ $t('lists.noCampaigns') }}</p>
            <v-table v-else class="panel">
              <thead><tr>
                <th>{{ $t('globals.fields.name') }}</th>
                <th>{{ $t('globals.fields.status') }}</th>
                <th>{{ $t('globals.fields.createdAt') }}</th>
              </tr></thead>
              <tbody><tr v-for="row in campaigns.results" :key="row.id">
                <td><router-link :to="{ name: 'campaign', params: { id: row.id } }">{{ row.name }}</router-link></td>
                <td>{{ $t('campaigns.status.' + row.status) }}</td>
                <td>{{ $utils.niceDate(row.created) }}</td>
              </tr></tbody>
            </v-table>
            <v-pagination v-if="campaigns.total > campaigns.perPage" :model-value="page" :disabled="busy"
              :length="Math.ceil(campaigns.total / campaigns.perPage)" @update:model-value="refresh($event, applied)" />
          </template>
        </template>
      </template>
    </template>
  </section>
</template>

<script>
import Chart from '../components/Chart.vue';
import CopyText from '../components/CopyText.vue';
import PageHeader from '../components/PageHeader.vue';
import ListForm from './ListForm.vue';

const day = 86400000;
const date = (ms) => new Date(ms).toISOString().slice(0, 10);

export default {
  components: { Chart, CopyText, PageHeader, ListForm },
  data() {
    const now = Date.now();
    return {
      list: null, analytics: null, page: 1, busy: false, failed: false, analyticsFailed: false,
      request: 0, revision: 0, applied: null,
      range: { from: date(now - 29 * day), to: date(now), interval: 'day' },
    };
  },
  computed: {
    canEdit() {
      return this.$can('lists:manage_all') || this.$canList(this.list.id, 'list:manage');
    },
    editing() { return this.canEdit && this.$route.query.tab === 'edit'; },
    valid() {
      const span = Date.parse(this.range.to) - Date.parse(this.range.from);
      return span >= 0 && span <= 365 * day;
    },
    intervals() {
      return ['day', 'week', 'month'].map((value) => ({ value, title: this.$t('lists.' + value) }));
    },
    stats() {
      return ['', 'confirmed', 'unconfirmed', 'unsubscribed'].map((status) => ({
        label: this.$t(status ? 'subscribers.status.' + status : 'globals.terms.subscribers'),
        count: status ? this.list.subscriberStatuses?.[status] || 0 : this.list.subscriberCount,
        to: { name: 'subscribers_list', params: { listID: this.list.id }, query: status ? { subscription_status: status } : {} },
      }));
    },
    campaigns() { return this.analytics?.campaigns; },
    plots() {
      const rows = this.analytics.activity;
      const labels = rows.map((row) => row.date);
      const series = (key, label, color) => ({
        label: this.$t(label), data: rows.map((row) => row[key]), borderColor: color,
        backgroundColor: color, borderWidth: 2, pointRadius: rows.length > 40 ? 0 : 3,
      });
      const plots = [{
        title: this.$t('lists.activity'), hint: this.$t('lists.activityHint'),
        data: { labels, datasets: [series('subscriptions', 'lists.added', '#008477'),
          series('unsubscribes', 'subscribers.status.unsubscribed', '#db6942')] },
      }];
      if (rows[0]?.views != null) plots.push({
        title: this.$t('campaigns.views'), hint: this.$t('lists.viewHint'),
        data: { labels, datasets: [series('views', 'analytics.confirmedViews', '#5575cf')] },
      });
      return plots;
    },
  },
  watch: {
    '$route.params.id': { immediate: true, handler() { if (this.$route.name === 'list') this.load(); } },
  },
  methods: {
    changeTab(edit) {
      this.$router.replace({ query: { ...this.$route.query, tab: edit ? 'edit' : undefined } });
    },
    saved() {
      this.$api.getLists({ minimal: true, per_page: 'all', status: 'active' });
      this.load();
    },
    async load() {
      const token = ++this.request;
      this.failed = false;
      this.list = null;
      this.analytics = null;
      try {
        const list = await this.$api.getList(this.$route.params.id);
        if (token !== this.request) return;
        this.list = { ...list, tags: list.tags || [] };
        this.refresh(1);
      } catch {
        if (token === this.request) this.failed = true;
      }
    },
    async refresh(page, range = { ...this.range }) {
      const token = ++this.request;
      this.busy = true;
      this.analyticsFailed = false;
      try {
        const result = await this.$api.getListAnalytics(this.list.id, { ...range, page, per_page: 10 });
        if (token !== this.request) return;
        this.analytics = result;
        this.applied = range;
        this.page = page;
        this.revision += 1;
      } catch {
        if (token === this.request) this.analyticsFailed = true;
      } finally {
        if (token === this.request) this.busy = false;
      }
    },
  },
};
</script>

<style scoped>
.list-overview { overflow-wrap: anywhere; }
.editor { max-width: 680px; }
.stats, .charts { display: grid; gap: 1rem; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.charts { grid-template-columns: repeat(auto-fit, minmax(min(100%, 24rem), 1fr)); }
.panel { border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 12px; min-width: 0; }
.chart { position: relative; height: 220px; }
i { display: inline-block; width: .65rem; height: .65rem; border-radius: 50%; }
.range { margin: 1.75rem 0 1rem; display: flex; align-items: center; flex-wrap: wrap; gap: .75rem; }
.range > :deep(.v-input) { flex: 1 1 10rem; }
@media (max-width: 700px) {
  .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .5rem; }
}
</style>

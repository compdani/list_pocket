<template>
  <section class="analytics">
    <v-container class="analytics-container">
      <header class="page-header">
        <div class="header-content">
          <h1 class="text-h5 mb-1">
            {{ $t('analytics.title') }}
          </h1>
          <p class="text-body-2 text-medium-emphasis mt-2 analytics-subtitle">
            {{ $t('analytics.title') }} {{ $t('globals.terms.dashboard').toLowerCase() }}
          </p>
        </div>
      </header>

      <v-row v-if="serverConfig.privacy.disable_tracking || !serverConfig.privacy.individual_tracking">
        <v-col cols="12">
          <v-alert type="info" variant="tonal">
            <template v-if="serverConfig.privacy.disable_tracking">
              {{ $t('analytics.trackingDisabled') }}
            </template>
            <template v-else-if="!serverConfig.privacy.individual_tracking">
              {{ $t('analytics.nonIndividualTracking') }}
            </template>
          </v-alert>
        </v-col>
      </v-row>

      <v-card variant="outlined" class="mb-6 analytics-filters-card">
        <v-card-text>
          <v-form @submit.prevent="onSubmit">
            <v-row>
              <v-col cols="12" md="6">
                <v-autocomplete
                  v-model="form.campaigns"
                  :items="queriedCampaigns"
                  :label="$t('globals.terms.campaigns')"
                  item-title="name"
                  item-value="id"
                  return-object
                  multiple
                  chips
                  closable-chips
                  :placeholder="$t('globals.terms.campaigns')"
                  :loading="isSearchLoading"
                  @focus="ensureCampaignOptions"
                  @update:search="onCampaignSearch"
                />
              </v-col>

              <v-col cols="12" md="3">
                <v-text-field
                  :model-value="toDateTimeLocal(form.from)"
                  :label="$t('analytics.fromDate')"
                  type="datetime-local"
                  data-cy="from"
                  @update:model-value="onFromInput"
                />
              </v-col>

              <v-col cols="12" md="3">
                <v-text-field
                  :model-value="toDateTimeLocal(form.to)"
                  :label="$t('analytics.toDate')"
                  type="datetime-local"
                  data-cy="to"
                  @update:model-value="onToInput"
                />
              </v-col>

              <v-col cols="12" class="d-flex justify-end">
                <v-btn
                  type="submit"
                  color="primary"
                  :disabled="form.campaigns.length === 0"
                  data-cy="btn-search"
                  prepend-icon="mdi-magnify"
                >
                  {{ $t('globals.buttons.refresh') }}
                </v-btn>
              </v-col>
            </v-row>
          </v-form>
        </v-card-text>
      </v-card>

      <v-alert v-if="!form.campaigns.length" type="info" variant="tonal" class="mb-6">
        {{ $t('ui.analyticsSelectHelp') }}
      </v-alert>
      <template v-else>
      <campaign-insights v-if="form.campaigns.length === 1 && serverConfig.privacy.individual_tracking && !serverConfig.privacy.disable_tracking
        && form.campaigns[0].messenger === 'email' && form.campaigns[0].type === 'regular'"
        :key="form.campaigns[0].id" :campaign="form.campaigns[0]" />
      <subject-results v-if="form.campaigns.length === 1 && form.campaigns[0].subjectTest"
        :key="form.campaigns[0].id" :campaign="form.campaigns[0]" />

      <v-card v-if="linkedReport?.rows?.length && form.campaigns.length === 1 && form.campaigns[0].id === linkedReport.selected"
        variant="outlined" class="mb-6">
        <v-card-text>
          <h2 class="text-h6">Original and follow-ups</h2>
          <p class="text-body-2 text-medium-emphasis mb-4">Lifetime results across these emails. Each person counts once per metric. New readers and clickers are credited to the first email in sequence order where they engaged.</p>
          <div class="d-flex flex-wrap ga-4 mb-4">
            <div>
              <strong class="text-h5">{{ $utils.formatNumber(linkedReport.readers) }}</strong>
              <div>Unique confirmed openers</div>
            </div>
            <div>
              <strong class="text-h5 text-primary">+{{ $utils.formatNumber(linkedReport.readers - linkedReport.rows[0].opens) }}</strong>
              <div>Additional openers from follow-ups</div>
            </div>
            <div>
              <strong class="text-h5">{{ $utils.formatNumber(linkedReport.clickers) }}</strong>
              <div>Unique clickers</div>
            </div>
            <div>
              <strong class="text-h5 text-primary">+{{ $utils.formatNumber(linkedReport.clickers - linkedReport.rows[0].clicks) }}</strong>
              <div>Additional clickers from follow-ups</div>
            </div>
          </div>
          <v-table density="comfortable">
            <thead><tr><th>Campaign</th><th>Status</th><th>Sent</th><th>Unique opens</th><th>Unique clicks</th><th>New readers</th><th>New clickers</th></tr></thead>
            <tbody>
              <tr v-for="(row, index) in linkedReport.rows" :key="row.id">
                <td>
                  <div class="text-caption text-medium-emphasis">{{ index ? 'Follow-up' : 'Original' }}</div>
                  <router-link :to="{ name: 'campaign', params: { id: row.id } }">{{ row.name }}</router-link>
                </td>
                <td>{{ $t(`campaigns.status.${row.status}`) }}</td>
                <td>{{ $utils.formatNumber(row.sent) }}</td>
                <td>{{ $utils.formatNumber(row.opens) }}</td>
                <td>{{ $utils.formatNumber(row.clicks) }}</td>
                <td>{{ index ? '+' : '' }}{{ $utils.formatNumber(row.newOpens) }}</td>
                <td>{{ index ? '+' : '' }}{{ $utils.formatNumber(row.newClicks) }}</td>
              </tr>
            </tbody>
          </v-table>
        </v-card-text>
      </v-card>

      <!-- Open tracking breakdown panel -->
      <v-row v-if="openTrackingVisible" class="mb-6">
        <v-col cols="12">
          <v-card variant="outlined" class="analytics-section-card">
            <v-card-title class="text-subtitle-1 font-weight-bold pa-4 pb-2">
              {{ $t('analytics.openTracking') }}
            </v-card-title>
            <v-card-subtitle class="px-4 pb-3">
              {{ $t('analytics.openTrackingDesc') }}
            </v-card-subtitle>
            <v-card-text>
              <!-- Summary stat chips -->
              <v-row class="mb-2">
                <v-col cols="12" md="4">
                  <div class="pa-4 rounded-lg text-center analytics-stat analytics-stat-confirmed">
                    <div class="text-caption text-medium-emphasis mb-1">{{ $t('analytics.confirmedCount') }}</div>
                    <div class="text-h5 font-weight-bold text-success">
                      {{ $utils.niceNumber(serverConfig.privacy.individual_tracking ? counts.viewsUniqueTotal : counts.views) }}
                    </div>
                    <div v-if="serverConfig.privacy.individual_tracking" class="text-caption text-medium-emphasis">
                      {{ $utils.niceNumber(counts.views) }} {{ $t('analytics.totalViews').toLowerCase() }}
                    </div>
                  </div>
                </v-col>
                <v-col cols="12" md="4">
                  <div class="pa-4 rounded-lg text-center analytics-stat analytics-stat-raw">
                    <div class="text-caption text-medium-emphasis mb-1">{{ $t('analytics.rawCount') }}</div>
                    <div class="text-h5 font-weight-bold text-info">
                      {{ $utils.niceNumber(serverConfig.privacy.individual_tracking ? counts.viewsUniqueRawTotal : counts.viewsRaw) }}
                    </div>
                    <div v-if="serverConfig.privacy.individual_tracking" class="text-caption text-medium-emphasis">
                      {{ $utils.niceNumber(counts.viewsRaw) }} {{ $t('analytics.totalViews').toLowerCase() }}
                    </div>
                  </div>
                </v-col>
                <v-col cols="12" md="4">
                  <div class="pa-4 rounded-lg text-center analytics-stat analytics-stat-suspected">
                    <div class="text-caption text-medium-emphasis mb-1">{{ $t('analytics.suspectedCount') }}</div>
                    <div class="text-h5 font-weight-bold text-warning">
                      {{ $utils.niceNumber(serverConfig.privacy.individual_tracking ? counts.viewsUniqueSuspectedTotal : counts.viewsSuspected) }}
                    </div>
                  </div>
                </v-col>
              </v-row>

              <v-row>
                <v-col cols="12">
                  <v-progress-circular
                    v-if="openTrackingCombinedLoading"
                    indeterminate
                    color="primary"
                    class="mx-auto d-block mb-4"
                  />
                  <div v-else-if="openTrackingCombinedData">
                    <div class="analytics-legend d-flex align-center flex-wrap ga-2 mb-3">
                      <v-chip size="small" variant="tonal" color="success">
                        {{ openTrackingLineNames.confirmed }}
                      </v-chip>
                      <v-chip size="small" variant="tonal" color="info">
                        {{ openTrackingLineNames.rawUnique }}
                      </v-chip>
                      <v-chip
                        v-if="openTrackingLineNames.rawAll"
                        size="small"
                        variant="tonal"
                        color="grey"
                      >
                        {{ openTrackingLineNames.rawAll }}
                      </v-chip>
                      <v-chip size="small" variant="tonal" color="warning">
                        {{ openTrackingLineNames.suspected }}
                      </v-chip>
                    </div>
                    <div class="analytics-chart-wrap">
                      <chart type="line" :data="openTrackingCombinedData" />
                    </div>
                  </div>
                </v-col>
              </v-row>
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>

      <v-row>
        <v-col cols="12">
          <div v-for="k in analyticsChartKeys()" :key="k" class="mb-6">
            <template v-if="charts[k]">
              <v-card variant="outlined" class="analytics-section-card">
                <v-card-text>
                  <v-row>
                    <v-col cols="12" md="9">
                      <v-progress-circular
                        v-if="charts[k].loading"
                        indeterminate
                        color="primary"
                        class="mx-auto d-block mb-4"
                      />
                      <div v-else>
                        <h3 v-if="charts[k].chart !== null" class="text-h6 mb-3">
                          {{ charts[k].name }}
                          <span class="text-caption text-medium-emphasis">({{ $utils.niceNumber(counts[k]) }})</span>
                        </h3>
                        <div class="analytics-chart-wrap">
                          <chart :type="charts[k].type" :data="charts[k].data" :on-click="charts[k].onClick" />
                        </div>
                      </div>
                    </v-col>
                    <v-col cols="12" md="3">
                      <chart v-if="!charts[k].loading" type="donut" :data="charts[k].donutData" />
                    </v-col>
                  </v-row>
                </v-card-text>
              </v-card>
            </template>
          </div>
        </v-col>
      </v-row>
      </template>
    </v-container>
  </section>
</template>

<script>
import { defineAsyncComponent } from 'vue';
import dayjs from 'dayjs';
import CampaignInsights from '../components/CampaignInsights.vue';
import SubjectResults from '../components/SubjectResults.vue';
import { mapState } from 'vuex';
import { colors } from '../constants';
import { debounce } from '../utils/visiblePoll.mjs';

const Chart = defineAsyncComponent(() => import('../components/Chart.vue'));

const chartColorRed = '#ee7d5b';
const chartColors = [
  colors.primary,
  '#FFB50D',
  '#41AC9C',
  chartColorRed,
  '#7FC7BC',
  '#3a82d6',
  '#688ED9',
  '#FFC43D',
];

export default {
  components: {
    CampaignInsights,
    SubjectResults,
    Chart,
  },

  created() {
    // Typing in the campaign picker waits for a pause before searching.
    this.debouncedQueryCampaigns = debounce((q) => this.queryCampaigns(q), 300);
  },

  beforeUnmount() {
    this.debouncedQueryCampaigns.cancel();
  },

  data() {
    return {
      linkedReport: null,
      reportSeq: 0,
      isSearchLoading: false,
      queriedCampaigns: [],

      // Data for each view.
      counts: {
        viewsUnique: 0,
        viewsUniqueTotal: 0,
        views: 0,
        viewsUniqueRaw: 0,
        viewsUniqueRawTotal: 0,
        viewsRaw: 0,
        viewsUniqueSuspected: 0,
        viewsUniqueSuspectedTotal: 0,
        viewsSuspected: 0,
        clicks: 0,
        bounces: 0,
        unsubscribes: 0,
        links: 0,
      },
      urls: [],
      charts: {
        viewsUnique: {
          name: this.$t('analytics.uniqueViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignUniqueViewCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        viewsUniqueTotal: {
          name: this.$t('analytics.uniqueViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignUniqueViewTotalCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        views: {
          name: this.$t('analytics.totalViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignViewCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        viewsRaw: {
          name: this.$t('analytics.rawViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignRawViewCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        viewsUniqueRaw: {
          name: this.$t('analytics.uniqueRawViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignUniqueRawViewCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        viewsUniqueRawTotal: {
          name: this.$t('analytics.uniqueRawViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignUniqueRawViewTotalCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        viewsSuspected: {
          name: this.$t('analytics.suspectedViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignSuspectedViewCounts,
          chartFn: this.makeCharts,
          donutColor: '#FFB50D',
          loading: false,
        },

        viewsUniqueSuspected: {
          name: this.$t('analytics.uniqueSuspectedViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignUniqueSuspectedViewCounts,
          chartFn: this.makeCharts,
          donutColor: '#FFB50D',
          loading: false,
        },

        viewsUniqueSuspectedTotal: {
          name: this.$t('analytics.uniqueSuspectedViews'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignUniqueSuspectedViewTotalCounts,
          chartFn: this.makeCharts,
          donutColor: '#FFB50D',
          loading: false,
        },

        clicks: {
          name: this.$t('campaigns.clicks'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignClickCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        bounces: {
          name: this.$t('globals.terms.bounces'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignBounceCounts,
          chartFn: this.makeCharts,
          donutColor: chartColorRed,
          loading: false,
        },

        unsubscribes: {
          name: this.$t('analytics.unsubscribes'),
          type: 'line',
          data: null,
          fn: this.$api.getCampaignUnsubscribeCounts,
          chartFn: this.makeCharts,
          loading: false,
        },

        links: {
          name: this.$t('analytics.links'),
          type: 'bar',
          data: null,
          chart: null,
          loading: false,
          fn: this.$api.getCampaignLinkCounts,
          chartFn: this.makeLinksChart,
          onClick: this.onLinkClick,
        },
      },

      form: {
        campaigns: [],
        from: null,
        to: null,
      },
    };
  },

  methods: {
    resetChartState() {
      this.linkedReport = null;
      this.reportSeq += 1;
      Object.keys(this.counts).forEach((k) => {
        this.counts[k] = 0;
      });

      Object.keys(this.charts).forEach((k) => {
        this.charts[k].data = null;
        this.charts[k].donutData = null;
        this.charts[k].loading = false;
      });
    },

    fetchAnalyticsForSelection() {
      if (this.form.campaigns.length === 1 && this.serverConfig.privacy.individual_tracking && !this.serverConfig.privacy.disable_tracking) {
        const selected = this.form.campaigns[0].id;
        const seq = ++this.reportSeq;
        this.$api.getCampaignFollowUps(selected).then((report) => {
          if (seq === this.reportSeq) this.linkedReport = { ...report, selected };
        });
      }
      const confirmedChartKey = this.serverConfig.privacy.individual_tracking ? 'viewsUnique' : 'views';
      const allKeys = [...new Set([
        ...this.analyticsChartKeys(),
        ...this.openTrackingChartKeys(),
        ...this.openTrackingCountKeys(),
        confirmedChartKey,
      ])];

      allKeys.forEach((k) => {
        this.getData(k, this.form.campaigns);
      });
    },

    loadFromRouteQuery() {
      const now = dayjs().set('hour', 23).set('minute', 59).set('seconds', 0);
      const weekAgo = now.subtract(7, 'day').set('hour', 0).set('minute', 0);
      const fromUnix = Number(this.$route.query.from);
      const toUnix = Number(this.$route.query.to);
      const from = Number.isFinite(fromUnix) && fromUnix > 0 ? dayjs.unix(fromUnix) : weekAgo;
      const to = Number.isFinite(toUnix) && toUnix > 0 ? dayjs.unix(toUnix) : now;
      this.form.from = from.toDate();
      this.form.to = to.toDate();

      const ids = this.$utils.parseQueryIDs(this.$route.query.id);
      if (ids.length === 0) {
        this.form.campaigns = [];
        this.resetChartState();
        this.ensureCampaignOptions();
        return;
      }

      this.isSearchLoading = true;
      // Only metadata is needed for the picker, not the campaign bodies.
      Promise.allSettled(ids.map((id) => this.$api.getCampaign(id, { no_body: true }))).then((responses) => {
        const selectedCampaigns = responses
          .filter((r) => r.status === 'fulfilled')
          .map((r) => this.formatCampaignOption(r.value));

        this.form.campaigns = selectedCampaigns;
        this.mergeCampaignOptions(selectedCampaigns);
        this.resetChartState();
        this.fetchAnalyticsForSelection();
      }).finally(() => {
        this.isSearchLoading = false;
      });
    },

    formatCampaignOption(campaign) {
      return {
        ...campaign,
        name: campaign.name,
      };
    },

    mergeCampaignOptions(campaigns = []) {
      const merged = [...this.queriedCampaigns];
      const seen = new Set(merged.map((item) => item.id));

      campaigns.forEach((campaign) => {
        if (!campaign || !campaign.id || seen.has(campaign.id)) {
          return;
        }

        merged.push(campaign);
        seen.add(campaign.id);
      });

      this.queriedCampaigns = merged;
    },

    parseDateTimeLocal(value) {
      const rawValue = typeof value === 'string'
        ? value
        : value && typeof value === 'object' && 'target' in value
          ? value.target?.value
          : '';

      if (!rawValue) {
        return null;
      }

      const parsed = dayjs(rawValue);
      return parsed.isValid() ? parsed.toDate() : null;
    },

    toDateTimeLocal(value) {
      if (!value) {
        return '';
      }

      const parsed = dayjs(value);
      return parsed.isValid() ? parsed.format('YYYY-MM-DDTHH:mm') : '';
    },

    onFromInput(value) {
      this.form.from = this.parseDateTimeLocal(value);
      this.onFromDateChange();
    },

    onToInput(value) {
      this.form.to = this.parseDateTimeLocal(value);
      this.onToDateChange();
    },

    onFromDateChange() {
      if (this.form.from && this.form.to && this.form.from > this.form.to) {
        this.form.to = dayjs(this.form.from).add(7, 'day').toDate();
      }
    },

    onToDateChange() {
      if (this.form.from && this.form.to && this.form.from > this.form.to) {
        this.form.from = dayjs(this.form.to).add(-7, 'day').toDate();
      }
    },

    formatDateTime(point) {
      const parsed = dayjs(point?.timestamp || point);
      if (!parsed.isValid()) {
        return '';
      }

      return point?.bucket === 'hour'
        ? parsed.format('MMM D, h:mm A')
        : parsed.format('MMM D, YYYY');
    },

    makeLinksChart(typ, camps, data) {
      this.urls = [];
      const labels = data.map((l) => {
        try {
          this.urls.push(l.url);
          const u = new URL(l.url);
          if (l.url.length > 80) {
            return `${u.hostname}${u.pathname.substr(0, 50)}..`;
          }
          return u.hostname + u.pathname;
        } catch {
          return l.url;
        }
      });

      const out = {
        labels,
        datasets: [
          {
            data: data.map((l) => l.count),
            backgroundColor: chartColors,
          }],
      };

      return { points: out, donut: null };
    },

    makeCharts(typ, campaigns, data) {
      // Make a campaign id => camp lookup map to group incoming
      // data by campaigns.
      const camps = campaigns.reduce((obj, c) => {
        const out = { ...obj };
        out[c.id] = c;
        return out;
      }, {});
      const campIDs = Object.keys(camps);
      const labels = [...new Set(data.map((item) => this.formatDateTime(item)))];
      const firstHourlyPoint = data.find((item) => item.bucket === 'hour');
      const transitionLabel = firstHourlyPoint ? this.formatDateTime(firstHourlyPoint) : null;

      // datasets[] array for line chart.
      const lines = campIDs.map((id, n) => {
        const points = data.filter((item) => item.campaignId === id);

        return {
          label: camps[id].name,
          data: points.map((item) => ({ x: this.formatDateTime(item), y: item.count })),
          borderColor: chartColors[n % campIDs.length],
          borderWidth: 2,
          pointHoverBorderWidth: 5,
          pointBorderWidth: 0.5,
        };
      });

      // Donut.
      const donutLabels = [];
      const points = campIDs.map((id) => {
        donutLabels.push(camps[id].name);
        const sum = data.reduce((a, item) => (item.campaignId === id ? a + item.count : a), 0);
        return sum;
      });

      const donut = {
        labels: donutLabels,
        datasets: [{
          data: points, backgroundColor: chartColors, borderWidth: 6,
        }],
      };
      return {
        points: {
          labels,
          datasets: lines,
          transitionLabel,
        },
        donut,
      };
    },

    aggregateLineDatasets(lineData, labels = []) {
      if (!lineData || !Array.isArray(lineData.labels) || !Array.isArray(lineData.datasets)) {
        return null;
      }

      const allLabels = labels.length > 0 ? labels : lineData.labels;
      const totals = new Map(allLabels.map((label) => [label, 0]));
      lineData.datasets.forEach((dataset) => {
        (dataset.data || []).forEach((point) => {
          if (!point || typeof point.x === 'undefined') {
            return;
          }
          const current = totals.get(point.x) || 0;
          totals.set(point.x, current + (point.y || 0));
        });
      });

      return allLabels.map((label) => ({ x: label, y: totals.get(label) || 0 }));
    },

    onSubmit() {
      this.$router.push({ query: { id: this.form.campaigns.map((c) => c.id), from: dayjs(this.form.from).unix(), to: dayjs(this.form.to).unix() } });
    },

    onCampaignSearch(q) {
      this.debouncedQueryCampaigns(q);
    },

    queryCampaigns(q = '') {
      this.debouncedQueryCampaigns?.cancel();
      this.campaignQuerySeq = (this.campaignQuerySeq || 0) + 1;
      const seq = this.campaignQuerySeq;
      this.isSearchLoading = true;
      this.$api.getCampaigns({
        query: (q || '').trim(),
        order_by: 'created_at',
        order: 'DESC',
        per_page: 20,
      }).then((data) => {
        // A newer search superseded this one.
        if (seq !== this.campaignQuerySeq) return;
        const options = (data.results || []).map((c) => this.formatCampaignOption(c));
        this.mergeCampaignOptions([...this.form.campaigns, ...options]);
      }).finally(() => {
        if (seq === this.campaignQuerySeq) this.isSearchLoading = false;
      });
    },

    ensureCampaignOptions() {
      if (this.queriedCampaigns.length > 0) {
        return;
      }

      this.queryCampaigns('');
    },

    getData(typ, camps) {
      this.charts[typ].loading = true;
      // Call the HTTP API.
      this.charts[typ].fn({
        id: camps.map((c) => c.id),
        from: this.form.from,
        to: this.form.to,
      }).then((data) => {
        // Set the total count.
        this.counts[typ] = data.reduce((sum, d) => sum + d.count, 0);

        const { points, donut } = this.charts[typ].chartFn(typ, camps, data);
        this.charts[typ].data = points;
        this.charts[typ].donutData = donut;
        this.charts[typ].loading = false;
      });
    },

    onLinkClick(e) {
      const bars = e.chart.getElementsAtEventForMode(e, 'nearest', { intersect: true }, true);
      if (bars.length > 0) {
        window.open(this.urls[bars[0].index], '_blank', 'noopener noreferrer');
      }
    },

    analyticsChartKeys() {
      if (this.serverConfig.privacy.disable_tracking) {
        return ['clicks', 'bounces', 'unsubscribes', 'links'];
      }

      if (!this.serverConfig.privacy.individual_tracking) {
        return ['clicks', 'bounces', 'unsubscribes', 'links'];
      }

      return ['clicks', 'bounces', 'unsubscribes', 'links'];
    },

    openTrackingChartKeys() {
      if (this.serverConfig.privacy.individual_tracking) {
        return ['viewsUniqueRaw', 'viewsUniqueSuspected'];
      }
      return ['viewsRaw', 'viewsSuspected'];
    },

    openTrackingCountKeys() {
      if (this.serverConfig.privacy.individual_tracking) {
        return ['views', 'viewsUniqueTotal', 'viewsRaw', 'viewsUniqueRawTotal', 'viewsUniqueSuspectedTotal'];
      }
      return ['views', 'viewsRaw', 'viewsSuspected'];
    },
  },

  watch: {
    '$route.query': {
      handler() {
        this.loadFromRouteQuery();
      },
      immediate: true,
    },
  },

  computed: {
    ...mapState(['serverConfig']),

    openTrackingVisible() {
      return !this.serverConfig.privacy.disable_tracking
        && (this.form.campaigns.length > 0)
        && (this.counts.viewsRaw > 0 || this.counts.viewsUniqueRaw > 0 || this.counts.viewsUniqueRawTotal > 0
            || this.counts.viewsSuspected > 0 || this.counts.viewsUniqueSuspected > 0 || this.counts.viewsUniqueSuspectedTotal > 0
            || this.counts.views > 0 || this.counts.viewsUnique > 0 || this.counts.viewsUniqueTotal > 0);
    },

    openTrackingCombinedLoading() {
      const confirmedKey = this.serverConfig.privacy.individual_tracking ? 'viewsUnique' : 'views';
      const keys = this.serverConfig.privacy.individual_tracking
        ? [...this.openTrackingChartKeys(), 'viewsRaw', confirmedKey]
        : [...this.openTrackingChartKeys(), confirmedKey];
      return keys.some((key) => this.charts[key]?.loading);
    },

    openTrackingCombinedData() {
      const [rawKey, suspectedKey] = this.openTrackingChartKeys();
      const confirmedKey = this.serverConfig.privacy.individual_tracking ? 'viewsUnique' : 'views';
      const confirmedChart = this.charts[confirmedKey]?.data;
      const rawChart = this.charts[rawKey]?.data;
      const suspectedChart = this.charts[suspectedKey]?.data;
      if (!confirmedChart || !rawChart || !suspectedChart) {
        return null;
      }

      const labels = [...new Set([
        ...(confirmedChart.labels || []),
        ...(rawChart.labels || []),
        ...(suspectedChart.labels || []),
      ])];
      const confirmedSeries = this.aggregateLineDatasets(confirmedChart, labels);
      const rawSeries = this.aggregateLineDatasets(rawChart, labels);
      const suspectedSeries = this.aggregateLineDatasets(suspectedChart, labels);
      const rawAllSeries = this.serverConfig.privacy.individual_tracking
        ? this.aggregateLineDatasets(this.charts.viewsRaw?.data, labels)
        : null;
      if (!confirmedSeries || !rawSeries || !suspectedSeries || labels.length === 0) {
        return null;
      }

      const datasets = [
        {
          label: this.charts[confirmedKey].name,
          data: confirmedSeries,
          borderColor: '#4CAF50',
          borderWidth: 2,
          pointHoverBorderWidth: 5,
          pointBorderWidth: 0.5,
        },
        {
          label: this.charts[rawKey].name,
          data: rawSeries,
          borderColor: '#3a82d6',
          borderWidth: 2,
          pointHoverBorderWidth: 5,
          pointBorderWidth: 0.5,
        },
      ];

      if (rawAllSeries) {
        datasets.push({
          label: this.charts.viewsRaw.name,
          data: rawAllSeries,
          borderColor: '#9E9E9E',
          borderWidth: 2,
          pointHoverBorderWidth: 5,
          pointBorderWidth: 0.5,
        });
      }

      datasets.push({
        label: this.charts[suspectedKey].name,
        data: suspectedSeries,
        borderColor: '#FFB50D',
        borderWidth: 2,
        pointHoverBorderWidth: 5,
        pointBorderWidth: 0.5,
      });

      return {
        labels,
        transitionLabel: rawChart.transitionLabel || suspectedChart.transitionLabel || null,
        datasets,
      };
    },

    openTrackingLineNames() {
      const [rawKey, suspectedKey] = this.openTrackingChartKeys();
      const confirmedKey = this.serverConfig.privacy.individual_tracking ? 'viewsUnique' : 'views';
      return {
        confirmed: this.charts[confirmedKey]?.name || '',
        rawUnique: this.charts[rawKey]?.name || '',
        rawAll: this.serverConfig.privacy.individual_tracking ? this.charts.viewsRaw?.name || '' : '',
        suspected: this.charts[suspectedKey]?.name || '',
      };
    },
  },

};
</script>

<style scoped>
.analytics-container {
  max-width: none;
  padding: 0;
}

.analytics-subtitle {
  letter-spacing: 0.1px;
}

.analytics-filters-card {
  background: rgba(var(--v-theme-surface), 0.9);
  border-color: rgba(var(--v-theme-on-surface), 0.08);
}

.analytics-section-card {
  background: rgba(var(--v-theme-surface), 0.98);
  border-color: rgba(var(--v-theme-on-surface), 0.08);
}

.analytics-stat {
  border: 1px solid rgba(var(--v-theme-on-surface), 0.08);
}

.analytics-stat-confirmed {
  background: rgba(76, 175, 80, 0.08);
}

.analytics-stat-raw {
  background: rgba(25, 118, 210, 0.08);
}

.analytics-stat-suspected {
  background: rgba(251, 140, 0, 0.12);
}

.analytics-chart-wrap {
  min-height: 320px;
}

@media (max-width: 960px) {
  .analytics-chart-wrap {
    min-height: 280px;
  }
}

@media (max-width: 600px) {
  .analytics-filters-card :deep(.v-card-text),
  .analytics-section-card :deep(.v-card-text) {
    padding: 0.9rem;
  }

  .analytics-section-card :deep(.v-card-title) {
    padding: 0.9rem 0.9rem 0.35rem;
    font-size: 0.95rem;
  }

  .analytics-section-card :deep(.v-card-subtitle) {
    padding: 0 0.9rem 0.7rem;
    white-space: normal;
    line-height: 1.35;
  }

  .analytics-stat {
    padding: 0.8rem !important;
  }

  .analytics-chart-wrap {
    min-height: 230px;
  }
}

.analytics-legend :deep(.v-chip) { color: rgba(var(--v-theme-on-surface), 0.9) !important; font-weight: 600; font-size: 0.8125rem; }
.analytics-legend :deep(.v-chip:nth-child(1)) { border-inline-start: 3px solid rgb(var(--v-theme-success)); }
.analytics-legend :deep(.v-chip:nth-child(2)) { border-inline-start: 3px solid rgb(var(--v-theme-info)); }
.analytics-legend :deep(.v-chip:nth-child(3)) { border-inline-start: 3px solid rgb(var(--v-theme-secondary)); }
.analytics-legend :deep(.v-chip:last-child) { border-inline-start: 3px solid rgb(var(--v-theme-warning)); }
</style>

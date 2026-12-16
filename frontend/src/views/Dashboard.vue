<template>
  <section class="dashboard content">
    <header class="dashboard-header">
      <div>
        <h1 class="text-h5 font-weight-semibold">{{ $t('dashboard.workspaceOverview') }}</h1>
        <p class="text-body-2 text-medium-emphasis mb-0">{{ $utils.niceDate(new Date()) }}</p>
      </div>
      <div class="dashboard-actions">
        <v-btn :to="{ name: 'inbox' }" variant="text" prepend-icon="mdi-inbox-outline">{{ $t('menu.inbox') }}</v-btn>
        <v-btn :to="{ name: 'campaigns' }" color="primary" variant="flat" prepend-icon="mdi-rocket-launch-outline">{{ $t('globals.terms.campaigns') }}</v-btn>
      </div>
    </header>

    <section class="counts">
      <div class="overview-grid relative">
        <template v-if="isCountsLoading">
          <div v-for="n in 4" :key="n" class="overview-card" aria-hidden="true">
            <v-skeleton-loader type="heading, list-item@3" color="transparent" />
          </div>
        </template>

        <template v-else>
          <article class="overview-card" data-cy="lists">
            <router-link :to="{ name: 'lists', query: { status: 'all' } }" class="metric-head">
              <p class="metric-value">
                <span class="metric-icon"><v-icon icon="mdi-format-list-bulleted-square" size="20" /></span>
                {{ $utils.niceNumber(counts.lists.total) }}
              </p>
              <p class="metric-label">
                {{ $tc('globals.terms.list', counts.lists.total) }}
              </p>
            </router-link>
            <ul class="metric-breakdown">
              <li>
                <router-link :to="{ name: 'lists', query: { type: 'public', status: 'all' } }">
                  <span class="metric-count">{{ $utils.niceNumber(counts.lists.public) }}</span>
                  {{ $t('lists.types.public') }}
                </router-link>
              </li>
              <li>
                <router-link :to="{ name: 'lists', query: { type: 'private', status: 'all' } }">
                  <span class="metric-count">{{ $utils.niceNumber(counts.lists.private) }}</span>
                  {{ $t('lists.types.private') }}
                </router-link>
              </li>
              <li>
                <router-link :to="{ name: 'lists', query: { optin: 'single', status: 'all' } }">
                  <span class="metric-count">{{ $utils.niceNumber(counts.lists.optinSingle) }}</span>
                  {{ $t('lists.optins.single') }}
                </router-link>
              </li>
              <li>
                <router-link :to="{ name: 'lists', query: { optin: 'double', status: 'all' } }">
                  <span class="metric-count">{{ $utils.niceNumber(counts.lists.optinDouble) }}</span>
                  {{ $t('lists.optins.double') }}
                </router-link>
              </li>
            </ul>
          </article>

          <article class="overview-card" data-cy="campaigns">
            <router-link :to="{ name: 'campaigns' }" class="metric-head">
              <p class="metric-value">
                <span class="metric-icon"><v-icon icon="mdi-rocket-launch-outline" size="20" /></span>
                {{ $utils.niceNumber(counts.campaigns.total) }}
              </p>
              <p class="metric-label">
                {{ $tc('globals.terms.campaign', counts.campaigns.total) }}
              </p>
            </router-link>
            <ul v-if="Object.keys(counts.campaigns.byStatus || {}).length" class="metric-breakdown">
              <li v-for="(num, status) in counts.campaigns.byStatus || {}" :key="status">
                <router-link :to="{ name: 'campaigns', query: { status } }">
                  <span class="metric-count" :data-cy="`campaigns-${status}`">{{ $utils.niceNumber(num) }}</span>
                  {{ $t(`campaigns.status.${status}`) }}
                  <span v-if="status === 'running' && Number(num) > 0" class="running-indicator" aria-hidden="true" />
                </router-link>
              </li>
            </ul>
            <router-link v-else-if="$can('campaigns:manage', 'campaigns:manage_all')" class="metric-create"
              :to="{ name: 'campaign', params: { id: 'new' } }">
              <v-icon icon="mdi-plus" size="16" /> {{ $t('campaigns.newCampaign') }}
            </router-link>
          </article>

          <article class="overview-card" data-cy="subscribers">
            <router-link :to="{ name: 'subscribers' }" class="metric-head">
              <p class="metric-value">
                <span class="metric-icon"><v-icon icon="mdi-account-multiple" size="20" /></span>
                {{ $utils.niceNumber(counts.subscribers.total) }}
              </p>
              <p class="metric-label">
                {{ $tc('globals.terms.subscriber', counts.subscribers.total) }}
              </p>
            </router-link>

            <ul class="metric-breakdown">
              <li>
                <router-link :to="{ name: 'subscribers', query: { status: 'blocklisted' } }">
                  <span class="metric-count">{{ $utils.niceNumber(counts.subscribers.blocklisted) }}</span>
                  {{ $t('subscribers.status.blocklisted') }}
                </router-link>
              </li>
              <li>
                <router-link :to="{ name: 'subscribers', query: { status: 'orphan' } }">
                  <span class="metric-count">{{ $utils.niceNumber(counts.subscribers.orphans) }}</span>
                  {{ $t('dashboard.orphanSubs') }}
                </router-link>
              </li>
              <li>
                <router-link :to="{ name: 'subscribers', query: { status: 'unsubscribed' } }">
                  <span class="metric-count">{{ $utils.niceNumber(counts.unsubscribes || 0) }}</span>
                  {{ $t('analytics.unsubscribes') }}
                </router-link>
              </li>
            </ul>

          </article>

          <router-link :to="{ name: 'campaigns' }" class="overview-card">

            <div class="messages-block" data-cy="messages">
              <p class="metric-value">
                <span class="metric-icon"><v-icon icon="mdi-email-outline" size="20" /></span>
                {{ $utils.niceNumber(counts.messages) }}
              </p>
              <p class="metric-label">
                {{ $t('dashboard.messagesSent') }}
              </p>
              <p class="text-body-2 text-medium-emphasis mt-4">{{ $t('dashboard.messagesHelp') }}</p>
            </div>
          </router-link>
        </template>
      </div>

      <div class="charts-card relative">
        <div v-if="isChartsLoading" class="section-loading">
          <v-progress-circular indeterminate color="primary" size="40" />
        </div>
        <article class="charts-panel">
          <div class="charts-grid">
            <div class="chart-block">
              <h3 class="text-subtitle-1 font-weight-semibold chart-title">
                {{ $t('analytics.openTracking') }}
              </h3>
              <div v-if="openTrackingBreakdown" class="chart-legend">
                <span class="legend-chip legend-chip-confirmed">
                  {{ $t('analytics.uniqueConfirmedViews') }}
                  <template v-if="openTrackingSummary">
                    · {{ openTrackingSummary.confirmedRate }}%
                  </template>
                </span>
                <span class="legend-chip legend-chip-all-raw">
                  {{ $t('analytics.rawViews') }}
                </span>
                <span class="legend-chip legend-chip-raw">
                  {{ $t('analytics.uniqueRawViews') }}
                </span>
                <span class="legend-chip legend-chip-suspected">
                  {{ $t('analytics.suspectedViews') }}
                </span>
              </div>
              <chart type="line" v-if="openTrackingBreakdown" :data="openTrackingBreakdown" />
              <p v-else-if="!isChartsLoading" class="chart-empty text-medium-emphasis">
                <v-icon icon="mdi-email-open-outline" size="28" class="mb-3" />
                <strong>{{ $t('dashboard.noOpensYet') }}</strong>
                <span>{{ $t('dashboard.opensHelp') }}</span>
                <router-link :to="{ name: 'campaigns' }">{{ $t('globals.terms.campaigns') }} →</router-link>
              </p>
            </div>
            <div class="chart-block">
              <h3 class="text-subtitle-1 font-weight-semibold chart-title">
                {{ $t('dashboard.linkClicks') }}
              </h3>
              <chart type="line" v-if="campaignClicks" :data="campaignClicks" />
              <p v-else-if="!isChartsLoading" class="chart-empty text-medium-emphasis">
                <v-icon icon="mdi-cursor-default-click-outline" size="28" class="mb-3" />
                <strong>{{ $t('dashboard.noClicksYet') }}</strong>
                <span>{{ $t('dashboard.clicksHelp') }}</span>
                <router-link :to="{ name: 'campaigns' }">{{ $t('globals.terms.campaigns') }} →</router-link>
              </p>
            </div>
          </div>
        </article>
      </div>
    </section>

    <dashboard-widgets v-if="fetchRequestId && $can('campaigns:get', 'campaigns:get_all', 'settings:get')" :refresh="fetchRequestId" />
    <plugin-slot name="dashboard.widgets" />
  </section>
</template>

<script>
import { defineAsyncComponent } from 'vue';
import DashboardWidgets from '../components/DashboardWidgets.vue';
import dayjs from 'dayjs';
import { colors } from '../constants';
import { events } from '../utils/events';

const Chart = defineAsyncComponent(() => import('../components/Chart.vue'));

export default {
  components: {
    Chart,
    DashboardWidgets,
  },

  data() {
    return {
      isChartsLoading: true,
      isCountsLoading: true,
      fetchRequestId: 0,
      campaignClicks: null,
      openTrackingBreakdown: null,
      openTrackingSummary: null,
      counts: {
        lists: {},
        subscribers: {},
        campaigns: {},
        unsubscribes: 0,
        messages: 0,
      },
    };
  },

  methods: {
    async fetchData() {
      const requestId = this.fetchRequestId + 1;
      this.fetchRequestId = requestId;
      this.isCountsLoading = true;
      this.isChartsLoading = true;
      try {
        const [countsData, chartsData] = await Promise.all([
          this.$api.getDashboardCounts(),
          this.$api.getDashboardCharts(),
        ]);

        if (requestId !== this.fetchRequestId) {
          return;
        }

        this.counts = countsData || this.counts;
        const confirmedViews = chartsData.campaignViews || chartsData.campaignViewsConfirmed || [];
        const rawUniqueViews = chartsData.campaignViewsRaw || [];
        this.campaignClicks = this.makeChart(chartsData.linkClicks);
        this.openTrackingBreakdown = this.makeOpenTrackingChart(
          confirmedViews,
          chartsData.campaignViewsAllRaw || chartsData.campaignViewsAll || [],
          rawUniqueViews,
          chartsData.campaignViewsSuspected,
        );
        this.openTrackingSummary = this.makeOpenTrackingSummary(confirmedViews, countsData);
      } finally {
        if (requestId === this.fetchRequestId) {
          this.isCountsLoading = false;
          this.isChartsLoading = false;
        }
      }
    },

    makeChart(data) {
      if (!Array.isArray(data) || data.length === 0) {
        return null;
      }
      return {
        labels: data.map((d) => dayjs(d.date).format('DD MMM')),
        datasets: [
          {
            data: [...data.map((d) => d.count)],
            borderColor: colors.primary,
            borderWidth: 2,
            pointHoverBorderWidth: 5,
            pointBorderWidth: 0.5,
          },
        ],
      };
    },

    makeOpenTrackingChart(confirmedViews, allRawViews, rawViews, suspectedViews) {
      const hasConfirmed = Array.isArray(confirmedViews) && confirmedViews.length > 0;
      const hasAllRaw = Array.isArray(allRawViews) && allRawViews.length > 0;
      const hasRaw = Array.isArray(rawViews) && rawViews.length > 0;
      const hasSuspected = Array.isArray(suspectedViews) && suspectedViews.length > 0;
      if (!hasConfirmed && !hasAllRaw && !hasRaw && !hasSuspected) {
        return null;
      }

      const confirmedMap = new Map(
        (hasConfirmed ? confirmedViews : []).map((point) => [dayjs(point.date).format('DD MMM'), point.count]),
      );
      const allRawMap = new Map(
        (hasAllRaw ? allRawViews : []).map((point) => [dayjs(point.date).format('DD MMM'), point.count]),
      );
      const rawMap = new Map(
        (hasRaw ? rawViews : []).map((point) => [dayjs(point.date).format('DD MMM'), point.count]),
      );
      const suspectedMap = new Map(
        (hasSuspected ? suspectedViews : []).map((point) => [dayjs(point.date).format('DD MMM'), point.count]),
      );

      const labels = [...new Set([
        ...Array.from(confirmedMap.keys()),
        ...Array.from(allRawMap.keys()),
        ...Array.from(rawMap.keys()),
        ...Array.from(suspectedMap.keys()),
      ])];

      return {
        labels,
        datasets: [
          {
            data: labels.map((label) => confirmedMap.get(label) || 0),
            borderColor: '#4CAF50',
            borderWidth: 2,
            pointHoverBorderWidth: 5,
            pointBorderWidth: 0.5,
          },
          {
            data: labels.map((label) => allRawMap.get(label) || 0),
            borderColor: '#9E9E9E',
            borderWidth: 2,
            pointHoverBorderWidth: 5,
            pointBorderWidth: 0.5,
          },
          {
            data: labels.map((label) => rawMap.get(label) || 0),
            borderColor: '#3a82d6',
            borderWidth: 2,
            pointHoverBorderWidth: 5,
            pointBorderWidth: 0.5,
          },
          {
            data: labels.map((label) => suspectedMap.get(label) || 0),
            borderColor: '#FFB50D',
            borderWidth: 2,
            pointHoverBorderWidth: 5,
            pointBorderWidth: 0.5,
          },
        ],
      };
    },

    makeOpenTrackingSummary(confirmedViews, countsData = this.counts) {
      const confirmed = this.sumCounts(confirmedViews);
      const sent = Number(countsData && countsData.messages) || 0;
      if (sent <= 0) {
        return {
          confirmed,
          sent,
          confirmedRate: '0.0',
        };
      }

      return {
        confirmed,
        sent,
        confirmedRate: ((confirmed / sent) * 100).toFixed(1),
      };
    },

    sumCounts(points) {
      if (!Array.isArray(points) || points.length === 0) {
        return 0;
      }
      return points.reduce((total, point) => total + (Number(point.count) || 0), 0);
    },
  },

  computed: {
    dayjs() {
      return dayjs;
    },
  },

  created() {
    events.$on('page.refresh', this.fetchData);
  },

  beforeUnmount() {
    events.$off('page.refresh', this.fetchData);
  },

  mounted() {
    this.fetchData();
  },
};
</script>

<style scoped>
.dashboard {
  --dashboard-border: rgba(var(--v-border-color), var(--v-border-opacity));
  --dashboard-border-strong: rgba(var(--v-border-color), calc(var(--v-border-opacity) * 2));
  --dashboard-surface-soft: rgb(var(--v-theme-surface-light));
}

.dashboard-header {
  margin-bottom: 24px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 16px;
}

.dashboard-actions { display: flex; flex-wrap: wrap; gap: 8px; }


.relative {
  position: relative;
}

.section-loading {
  align-items: center;
  background: rgba(var(--v-theme-surface), 0.72);
  border-radius: 12px;
  display: flex;
  inset: 0;
  justify-content: center;
  position: absolute;
  z-index: 2;
}

.overview-grid {
  display: grid;
  gap: 16px;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin-bottom: 16px;
}

.overview-card a { color: inherit; text-decoration: none; }
.overview-card a:hover { text-decoration: underline; }
.overview-card {
  background: rgb(var(--v-theme-surface));
  border: 1px solid var(--dashboard-border);
  border-radius: 12px;
  color: inherit;
  display: block;
  min-width: 0;
  overflow-wrap: anywhere;
  padding: 16px;
  text-decoration: none;
}

.overview-card:hover {
  border-color: rgba(var(--v-theme-primary), 0.35);
}

.metric-head, .messages-block {
  display: block;
  position: relative;
}
.metric-head, .messages-block .metric-label {
  padding-bottom: 12px;
  border-bottom: 1px solid var(--dashboard-border);
  margin-bottom: 8px;
}

.metric-value {
  align-items: center;
  color: rgba(var(--v-theme-on-surface), var(--v-high-emphasis-opacity));
  display: flex;
  font-size: clamp(1.5rem, 2.2vw, 2rem);
  padding-inline-end: 38px;
  letter-spacing: -.04em;
  font-weight: 700;
  gap: 8px;
  line-height: 1.15;
  margin: 0;
}

.metric-value.compact {
  font-size: 1.5rem;
}

.metric-icon {
  position: absolute;
  inset-inline-end: 0;
  top: 0;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  color: rgb(var(--metric-color, var(--v-theme-primary)));
  background: rgba(var(--metric-color, var(--v-theme-primary)), .12);
  align-items: center;
  justify-content: center;
  display: inline-flex;
  font-size: 1.1rem;
}

.overview-card[data-cy="campaigns"] { --metric-color: var(--v-theme-info); }
.overview-card[data-cy="subscribers"] { --metric-color: var(--v-theme-deep-purple); }
.messages-block { --metric-color: var(--v-theme-warning); }
.overview-card .metric-create { color: rgb(var(--v-theme-primary)); font-size: .875rem; }
.metric-label {
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
  margin: 6px 0 0;
}

.metric-breakdown {
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
  list-style: none;
  margin: 0;
  padding: 0;
}

.metric-breakdown li a {
  width: 100%;
  align-items: center;
  display: flex;
  font-size: .875rem;
  gap: 8px;
  padding: 4px 0;
}

.metric-breakdown .metric-count {
  color: rgba(var(--v-theme-on-surface), var(--v-high-emphasis-opacity));
  font-weight: 700;
  order: 2;
  margin-inline-start: auto;
  font-variant-numeric: tabular-nums;
}

.running-indicator {
  animation: dashboard-running-pulse 1.2s ease-in-out infinite;
  border-radius: 999px;
  color: rgb(var(--v-theme-success));
  display: inline-block;
  height: 8px;
  width: 8px;
  background: currentColor;
}

@keyframes dashboard-running-pulse {
  0%,
  100% {
    opacity: 0.35;
    transform: scale(0.85);
  }
  50% {
    opacity: 1;
    transform: scale(1);
  }
}


.charts-card {
  margin-bottom: 16px;
}

.charts-panel {
  padding: 0;
}

.charts-grid {
  display: grid;
  gap: 16px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.chart-block {
  background: rgb(var(--v-theme-surface));
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 12px;
  padding: 14px;
  min-width: 0;
}

.chart-empty a { color: rgb(var(--v-theme-primary)); text-underline-offset: 3px; }

.chart-empty {
  display: grid;
  min-height: 144px;
  gap: 6px;
  justify-items: center;
  font-size: 0.875rem;
  place-content: center;
  text-align: center;
}

.chart-block :deep(.chart) {
  height: 280px;
}

.chart-block :deep(canvas) {
  max-height: 280px;
}

.chart-title {
  margin-bottom: 8px !important;
}

.chart-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 8px;
}

.legend-chip {
  border-radius: 999px;
  font-size: 0.75rem;
  font-weight: 600;
  padding: 2px 10px;
}

.legend-chip-confirmed {
  background: rgba(76, 175, 80, 0.16);
  color: rgb(var(--v-theme-success));
}

.legend-chip-raw {
  background: rgba(58, 130, 214, 0.12);
  color: rgb(var(--v-theme-primary));
}

.legend-chip-all-raw {
  background: rgba(var(--v-theme-on-surface), 0.16);
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
}

.legend-chip-suspected {
  background: rgba(255, 181, 13, 0.2);
  color: rgb(var(--v-theme-warning));
}


@media (max-width: 1150px) {
  .overview-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 540px) {
  .overview-grid { grid-template-columns: 1fr; gap: 10px; }
}
@media (max-width: 960px) {
  .charts-grid {
    grid-template-columns: 1fr;
  }

}
</style>

<template>
  <section class="campaigns">
    <page-header :title="$t('globals.terms.campaigns')" :count="campaigns.total">
      <template #actions>
        <v-btn v-if="canOrganize" :to="{ name: 'campaignInbox' }" variant="outlined">
          Inbox <v-chip v-if="inboxUnread" color="primary" size="x-small" class="ml-2" :aria-label="inboxUnread + ' unread'">{{ inboxUnread }}</v-chip>
        </v-btn>
        <v-btn :to="{ name: 'campaignCalendar' }" variant="outlined" prepend-icon="mdi-calendar-clock-outline">Calendar</v-btn>
        <v-btn v-if="$can('campaigns:manage', 'campaigns:manage_all')" :to="{ name: 'audienceSegments' }" variant="outlined">
          My segments
        </v-btn>
        <v-btn
          v-if="$can('campaigns:manage', 'campaigns:manage_all')"
          :to="{ name: 'campaign', params: { id: 'new' } }"
          color="primary"
          variant="flat"
          prepend-icon="mdi-plus"
          data-cy="btn-new"
        >
          {{ $t('campaigns.newCampaign') }}
        </v-btn>
        <v-btn
          v-if="$can('campaigns:manage', 'campaigns:manage_all') && hasQuoMessenger"
          :to="{ name: 'campaign', params: { id: 'new' }, query: { channel: 'sms' } }"
          variant="tonal"
          color="primary"
          prepend-icon="mdi-message-text-outline"
          data-cy="btn-new-sms"
        >
          {{ $t('campaigns.newSmsCampaign') }}
        </v-btn>
        <template v-if="$can('campaigns:manage', 'campaigns:manage_all')">
          <v-btn
            v-for="channel in pluginChannelList"
            :key="channel.id"
            :to="{ name: 'campaign', params: { id: 'new' }, query: { channel: channel.id } }"
            variant="tonal"
            color="primary"
            :prepend-icon="channel.icon || 'mdi-puzzle-outline'"
          >
            {{ channel.label }}
          </v-btn>
        </template>
      </template>
    </page-header>

    <v-tabs :model-value="queryParams.status || 'all'" color="primary" show-arrows class="mb-4"
      aria-label="Campaign status" @update:model-value="filterStatus">
      <v-tab value="all">All campaigns</v-tab>
      <v-tab v-for="status in ['draft', 'scheduled', 'running', 'paused', 'finished', 'cancelled']"
        :key="status" :value="status">{{ $t(`campaigns.status.${status}`) }}</v-tab>
    </v-tabs>

    <query-bar
      v-model="queryParams.query"
      :placeholder="$t('campaigns.queryPlaceholder')"
      :search-label="$t('globals.buttons.search')"
      input-cy="search"
      submit-cy="btn-search"
      @submit="onSearchSubmit"
    >
      <template #filters>
        <template v-if="canOrganize">
          <v-select :model-value="queryParams.folder || null" :items="folders" label="My folders" class="query-tags"
            variant="outlined" density="compact" clearable hide-details
            @update:model-value="queryParams.folder = $event || ''; onSearchSubmit()" />
          <v-btn :variant="queryParams.favorites ? 'tonal' : 'outlined'" :aria-pressed="!!queryParams.favorites"
            @click="queryParams.favorites = queryParams.favorites ? '' : 'true'; onSearchSubmit()">★ Favorites</v-btn>
        </template>
        <v-combobox
          v-model="queryParams.tags"
          :items="campaignTagOptions"
          :aria-label="$t('globals.terms.tags')"
          :label="$t('globals.terms.tags')"
          :placeholder="$t('globals.terms.tags')"
          class="query-tags"
          variant="outlined"
          density="compact"
          multiple
          chips
          closable-chips
          clearable
          hide-details
          @update:model-value="onTagFilterChange"
        />
      </template>
    </query-bar>

    <bulk-action-bar
      :selected-count="bulk.checked.length"
      :total="campaigns.total"
      :show-select-all="!bulk.all && !queryParams.folder && !queryParams.favorites && !queryParams.status && !queryParams.tags.length && campaigns.total > campaigns.perPage"
      select-all-cy="select-all-campaigns"
      @select-all="onSelectAll"
    >
      <v-btn
        variant="text"
        size="small"
        prepend-icon="mdi-trash-can-outline"
        data-cy="btn-delete-campaigns"
        @click="deleteCampaigns"
      >
        {{ $t('globals.buttons.delete') }}
      </v-btn>
    </bulk-action-bar>

    <admin-data-table
      :headers="tableHeaders"
      :items="campaigns.results || []"
      :items-length="campaigns.total || 0"
      :loading="loading.campaigns"
      :page="queryParams.page"
      :items-per-page="queryParams.perPage"
      :sort-by="tableSortBy"
      :model-value="bulk.checked"
      class="admin-data-table campaigns-table"
      item-value="id"
      return-object
      show-select
      @update:model-value="updateCheckedCampaigns"
      @update:options="onTableOptionsChange"
      @update:page="onPageChange"
    >
      <template #[`item.status`]="{ item }">
        <div>
          <div>
            <router-link :to="{ name: 'campaign', params: { id: item.id } }">
              <v-chip :class="isSendingInBatches(item) ? 'running' : item.status" size="small"
                data-cy="campaign-status">
                {{ isSendingInBatches(item) ? $t('campaigns.status.sendingBatches') : $t(`campaigns.status.${item.status}`) }}
              </v-chip>
              <v-progress-circular
                v-if="isRunning(item.id)"
                indeterminate
                size="20"
                width="2"
                class="ml-2"
              />
            </router-link>
          </div>
          <v-chip v-if="item.reviewState && item.status === 'draft'" class="mt-1" size="small"
            :color="item.reviewState === 'approved' ? 'success' : 'primary'"
            :to="{ name: 'campaign', params: { id: item.id }, hash: '#review' }">
            {{ { pending: 'Awaiting review', changes: 'Changes requested', approved: 'Approved', revised: 'Edited since review' }[item.reviewState] }}
          </v-chip>
          <div v-if="isSendingInBatches(item)" class="batch-progress text-caption text-medium-emphasis mt-2"
            data-cy="campaign-batch-progress">
            <v-progress-linear :model-value="sendProgress(getCampaignStats(item)).percent" color="success"
              rounded height="4" class="mb-1" :aria-label="$t('campaigns.status.sendingBatches')" />
            {{ $t('campaigns.batchProgress', {
              sent: $utils.formatNumber(sendProgress(getCampaignStats(item)).sent),
              total: $utils.formatNumber(sendProgress(getCampaignStats(item)).toSend),
            }) }}
            <br />
            <v-icon size="small">mdi-timer-sand</v-icon>
            {{ $t('campaigns.nextBatch', { time: $utils.duration(new Date(), item.sendAt, true) }) }}
            <br />
            {{ formatListTimestamp(item.sendAt) }}
          </div>
          <div v-else-if="isSheduled(item) && !isDone(item) && item.status !== 'draft'" class="text-caption text-medium-emphasis mt-2">
            <v-icon size="small">mdi-alarm</v-icon>
            <span v-if="!isDone(item) && !isRunning(item)">
              {{ $utils.duration(new Date(), item.sendAt, true) }}
              <br />
            </span>
            {{ formatListTimestamp(item.sendAt) }}
          </div>
        </div>
      </template>

      <template #[`item.name`]="{ item }">
        <div class="d-flex align-start ga-2">
          <entity-avatar :record-id="item.id" :name="item.name" :status="item.status" />
          <div class="flex-grow-1" style="min-width: 0">
            <div>
              <v-chip v-if="item.type === 'optin'" size="small" class="mr-2">
                {{ $t('lists.optin') }}
              </v-chip>
              <router-link :to="{ name: 'campaign', params: { id: item.id } }">
                {{ item.name }}
              </router-link>
              <copy-text :text="item.name" hide-text />
              <template v-if="canOrganize">
                <v-btn size="small" variant="text" icon :aria-label="'Favorite ' + item.name"
                  :aria-pressed="!!organized[item.id]?.favorite" :disabled="busyLibrary"
                  @click="saveOrganization(item.id, { favorite: !organized[item.id]?.favorite })">
                  <span class="text-h6" :class="{ 'text-primary': organized[item.id]?.favorite }">{{ organized[item.id]?.favorite ? '★' : '☆' }}</span>
                </v-btn>
                <v-btn size="small" variant="tonal" :disabled="busyLibrary" title="Folder and internal notes"
                  @click="openOrganization(item)">{{ organized[item.id]?.folder || 'Organize' }}</v-btn>
              </template>
              <v-chip v-if="item.nonOpenerSource" size="small" color="primary" class="ml-2"
                :to="{ name: 'campaign', params: { id: item.nonOpenerSource } }">Follow-up ↗</v-chip>
              <v-chip v-else-if="item.resendDays" size="small" color="primary" class="ml-2">
                {{ item.deliveryRules?.steps?.length ? (1 + item.deliveryRules.steps.length) + ' follow-ups' : 'Follow-up' }} · +{{ item.resendDays }}d
              </v-chip>
            </div>
            <div class="text-caption text-medium-emphasis mt-1">
              <copy-text :text="item.subjectTest?.winner === 'B' ? item.subjectB : item.subject" />
              <div v-if="item.subjectB" class="text-primary">
                <template v-if="item.subjectTest?.winner">A/B · Subject {{ item.subjectTest.winner }} selected</template>
                <template v-else-if="item.subjectTest?.awaiting && item.status === 'paused'">A/B · Waiting for a winner</template>
                <template v-else-if="item.subjectTest?.decideAt && item.status !== 'cancelled'">A/B · Measurement ends {{ formatListTimestamp(item.subjectTest.decideAt) }}</template>
                <template v-else>A/B subject test</template>
              </div>
            </div>
            <div class="mt-1">
              <v-chip
                v-for="t in item.tags"
                :key="t"
                size="small"
                class="mr-1"
              >
                {{ t }}
              </v-chip>
            </div>
          </div>
        </div>
      </template>

      <template #[`item.lists`]="{ item }">
        <div class="audience-cell">
          <span v-if="item.includeTags?.length" class="audience-tag" :title="item.includeTags.join(', ')">
            <v-icon icon="mdi-tag-outline" size="14" />
            <span class="text-truncate">{{ item.includeTags[0] }}</span>
            <small v-if="item.includeTags.length > 1">+{{ item.includeTags.length - 1 }}</small>
          </span>
          <router-link v-if="item.lists?.length === 1" class="text-truncate" :title="item.lists[0].name"
            :to="{ name: 'subscribers_list', params: { listID: item.lists[0].id } }">{{ item.lists[0].name }}</router-link>
          <v-menu v-else-if="item.lists?.length" max-height="320" location="bottom start">
            <template #activator="{ props }">
              <button v-bind="props" type="button" class="text-primary text-caption">
                {{ item.lists.length }} lists <v-icon icon="mdi-chevron-down" size="15" />
              </button>
            </template>
            <v-list density="compact" min-width="190">
              <v-list-item v-for="list in item.lists" :key="list.id" :title="list.name"
                :to="{ name: 'subscribers_list', params: { listID: list.id } }" />
            </v-list>
          </v-menu>
          <span v-if="item.excludeTags?.length" class="text-caption text-truncate" :title="item.excludeTags.join(', ')">
            Excludes {{ item.excludeTags.join(', ') }}
          </span>
        </div>
      </template>

      <template #[`item.created_at`]="{ item }">
        <details class="campaign-time-details">
          <summary class="text-caption">{{ $utils.niceDate(item.createdAt) }}</summary>
        <div class="fields timestamps">
          <div>
            <div class="text-caption font-weight-bold">{{ $t('globals.fields.createdAt') }}</div>
            <div class="text-caption">{{ formatListTimestamp(item.createdAt) }}</div>
          </div>
          <div v-if="getCampaignStats(item).startedAt">
            <div class="text-caption font-weight-bold">{{ $t('campaigns.startedAt') }}</div>
            <div class="text-caption">{{ formatListTimestamp(getCampaignStats(item).startedAt) }}</div>
          </div>
          <div v-if="isDone(item)">
            <div class="text-caption font-weight-bold">{{ $t('campaigns.ended') }}</div>
            <div class="text-caption">{{ formatListTimestamp(getCampaignStats(item).updatedAt) }}</div>
          </div>
          <div v-if="getCampaignStats(item).startedAt && getCampaignStats(item).updatedAt" class="text-capitalize">
            <v-icon size="small">mdi-alarm</v-icon>
            <span class="text-caption">{{ $utils.duration(getCampaignStats(item).startedAt, getCampaignStats(item).updatedAt) }}</span>
          </div>
        </div>
        </details>
      </template>

      <template #[`item.stats`]="{ item }">
        <div v-if="['draft', 'scheduled'].includes(item.status) && !item.startedAt" class="text-body-2">
          <span v-if="item.nonOpenerSource && !item.toSend">Audience checked at delivery</span>
          <span v-else>{{ $utils.formatNumber(item.toSend || 0) }} estimated {{ item.toSend === 1 ? 'recipient' : 'recipients' }}</span>
        </div>
        <details v-else class="campaign-metric-details">
          <summary class="campaign-metric-summary">
            <span>{{ $t('campaigns.sent') }} <strong>{{ $utils.formatNumber(getCampaignStats(item).sent) }}</strong></span>
            <span>{{ $t('campaigns.clicks') }} <strong>{{ $utils.formatNumber(item.clicks) }}</strong></span>
            <span>{{ $t('analytics.uniqueConfirmedViews') }} <strong>{{ $utils.formatNumber(item.views) }}</strong> · {{ formatConfirmedRate(item.views, getCampaignStats(item).sent || 0) }}%</span>
          </summary>
        <div class="fields stats campaign-stats mt-3">
          <div>
            <div class="text-caption font-weight-bold">{{ $t('analytics.uniqueConfirmedViews') }}</div>
            <div class="text-caption">
              {{ $utils.formatNumber(item.views) }}
              <span class="text-medium-emphasis">
                ({{ formatConfirmedRate(item.views, getCampaignStats(item).sent || 0) }}%)
              </span>
            </div>
            <div class="text-caption text-medium-emphasis">
              raw {{ $utils.formatNumber(item.rawViews || 0) }} / suspected {{ $utils.formatNumber(item.suspectedViews || 0) }}
            </div>
          </div>
          <div>
            <div class="text-caption font-weight-bold">{{ $t('campaigns.clicks') }}</div>
            <div class="text-caption">{{ $utils.formatNumber(item.clicks) }}</div>
          </div>
          <div>
            <div class="text-caption font-weight-bold">{{ $t('campaigns.sent') }}</div>
            <div class="text-caption">
              {{ $utils.formatNumber(getCampaignStats(item).sent) }} /
              {{ $utils.formatNumber(getCampaignStats(item).toSend) }}
            </div>
          </div>
          <div>
            <div class="text-caption font-weight-bold">{{ $t('globals.terms.bounces') }}</div>
            <div class="text-caption">
              <router-link :to="{ name: 'bounces', query: { campaign_id: item.id } }">
                {{ $utils.formatNumber(item.bounces) }}
              </router-link>
            </div>
          </div>
          <div v-if="getCampaignStats(item).rate">
            <div class="text-caption font-weight-bold">
              <v-icon size="small">mdi-speedometer</v-icon>
            </div>
            <div class="text-caption send-rate">
              <v-tooltip
                :text="`${getCampaignStats(item).netRate} / ${$t('campaigns.rateMinuteShort')} @ ${$utils.duration(getCampaignStats(item).startedAt, getCampaignStats(item).updatedAt)}`"
              >
                <template #activator="{ props }">
                  <span v-bind="props">
                    {{ getCampaignStats(item).rate.toFixed(0) }} / {{ $t('campaigns.rateMinuteShort') }}
                  </span>
                </template>
              </v-tooltip>
            </div>
          </div>
          <div v-if="isRunning(item.id)">
            <div class="text-caption font-weight-bold">
              {{ $t('campaigns.progress') }}
              <v-progress-circular indeterminate size="16" width="2" class="ml-1" />
            </div>
            <v-progress-linear
              :model-value="campaignProgressPercent(getCampaignStats(item))"
              class="mt-1"
            />
          </div>
        </div>
        </details>
      </template>

      <template #[`item.actions`]="{ item }">
        <div class="d-flex align-center justify-end ga-1">
          <v-btn v-if="item.status === 'finished' && $can('campaigns:get_analytics')" variant="tonal" size="small" color="primary"
            :to="{ name: 'campaignAnalytics', query: { id: item.id } }">View report</v-btn>
          <v-btn v-else-if="(item.status === 'running' || isSendingInBatches(item)) && $can('campaigns:manage', 'campaigns:manage_all')" variant="tonal" size="small"
            @click="$utils.confirm(null, () => changeCampaignStatus(item, 'paused'))">{{ $t('campaigns.pause') }}</v-btn>
          <v-btn v-else variant="tonal" size="small" color="primary"
            :to="{ name: 'campaign', params: { id: item.id }, hash: item.reviewState || ['scheduled', 'paused'].includes(item.status) ? '#review' : '' }">
            {{ primaryLabel(item) }}
          </v-btn>
        <row-actions :label="item.name">
          <template v-if="$can('campaigns:manage', 'campaigns:manage_all')">
            <v-list-item v-if="canStart(item) || canSchedule(item)"
              :title="canSchedule(item) ? 'Review & schedule' : 'Review & send'"
              :prepend-icon="canSchedule(item) ? 'mdi-clock-start' : 'mdi-rocket-launch-outline'"
              :to="{ name: 'campaign', params: { id: item.id }, hash: '#review' }"
              :data-cy="canSchedule(item) ? 'btn-schedule' : 'btn-start'"
            />

            <v-tooltip v-if="canPause(item)" :text="$t('campaigns.pause')" location="top">
              <template #activator="{ props }">
                <v-list-item
                  :aria-label="$t('campaigns.pause')" :title="$t('campaigns.pause')"
                  v-bind="props"
                  prepend-icon="mdi-pause-circle-outline"
                  @click="$utils.confirm(null, () => changeCampaignStatus(item, 'paused'))"
                  data-cy="btn-pause"
                />
              </template>
            </v-tooltip>

            <v-tooltip v-if="canResume(item)" :text="$t('campaigns.send')" location="top">
              <template #activator="{ props }">
                <v-list-item
                  :aria-label="$t('campaigns.send')" :title="$t('campaigns.send')"
                  v-bind="props"
                  prepend-icon="mdi-rocket-launch-outline"
                  @click="$utils.confirm(deliveryPrompt(item), () => changeCampaignStatus(item, 'running'))"
                  data-cy="btn-resume"
                />
              </template>
            </v-tooltip>

            <v-tooltip v-if="canCancel(item)" :text="$t('globals.buttons.cancel')" location="top">
              <template #activator="{ props }">
                <v-list-item
                  :aria-label="$t('globals.buttons.cancel')" :title="$t('globals.buttons.cancel')"
                  v-bind="props"
                  prepend-icon="mdi-cancel"
                  @click="$utils.confirm(null, () => changeCampaignStatus(item, 'cancelled'))"
                  data-cy="btn-cancel"
                />
              </template>
            </v-tooltip>
          </template>

          <v-tooltip :text="$t('campaigns.preview')" location="top">
            <template #activator="{ props }">
              <v-list-item
                :aria-label="$t('campaigns.preview')" :title="$t('campaigns.preview')"
                v-bind="props"
                prepend-icon="mdi-file-find-outline"
                @click="previewCampaign(item)"
                data-cy="btn-preview"
              />
            </template>
          </v-tooltip>

          <v-list-item
            v-if="item.status === 'finished' && item.type === 'regular' && item.messenger === 'email'
              && serverConfig.privacy?.individual_tracking && !serverConfig.privacy?.disable_tracking
              && $can('campaigns:manage', 'campaigns:manage_all')"
            prepend-icon="mdi-email-edit-outline"
            title="Resend to non-openers"
            subtitle="Create a draft for review"
            @click="cloneCampaign('Resend – ' + item.name, item, true)"
          />
          <v-tooltip v-if="$can('campaigns:manage', 'campaigns:manage_all')" :text="$t('globals.buttons.clone')" location="top">
            <template #activator="{ props }">
              <v-list-item
                :aria-label="$t('globals.buttons.clone')" :title="$t('globals.buttons.clone')"
                v-bind="props"
                prepend-icon="mdi-file-multiple-outline"
                @click="$utils.prompt($t('globals.buttons.clone'), { placeholder: $t('globals.fields.name'), value: $t('campaigns.copyOf', { name: item.name }) }, (name) => cloneCampaign(name, item))"
                data-cy="btn-clone"
              />
            </template>
          </v-tooltip>

          <router-link v-if="$can('campaigns:get_analytics')" :to="{ name: 'campaignAnalytics', query: { id: item.id } }">
            <v-tooltip :text="$t('globals.terms.analytics')" location="top">
              <template #activator="{ props }">
                <v-list-item :aria-label="$t('globals.terms.analytics')" :title="$t('globals.terms.analytics')" v-bind="props" prepend-icon="mdi-chart-bar" />
              </template>
            </v-tooltip>
          </router-link>

          <v-tooltip v-if="$can('campaigns:manage', 'campaigns:manage_all')" :text="$t('globals.buttons.delete')" location="top">
            <template #activator="{ props }">
              <v-list-item
                :aria-label="$t('globals.buttons.delete')" :title="$t('globals.buttons.delete')"
                v-bind="props"
                prepend-icon="mdi-trash-can-outline"
                @click="$utils.confirm($t('campaigns.confirmDelete', { name: item.name }), () => deleteCampaign(item))"
                class="text-error"
                data-cy="btn-delete"
              />
            </template>
          </v-tooltip>
        </row-actions>
        </div>
      </template>

      <template #no-data>
        <empty-placeholder
          v-if="!loading.campaigns"
          icon="mdi-rocket-launch-outline"
          :label="$t('globals.messages.emptyState')"
          :action-label="$can('campaigns:manage', 'campaigns:manage_all') ? $t('campaigns.newCampaign') : ''"
          :action-to="$can('campaigns:manage', 'campaigns:manage_all') ? { name: 'campaign', params: { id: 'new' } } : null"
        />
      </template>
    </admin-data-table>

    <campaign-preview
      v-if="previewItem"
      type="campaign"
      :id="previewItem.id"
      :title="previewItem.name"
      :body="previewItem.body"
      :content-type="previewItem.contentType"
      :template-id="previewItem.templateId"
      is-post
      @close="closePreview"
    />
    <v-dialog :model-value="!!organizing" max-width="520" :persistent="busyLibrary" @update:model-value="organizing = null">
      <v-card v-if="organizing" :title="organizing.name">
        <v-card-text>
          <v-combobox v-model="folder" label="My folder" :items="folders" clearable maxlength="80"
            hint="Choose a folder or type a new name. Clear to remove." persistent-hint variant="outlined" />
          <v-textarea v-model="note" label="Internal notes" class="mt-5" variant="outlined" maxlength="4000"
            hint="Shared with campaign managers. Never included in messages." persistent-hint />
        </v-card-text>
        <v-card-actions>
          <v-btn :disabled="busyLibrary" @click="organizing = null">Cancel</v-btn>
          <v-btn color="primary" :loading="busyLibrary" @click="saveOrganization(organizing.id, {
            folder: folder || '', ...(note !== previous ? { note, previous } : {}),
          })">Save</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </section>
</template>

<script>
import EntityAvatar from '../components/EntityAvatar.vue';
import { tableQuery, useRouteQuery } from '../composables/useRouteQuery.mjs';
import dayjs from 'dayjs';
import { mapState } from 'vuex';
import { pb } from '../api';
import CampaignPreview from '../components/CampaignPreview.vue';
import CopyText from '../components/CopyText.vue';
import EmptyPlaceholder from '../components/EmptyPlaceholder.vue';
import PageHeader from '../components/PageHeader.vue';
import QueryBar from '../components/QueryBar.vue';
import BulkActionBar from '../components/BulkActionBar.vue';
import RowActions from '../components/RowActions.vue';
import AdminDataTable from '../components/AdminDataTable.vue';
import { events } from '../utils/events';
import { isSendingInBatches, sendProgress } from '../utils/campaignBatching.mjs';
import { messengersInGroup, pluginChannels, SMS_GROUP } from '../utils/channels';

export default {
  setup() {
    return {
      routeQuery: useRouteQuery({
        ...tableQuery(['created_at', 'name', 'status', 'updated_at', 'subject'], 'desc'),
        query: '', tags: [], folder: '', favorites: ['', 'true'], status: ['', 'draft', 'scheduled', 'running', 'paused', 'finished', 'cancelled'],
      }),
    };
  },

  campaignStatsTopic: 'events/campaign-stats',

  components: {
    EntityAvatar,
    CampaignPreview,
    EmptyPlaceholder,
    CopyText,
    PageHeader,
    QueryBar,
    BulkActionBar,
    AdminDataTable,
    RowActions,
  },

  data() {
    return {
      inboxUnread: 0, inboxTimer: null,
      previewItem: null,
      queryParams: this.routeQuery.read(),
      campaignTagOptions: [],
      campaignStatsData: {},
      campaignStatsRefreshTimer: null,
      organized: {}, busyLibrary: false, organizing: null, note: '', previous: '', folder: '',
      bulk: { checked: [], all: false },
    };
  },

  methods: {
    isSendingInBatches,
    sendProgress,

    async refreshInbox() {
      if (document.hidden) return;
      try {
        this.inboxUnread = (await this.$api.campaignInbox(true)).unread;
      } catch {
        this.inboxUnread = 0;
      }
    },
    async loadLibrary() {
      const { items } = await this.$api.getCampaignLibrary();
      this.organized = Object.fromEntries(items.map(item => [item.id, item]));
    },
    async openOrganization(item) {
      this.busyLibrary = true;
      try {
        const { note } = await this.$api.getCampaignOrganization(item.id);
        this.previous = note;
        this.note = note;
        this.folder = this.organized[item.id]?.folder || '';
        this.organizing = item;
      } finally {
        this.busyLibrary = false;
      }
    },
    async saveOrganization(id, edit) {
      this.busyLibrary = true;
      try {
        await this.$api.organizeCampaign(id, edit);
        this.organizing = null;
        await this.loadLibrary();
        if (this.queryParams.folder || this.queryParams.favorites) this.onSearchSubmit();
      } finally {
        this.busyLibrary = false;
      }
    },
    filterStatus(status) {
      this.queryParams.status = status === 'all' ? '' : status;
      this.onSearchSubmit();
    },

    primaryLabel(item) {
      if (!this.$can('campaigns:manage', 'campaigns:manage_all')) return 'View';
      if (item.subjectTest?.awaiting && item.status === 'paused' && this.$can('campaigns:send')) return 'Choose winner';
      if (item.subjectTest || item.reviewState) return 'Review';
      if (item.status === 'draft') return 'Continue editing';
      if (item.status === 'scheduled' && this.$can('campaigns:send')) return 'Edit schedule';
      if (item.status === 'paused') return 'Review';
      return 'View';
    },

    deliveryPrompt(item) {
      const action = 'Resume sending this campaign?';
      if (item.resendDays) {
        const count = 1 + (item.deliveryRules?.steps?.length || 0);
        const target = item.deliveryRules?.mode === 'opened_no_click' ? 'readers who opened without clicking' : 'non-openers';
        return `${action} Up to ${count} follow-up${count === 1 ? '' : 's'} will go to ${target}.`;
      }
      if (item.nonOpenerSource) return `${action} The saved campaign activity filter will apply.`;
      return action;
    },

    restoreQuery(state) {
      this.queryParams = state;
      this.bulk.checked = [];
      this.bulk.all = false;
    },

    normalizeTagsArray(values = []) {
      const seen = new Set();
      return (Array.isArray(values) ? values : [])
        .map((tag) => String(tag || '').trim())
        .filter((tag) => {
          const key = tag.toLowerCase();
          if (!key || seen.has(key)) {
            return false;
          }
          seen.add(key);
          return true;
        });
    },

    loadCampaignTagsCatalog() {
      this.$api.getCampaignTagsCatalog().then((tags) => {
        this.campaignTagOptions = this.normalizeTagsArray(tags);
      });
    },

    formatListTimestamp(value) {
      if (!value) {
        return '';
      }

      return dayjs(value).format('MM-DD-YY hh:mm A');
    },

    // Campaign statuses.
    canStart(c) {
      return this.$can('campaigns:send') && c.status === 'draft' && !c.sendAt;
    },
    canSchedule(c) {
      return this.$can('campaigns:send') && c.status === 'draft' && c.sendAt;
    },
    canPause(c) {
      return c.status === 'running' || isSendingInBatches(c) || (c.status === 'scheduled' && !!c.subjectTest);
    },
    canCancel(c) {
      return c.status === 'running' || c.status === 'paused' || isSendingInBatches(c);
    },
    canResume(c) {
      return this.$can('campaigns:send') && c.status === 'paused' && !c.subjectTest?.awaiting;
    },
    isSheduled(c) {
      return c.status === 'scheduled' || c.sendAt !== null;
    },
    isDone(c) {
      return c.status === 'finished' || c.status === 'cancelled';
    },

    isRunning(id) {
      if (id in this.campaignStatsData) {
        return true;
      }
      return false;
    },

    formatConfirmedRate(confirmedViews, sent) {
      const confirmed = Number(confirmedViews) || 0;
      const sentCount = Number(sent) || 0;
      if (sentCount <= 0) {
        return '0.0';
      }
      return ((confirmed / sentCount) * 100).toFixed(1);
    },

    highlightedRow(data) {
      if (data.status === 'running') {
        return ['running'];
      }
      return '';
    },

    onPageChange(p) {
      this.queryParams.page = p;
      this.getCampaigns();
    },

    onSearchSubmit() {
      this.bulk = { checked: [], all: false };
      this.queryParams.page = 1;
      this.getCampaigns();
    },

    onTagFilterChange(values) {
      this.queryParams.tags = this.normalizeTagsArray(values);
      this.queryParams.page = 1;
      this.getCampaigns();
    },

    onSort(field, direction) {
      this.queryParams.orderBy = field;
      this.queryParams.order = direction;
      this.getCampaigns();
    },

    onTableOptionsChange(options) {
      const [sort] = options.sortBy || [];
      const nextPage = options.page || 1;
      const nextOrderBy = sort?.key || this.queryParams.orderBy;
      const nextOrder = sort?.order || this.queryParams.order;

      if (
        nextPage === this.queryParams.page
        && nextOrderBy === this.queryParams.orderBy
        && nextOrder === this.queryParams.order
      ) {
        return;
      }

      this.queryParams.page = nextPage;
      this.queryParams.orderBy = nextOrderBy;
      this.queryParams.order = nextOrder;
      this.getCampaigns();
    },

    updateCheckedCampaigns(rows) {
      this.bulk.checked = rows;
      this.onTableCheck();
    },

    // Campaign actions.
    async previewCampaign(c) {
      const data = await this.$api.getCampaign(c.id);
      this.previewItem = {
        id: data.id,
        name: data.name,
        body: data.body,
        contentType: data.contentType,
        templateId: data.templateId,
      };
    },

    closePreview() {
      this.previewItem = null;
    },

    getCampaigns() {
      const tags = this.normalizeTagsArray(this.queryParams.tags);
      this.queryParams.tags = tags;
      this.routeQuery.save(this.queryParams);
      this.$api.getCampaigns({
        page: this.queryParams.page,
        per_page: this.queryParams.perPage,
        query: this.queryParams.query.replace(/[^\p{L}\p{N}\s]/gu, ' '),
        folder: this.queryParams.folder || undefined,
        favorites: this.queryParams.favorites || undefined,
        tag: tags,
        status: this.queryParams.status || undefined,
        order_by: this.queryParams.orderBy,
        order: this.queryParams.order,
        no_body: true,
      });
    },

    // Stats returns the campaign object with stats (sent, toSend etc.)
    // if there's live stats available for running campaigns. Otherwise,
    // it returns the incoming campaign object that has the static stats
    // values.
    getCampaignStats(c) {
      if (c.id in this.campaignStatsData) {
        return this.campaignStatsData[c.id];
      }
      return c;
    },

    campaignProgressPercent(stats) {
      const sent = Number(stats?.sent) || 0;
      const toSend = Number(stats?.toSend) || 0;
      if (toSend <= 0) {
        return 0;
      }
      return Math.min(100, (sent / toSend) * 100);
    },

    refreshCampaignStats() {
      this.$api.getCampaignStats().then((data) => {
        if (data.length === 0) {
          if (Object.keys(this.campaignStatsData).length > 0) {
            this.getCampaigns();
            this.campaignStatsData = {};
          }
          return;
        }

        this.campaignStatsData = data.reduce((obj, cur) => ({ ...obj, [cur.id]: cur }), {});
      });
    },

    queueCampaignStatsRefresh() {
      window.clearTimeout(this.campaignStatsRefreshTimer);
      this.campaignStatsRefreshTimer = window.setTimeout(() => {
        this.campaignStatsRefreshTimer = null;
        this.refreshCampaignStats();
      }, 150);
    },

    async subscribeCampaignStats() {
      try {
        await pb.realtime.subscribe(this.$options.campaignStatsTopic, () => {
          this.queueCampaignStatsRefresh();
        });
      } catch (err) {
        const msg = err?.response?.message || err?.message || 'Campaign realtime connection failed';
        this.$utils.toast(msg, 'is-danger', 5000, false);
      }
    },

    unsubscribeCampaignStats() {
      window.clearTimeout(this.campaignStatsRefreshTimer);
      this.campaignStatsRefreshTimer = null;
      pb.realtime.unsubscribe(this.$options.campaignStatsTopic);
    },

    changeCampaignStatus(c, status) {
      this.$api.changeCampaignStatus(c.id, status).then(() => {
        this.$utils.toast(this.$t('campaigns.statusChanged', { name: c.name, status }));
        this.getCampaigns();
        this.refreshCampaignStats();
      });
    },

    async cloneCampaign(name, c, resend = false) {
      // Fetch the body and attribs (preheader, batching, user attribs) from the
      // server. Raw keys, since attribs are sent back to the API as-is.
      const src = await this.$api.getCampaignRaw(c.id);
      const attribs = { ...(src.attribs || {}) };
      delete attribs.drip_automation;

      const data = {
        name,
        activity_rules: resend ? {} : (src.activity_rules || {}),
        delivery_rules: { gap: src.delivery_rules?.gap || 0 },
        engagement: resend ? '' : (src.engagement || ''),
        non_opener_source: resend ? c.id : (src.non_opener_source || ''),
        subject: c.subject,
        list_record_ids: c.lists
          .map((l) => l.id)
          .filter((id) => typeof id === 'string' && id.length > 0),
        type: c.type,
        from_email: c.fromEmail,
        content_type: c.contentType,
        messenger: c.messenger,
        tags: c.tags,
        include_tags: c.includeTags || [],
        exclude_tags: c.excludeTags || [],
        template_id: c.templateId,
        body: src.body,
        body_source: src.body_source ?? null,
        attribs,
        altbody: src.altbody,
        headers: c.headers,
        // A clone is a new draft: never carry over the original's schedule.
        send_later: false,
        send_at: null,
        archive: !resend && c.archive,
        archive_template_id: c.archiveTemplateId,
        archive_meta: c.archiveMeta,
        media_record_ids: c.media.map((m) => m.id).filter(Boolean),
      };

      if (data.archive) {
        data.archive_slug = `${name.toLowerCase().replace(/[^a-z0-9]/g, '-')}-${Date.now().toString().slice(-4)}`;
      }

      this.$api.createCampaign(data).then((d) => {
        this.$router.push({ name: 'campaign', params: { id: d.id } });
      });
    },

    deleteCampaign(c) {
      this.$api.deleteCampaign(c.id).then(() => {
        this.getCampaigns();
        this.$utils.toast(this.$t('globals.messages.deleted', { name: c.name }));
      });
    },

    // Mark all campaigns in the query as selected.
    onSelectAll() {
      this.bulk.all = true;
    },

    onTableCheck() {
      // Disable bulk.all selection if there are no rows checked in the table.
      if (this.bulk.checked.length !== this.campaigns.total) {
        this.bulk.all = false;
      }
    },

    deleteCampaigns() {
      const name = this.$tc('globals.terms.campaign', this.numSelectedCampaigns);

      const fn = () => {
        const params = {};
        if (!this.bulk.all && this.bulk.checked.length > 0) {
          // If 'all' is not selected, delete campaigns by record IDs.
          params.record_id = this.bulk.checked
            .map((c) => c.id)
            .filter((id) => typeof id === 'string' && id.length > 0);
        } else {
          // 'All' is selected, delete by query.
          params.query = this.queryParams.query.replace(/[^\p{L}\p{N}\s]/gu, ' ');
          params.all = this.bulk.all;
        }

        this.$api.deleteCampaigns(params)
          .then(() => {
            this.getCampaigns();
            this.$utils.toast(this.$tc(
              'globals.messages.deletedCount',
              this.numSelectedCampaigns,
              { num: this.numSelectedCampaigns, name },
            ));
          });
      };

      this.$utils.confirm(this.$tc(
        'globals.messages.confirmDelete',
        this.numSelectedCampaigns,
        { num: this.numSelectedCampaigns, name: name.toLowerCase() },
      ), fn);
    },
  },

  computed: {
    canOrganize() {
      return this.$can('campaigns:manage', 'campaigns:manage_all');
    },
    folders() {
      return [...new Set(Object.values(this.organized).map(item => item.folder).filter(Boolean))].sort();
    },
    ...mapState(['campaigns', 'loading', 'serverConfig']),

    pluginChannelList() {
      return pluginChannels(this.serverConfig?.channels);
    },

    hasQuoMessenger() {
      return messengersInGroup(
        this.serverConfig?.channels,
        this.serverConfig?.messengers,
        SMS_GROUP,
      ).length > 0;
    },

    tableHeaders() {
      return [
        { title: this.$t('globals.fields.status'), key: 'status', sortable: true, width: '108px' },
        { title: this.$t('globals.fields.name'), key: 'name', sortable: true },
        { title: 'Audience', key: 'lists', sortable: false, width: '128px' },
        { title: 'Created', key: 'created_at', sortable: true, width: '110px' },
        { title: this.$t('campaigns.stats'), key: 'stats', sortable: false, width: '185px' },
        {
          title: '',
          key: 'actions',
          width: '155px',
          sortable: false,
          align: 'end',
        },
      ];
    },

    tableSortBy() {
      return [{
        key: this.queryParams.orderBy,
        order: this.queryParams.order,
      }];
    },

    campaignPageCount() {
      if (!this.campaigns.perPage || !this.campaigns.total) {
        return 1;
      }
      return Math.max(1, Math.ceil(this.campaigns.total / this.campaigns.perPage));
    },

    numSelectedCampaigns() {
      return this.bulk.all ? this.campaigns.total : this.bulk.checked.length;
    },
  },

  created() {
    this.routeQuery.onChange((state) => {
      this.restoreQuery(state);
      this.getCampaigns();
    });
    events.$on('page.refresh', this.getCampaigns);
  },

  mounted() {
    if (this.canOrganize) {
      this.loadLibrary();
      this.refreshInbox();
      this.inboxTimer = setInterval(this.refreshInbox, 60000);
      document.addEventListener('visibilitychange', this.refreshInbox);
    }
    this.loadCampaignTagsCatalog();
    this.getCampaigns();
    this.refreshCampaignStats();
    this.subscribeCampaignStats();
  },

  beforeUnmount() {
    clearInterval(this.inboxTimer);
    document.removeEventListener('visibilitychange', this.refreshInbox);
    events.$off('page.refresh', this.getCampaigns);
    this.unsubscribeCampaignStats();
  },
};
</script>

<style scoped>
.audience-cell { display: grid; justify-items: start; gap: 5px; width: 100px; }
.audience-cell > * { max-width: 100%; }
.audience-tag { display: flex; align-items: center; gap: 4px; padding: 3px 7px; border-radius: 6px; font-size: 12px;
  color: rgb(var(--v-theme-primary)); background: rgba(var(--v-theme-primary), .09); }

.campaigns {
  --campaigns-border: rgba(var(--v-border-color), var(--v-border-opacity));
  --campaigns-border-strong: rgba(var(--v-border-color), calc(var(--v-border-opacity) * 2));
  --campaigns-surface-soft: rgb(var(--v-theme-surface-light));
}

.campaign-metric-summary::after { content: '⌄'; position: absolute; inset-inline-end: 0; top: 0; }
.campaign-metric-summary { position: relative; padding-inline-end: 12px; display: grid; grid-template-columns: 1fr 1fr; gap: 6px 12px; font-size: 0.8125rem; cursor: pointer; }
.campaign-metric-summary span:last-child { grid-column: 1 / -1; }
.campaign-time-details summary { cursor: pointer; }

.campaign-stats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px 16px;
  min-width: 0;
}

.timestamps {
  display: grid;
  gap: 8px;
  min-width: 0;
}

.header-actions {
  align-items: center;
  display: flex;
  justify-content: flex-end;
}

.query-form {
  align-items: center;
  display: flex;
  gap: 12px;
}

.query-input {
  flex: 1;
}

.query-tags {
  max-width: 320px;
  min-width: 0;
}

.query-input :deep(.v-field) {
  border-radius: 12px;
}

.query-submit {
  border-radius: 12px;
  min-height: 44px;
  min-width: 44px;
}

.bulk-actions-card {
  background: rgb(var(--v-theme-surface-light));
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 14px;
}

.bulk-actions-content {
  align-items: center;
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

:deep(.campaigns-table) {
  background: rgb(var(--v-theme-surface));
  border: 1px solid var(--campaigns-border);
  border-radius: 16px;
  overflow: hidden;
}

:deep(.campaigns-table thead th) {
  background: var(--campaigns-surface-soft);
  border-bottom: 1px solid var(--campaigns-border-strong) !important;
  color: rgba(var(--v-theme-on-surface), var(--v-high-emphasis-opacity));
  font-weight: 600;
}

:deep(.campaigns-table tbody tr:hover) {
  background: rgb(var(--v-theme-surface-light));
}

:deep(.campaigns-table .v-data-table__tr--selected) {
  background: rgba(var(--v-theme-primary), 0.08);
}

:deep(.campaigns-table td ul) {
  margin: 0;
  padding-left: 1rem;
}

.batch-progress {
  max-width: 10rem;
}

.table-pagination {
  align-items: center;
  display: flex;
  justify-content: flex-end;
  margin-bottom: 12px;
  margin-top: 14px;
}

@media (max-width: 960px) {
  .page-header {
    align-items: flex-start;
    flex-direction: column;
  }

  .header-actions {
    justify-content: flex-start;
  }

  .query-form {
    align-items: stretch;
    flex-direction: column;
  }

  .query-submit {
    width: 100%;
  }

  .table-pagination {
    justify-content: center;
  }
}
</style>

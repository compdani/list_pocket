<template>
  <section class="inbox">
    <header class="page-header">
      <div class="header-content">
        <h1 class="text-h5">
          {{ $t('menu.inbox') }}
          <span v-if="total > 0">({{ total }})</span>
        </h1>
      </div>
    </header>

    <!-- Filters -->
    <v-card class="mb-4" elevation="0" variant="outlined">
      <v-card-text>
        <v-row dense>
          <v-col cols="12" md="4">
            <v-text-field
              v-model="filters.search"
              label="Search (from / subject)"
              prepend-inner-icon="mdi-magnify"
              density="compact"
              clearable
              hide-details
              @update:model-value="onSearchChange"
            />
          </v-col>
          <v-col cols="12" md="3">
            <v-select
              v-model="filters.spam_status"
              :items="spamStatusOptions"
              label="Status"
              density="compact"
              clearable
              hide-details
              @update:model-value="onFilterChange"
            />
          </v-col>
          <v-col cols="12" md="2" class="d-flex align-center">
            <v-btn
              variant="outlined"
              density="compact"
              prepend-icon="mdi-shield-check-outline"
              @click="showSpamRules = true"
            >
              Spam Rules
            </v-btn>
          </v-col>
        </v-row>
      </v-card-text>
    </v-card>

    <!-- Table -->
    <v-data-table-server
      :hide-default-header="$vuetify.display.xs && !emails.length"
      :headers="tableHeaders"
      :items="emails"
      :items-length="total"
      :loading="loading"
      :page="page"
      :sort-by="sortBy"
      :items-per-page="perPage"
      class="admin-data-table inbox-table"
      :class="{ 'has-emails': emails.length }"
      item-value="id"
      hide-default-footer
      @update:options="onTableOptionsChange"
      @click:row="(_, { item }) => openEmail(item)"
    >
      <template v-if="!emails.length" #loading>
        <v-skeleton-loader type="table-row@8" />
      </template>
      <template #item.fromAddress="{ item }"><span class="email-address" :title="item.fromAddress">{{ item.fromAddress }}</span></template>
      <template #item.subject="{ item }">{{ decodeEmailSubject(item.subject) }}</template>
      <template #item.spamStatus="{ item }">
        <v-chip
          v-if="item.spamStatus"
          :color="spamChipColor(item.spamStatus)"
          size="small"
          label
        >
          {{ item.spamStatus }}
        </v-chip>
        <span v-else class="text-medium-emphasis text-caption">clean</span>
      </template>

      <template #item.hasAttachments="{ item }">
        <v-icon v-if="item.hasAttachments" size="small" color="primary">mdi-paperclip</v-icon>
      </template>

      <template #item.receivedAt="{ item }">
        {{ $utils.niceDate(item.receivedAt, true) }}
      </template>

      <template #item.subscriberName="{ item }">
        <router-link
          v-if="item.subscriberId"
          :to="{ name: 'subscriber', params: { id: item.subscriberId } }"
          @click.stop
        >
          {{ item.subscriberName || item.subscriberEmail || item.subscriberId }}
        </router-link>
        <span v-else class="text-medium-emphasis">—</span>
      </template>

      <template #item.actions="{ item }">
        <v-menu>
          <template #activator="{ props }">
            <v-btn :aria-label="$t('globals.buttons.more')" v-bind="props" icon="mdi-dots-vertical" variant="text" size="small" @click.stop />
          </template>
          <v-list density="compact">
            <v-list-item
              prepend-icon="mdi-shield-alert-outline"
              title="Mark as Suspected Spam"
              @click="markSpam(item, 'suspected')"
            />
            <v-list-item
              prepend-icon="mdi-shield-off-outline"
              title="Mark as Spam"
              @click="markSpam(item, 'spam')"
            />
            <v-list-item
              prepend-icon="mdi-shield-remove-outline"
              title="Mark as Confirmed Spam"
              @click="markSpam(item, 'confirmed_spam')"
            />
            <v-divider />
            <v-list-item
              prepend-icon="mdi-shield-check-outline"
              title="Clear Spam Status"
              @click="markSpam(item, '')"
            />
          </v-list>
        </v-menu>
      </template>

      <template #bottom>
        <div class="table-footer d-flex align-center justify-space-between pa-2">
          <span class="text-caption text-medium-emphasis">
            Showing {{ emails.length }} of {{ total }}
          </span>
          <v-pagination
            v-if="total > perPage"
            v-model="page"
            :length="Math.ceil(total / perPage)"
            density="compact"
            @update:model-value="fetchEmails"
          />
        </div>
      </template>
    </v-data-table-server>

    <!-- Email Detail Dialog -->
    <v-dialog v-model="detailDialog" max-width="900" scrollable>
      <v-card v-if="selectedEmail">
        <v-card-title class="d-flex align-center justify-space-between">
          <span class="text-truncate mr-2">{{ decodeEmailSubject(selectedEmail.subject) || '(no subject)' }}</span>
          <v-btn :aria-label="$t('globals.buttons.close')" icon="mdi-close" variant="text" @click="detailDialog = false" />
        </v-card-title>
        <v-card-subtitle>
          <div><strong>From:</strong> {{ selectedEmail.fromAddress }}</div>
          <div><strong>To:</strong> {{ selectedEmail.toAddress || '—' }}</div>
          <div v-if="selectedEmail.cc"><strong>CC:</strong> {{ selectedEmail.cc }}</div>
          <div v-if="selectedEmail.replyTo"><strong>Reply-To:</strong> {{ selectedEmail.replyTo }}</div>
          <div><strong>Received:</strong> {{ $utils.niceDate(selectedEmail.receivedAt, true) }}</div>
          <div v-if="selectedEmail.spamStatus">
            <strong>Spam Status:</strong>
            <v-chip :color="spamChipColor(selectedEmail.spamStatus)" size="x-small" class="ml-1" label>
              {{ selectedEmail.spamStatus }}
            </v-chip>
          </div>
        </v-card-subtitle>
        <v-divider />
        <v-card-text>
          <!-- HTML body -->
          <email-body-frame
            v-if="selectedEmail.bodyHtml"
            :html="selectedEmail.bodyHtml"
            :title="selectedEmail.subject || 'Email'"
          />
          <!-- Plain text fallback -->
          <pre v-else-if="selectedEmail.bodyText" class="email-body-text">{{ selectedEmail.bodyText }}</pre>
          <p v-else class="text-medium-emphasis">(no body)</p>
        </v-card-text>
        <v-divider />
        <v-card-actions>
          <v-btn
            variant="text"
            prepend-icon="mdi-shield-alert-outline"
            @click="markSpam(selectedEmail, 'suspected'); detailDialog = false"
          >
            Suspected Spam
          </v-btn>
          <v-btn
            variant="text"
            color="error"
            prepend-icon="mdi-shield-off-outline"
            @click="markSpam(selectedEmail, 'spam'); detailDialog = false"
          >
            Mark Spam
          </v-btn>
          <v-spacer />
          <v-btn variant="text" @click="detailDialog = false">Close</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- Spam Rules Dialog -->
    <v-dialog v-model="showSpamRules" max-width="700" scrollable>
      <v-card>
        <v-card-title>
          Spam Rules
          <v-btn :aria-label="$t('globals.buttons.close')" icon="mdi-close" variant="text" style="float:right" @click="showSpamRules = false" />
        </v-card-title>
        <v-card-text>
          <v-data-table
            :headers="spamRuleHeaders"
            class="spam-rules-table"
            :items="spamRules"
            :items-per-page="-1"
            :loading="loadingRules"
            density="compact"
            hide-default-footer
          >
            <template #item.spamLevel="{ item }">{{ String(item.spamLevel || '').replace(/_/g, ' ') }}</template>
            <template #item.isActive="{ item }">
              <v-icon :color="item.isActive ? 'success' : 'error'" size="small">
                {{ item.isActive ? 'mdi-check-circle' : 'mdi-close-circle' }}
              </v-icon>
            </template>
            <template #item.actions="{ item }">
              <v-btn
                :aria-label="$t('globals.buttons.delete')"
                icon="mdi-trash-can-outline"
                variant="text"
                size="small"
                color="error"
                @click="deleteSpamRule(item)"
              />
            </template>
          </v-data-table>
          <p v-if="!loadingRules && spamRules.length === 0" class="text-medium-emphasis text-center mt-4">
            No spam rules learned yet. Mark emails as spam to train the filter.
          </p>
        </v-card-text>
      </v-card>
    </v-dialog>
  </section>
</template>

<script setup>
import { decodeEmailSubject } from '../utils/emailSubject.mjs';
import {
  ref, reactive, onBeforeUnmount, onMounted, watch,
} from 'vue';
import {
  getInboundEmailInbox,
  getInboundEmailByID,
  updateInboundEmailSpamStatus,
  getInboundSpamRules,
  deleteInboundSpamRule,
} from '../api/index.js';
import EmailBodyFrame from '../components/EmailBodyFrame.vue';
import { useRouteQuery, tableQuery } from '../composables/useRouteQuery.mjs';
import { debounce } from '../utils/visiblePoll.mjs';

const emails = ref([]);
const total = ref(0);
const loading = ref(false);
const routeQuery = useRouteQuery({
  ...tableQuery(['receivedAt', 'fromAddress', 'subject', 'subscriberName', 'spamStatus'], 'desc', 50),
  search: '', spam_status: ['', 'all', 'spam', 'suspected', 'confirmed_spam'],
});
const initial = routeQuery.read();
const page = ref(initial.page);
const perPage = ref(initial.perPage);
const sortBy = ref([{ key: initial.orderBy, order: initial.order }]);

const detailDialog = ref(false);
const selectedEmail = ref(null);
const showSpamRules = ref(false);
const spamRules = ref([]);
const loadingRules = ref(false);

const filters = reactive({
  search: initial.search,
  spam_status: initial.spam_status,
});

const spamStatusOptions = [
  { title: 'Clean (no spam)', value: '' },
  { title: 'All emails', value: 'all' },
  { title: 'Suspected Spam', value: 'suspected' },
  { title: 'Spam', value: 'spam' },
  { title: 'Confirmed Spam', value: 'confirmed_spam' },
];

const tableHeaders = [
  { title: 'From', key: 'fromAddress', sortable: true, width: '220px' },
  { title: 'Subject', key: 'subject', sortable: true, width: '300px' },
  { title: 'Subscriber', key: 'subscriberName', sortable: true },
  { title: 'Received', key: 'receivedAt', sortable: true },
  { title: 'Status', key: 'spamStatus', sortable: true },
  { title: '', key: 'hasAttachments', sortable: false, width: '40px' },
  { title: '', key: 'actions', sortable: false, width: '48px' },
];

const spamRuleHeaders = [
  { title: 'Type', key: 'type', width: '96px' },
  { title: 'Value', key: 'value' },
  { title: 'Level', key: 'spamLevel', width: '115px' },
  { title: 'Hits', key: 'hitCount', width: '48px' },
  { title: 'Active', key: 'isActive', width: '64px' },
  { title: '', key: 'actions', sortable: false, width: '48px' },
];

// The table's options event, the pager and mount can all ask for the same
// page at once; identical requests share one fetch, and only the newest
// request's response is applied.
let inflightKey = '';
let inflight = null;
let fetchSeq = 0;

async function fetchEmails({ force = false } = {}) {
  const params = {
    limit: perPage.value,
    offset: (page.value - 1) * perPage.value,
    order_by: sortBy.value[0].key.replace(/[A-Z]/g, (c) => '_' + c.toLowerCase()),
    sort: sortBy.value[0].order,
  };
  if (filters.search) params.search = filters.search;
  if (filters.spam_status !== '') params.spam_status = filters.spam_status;

  routeQuery.save({ ...filters, page: page.value, perPage: perPage.value, orderBy: sortBy.value[0].key, order: params.sort });
  const key = JSON.stringify(params);
  if (!force && inflight && key === inflightKey) return inflight;

  fetchSeq += 1;
  const seq = fetchSeq;
  loading.value = true;
  inflightKey = key;
  inflight = (async () => {
    try {
      const resp = await getInboundEmailInbox(params);
      if (seq !== fetchSeq) return;
      emails.value = resp.results || [];
      total.value = resp.total || 0;
    } finally {
      if (seq === fetchSeq) {
        loading.value = false;
        inflight = null;
        inflightKey = '';
      }
    }
  })();
  return inflight;
}

async function openEmail(item) {
  const resp = await getInboundEmailByID(item.id);
  selectedEmail.value = resp || item;
  detailDialog.value = true;
}

async function markSpam(item, status) {
  await updateInboundEmailSpamStatus(item.id, status);
  await fetchEmails({ force: true });
}

async function fetchSpamRules() {
  loadingRules.value = true;
  try {
    const resp = await getInboundSpamRules({ limit: 200 });
    spamRules.value = resp.results || [];
  } finally {
    loadingRules.value = false;
  }
}

async function deleteSpamRule(rule) {
  await deleteInboundSpamRule(rule.id);
  await fetchSpamRules();
}

function onFilterChange() {
  searchChanged.cancel();
  page.value = 1;
  fetchEmails();
}

// Typing in the search box waits for a pause before querying.
const searchChanged = debounce(() => {
  page.value = 1;
  fetchEmails();
}, 300);

function onSearchChange(value) {
  // Clearing the box is a deliberate action; apply it straight away.
  if (!value) {
    onFilterChange();
    return;
  }
  searchChanged();
}

routeQuery.onChange((state) => {
  searchChanged.cancel();
  page.value = state.page;
  perPage.value = state.perPage;
  filters.search = state.search;
  filters.spam_status = state.spam_status;
  sortBy.value = [{ key: state.orderBy, order: state.order }];
  fetchEmails();
});

function onTableOptionsChange({ page: p, sortBy: sort }) {
  if (sort?.length) sortBy.value = sort;
  if (p) page.value = p;
  fetchEmails();
}

function spamChipColor(status) {
  switch (status) {
    case 'confirmed_spam': return 'error';
    case 'spam': return 'warning';
    case 'suspected': return 'info';
    default: return 'default';
  }
}

watch(showSpamRules, (val) => {
  if (val) fetchSpamRules();
});

onMounted(() => fetchEmails());
onBeforeUnmount(() => searchChanged.cancel());
</script>

<style scoped>
.email-body-text {
  white-space: pre-wrap;
  font-size: 0.9rem;
  font-family: inherit;
}
.inbox-table {
  cursor: pointer;
}

:deep(.inbox-table table) { table-layout: fixed; }
@media (min-width: 601px) {
  :deep(.inbox-table.has-emails table) { min-width: 900px; }
}
:deep(.inbox-table td) { overflow-wrap: anywhere; }
.email-address { display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
:deep(.spam-rules-table table) { width: 100%; table-layout: fixed; }
:deep(.spam-rules-table td) { overflow-wrap: anywhere; }
</style>

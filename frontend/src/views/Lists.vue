<template>
  <section class="lists">
    <page-header :title="$t('globals.terms.lists')" :count="lists.total">
      <template #title>
        {{ $t('globals.terms.lists') }}
        <span v-if="queryParams.status === 'archived'" class="text-medium-emphasis"> / {{ queryParams.status }}</span>
      </template>
      <template #subtitle>
        <router-link v-if="queryParams.status !== 'archived'" :to="{ name: 'lists', query: { status: 'archived' } }">
          {{ $t('globals.buttons.view') }} {{ $t('lists.archived').toLowerCase() }} &rarr;
        </router-link>
        <router-link v-else :to="{ name: 'lists' }">
          {{ $t('globals.buttons.view') }} {{ $t('menu.allLists').toLowerCase() }} &rarr;
        </router-link>
      </template>
      <template #actions>
        <v-btn
          v-if="$can('lists:manage_all')"
          type="button"
          color="primary"
          variant="flat"
          class="text-none"
          @click.stop.prevent="showNewForm"
          prepend-icon="mdi-plus"
          data-cy="btn-new"
        >
          {{ $t('lists.newList') }}
        </v-btn>
      </template>
    </page-header>

    <query-bar
      v-model="queryParams.query"
      :placeholder="$t('globals.fields.name')"
      :search-label="$t('globals.buttons.search')"
      input-cy="query"
      submit-cy="btn-query"
      @submit="onSearchSubmit"
    />

    <div v-if="queryParams.type || queryParams.optin || queryParams.tags.length" class="d-flex flex-wrap ga-2 mb-3">
      <v-chip v-if="queryParams.type" closable @click:close="queryParams.type = ''; onSearchSubmit()">{{ $t(`lists.types.${queryParams.type}`) }}</v-chip>
      <v-chip v-if="queryParams.optin" closable @click:close="queryParams.optin = ''; onSearchSubmit()">{{ $t(`lists.optins.${queryParams.optin}`) }}</v-chip>
      <v-chip v-for="tag in queryParams.tags" :key="tag" closable @click:close="queryParams.tags.splice(queryParams.tags.indexOf(tag), 1); onSearchSubmit()">{{ tag }}</v-chip>
    </div>
    <bulk-action-bar
      :selected-count="bulk.checked.length"
      :total="lists.total"
      :show-select-all="!bulk.all && !queryParams.type && !queryParams.optin && !queryParams.tags.length && lists.total > lists.perPage"
      select-all-cy="select-all-lists"
      @select-all="onSelectAll"
    >
      <v-btn
        variant="text"
        size="small"
        prepend-icon="mdi-trash-can-outline"
        data-cy="btn-delete-lists"
        @click="deleteLists"
      >
        {{ $t('globals.buttons.delete') }}
      </v-btn>
    </bulk-action-bar>

    <admin-data-table
        :headers="tableHeaders"
        :items="listRows"
        :items-length="lists.total || 0"
        :loading="loading.listsFull"
        :page="queryParams.page"
        :items-per-page="queryParams.perPage"
        :sort-by="tableSortBy"
        :model-value="bulk.checked"
        :empty-icon="'mdi-format-list-bulleted-square'"
        :empty-label="$t('globals.messages.emptyState')"
        :empty-action-label="$can('lists:manage_all') ? $t('lists.newList') : ''"
        class="admin-data-table lists-table"
        item-value="id"
        return-object
        show-select
        select-strategy="page"
        @update:model-value="updateCheckedLists"
        @update:options="onTableOptionsChange"
        @update:page="onPageChange"
      >
        <template #[`item.name`]="{ item }">
          <div class="d-flex align-start ga-2">
            <entity-avatar :record-id="item.id" :name="item.name" :status="item.status" />
            <div class="flex-grow-1" style="min-width: 0">
              <router-link :to="{ name: 'list', params: { id: item.id } }">{{ item.name }}</router-link>
              <div class="tag-list">
                <v-chip v-for="t in item.tags" :key="t" class="list-tag-chip" :to="{ name: 'lists', query: { tags: t, status: queryParams.status } }" size="small" variant="tonal">{{ t }}</v-chip>
              </div>
            </div>
          </div>
        </template>

        <template #[`item.type`]="{ item }">
          <div class="tags">
            <v-chip :class="['list-type-chip', item.type]" size="small" variant="tonal" :data-cy="`type-${item.type}`">{{ $t(`lists.types.${item.type}`) }}</v-chip>
            <v-chip :class="['list-optin-chip', item.optin]" size="small" variant="tonal" :data-cy="`optin-${item.optin}`">
              <v-icon :icon="item.optin === 'double' ? 'mdi-account-check-outline' : 'mdi-account-off-outline'" size="16" />
              {{ $t(`lists.optins.${item.optin}`) }}
            </v-chip>
          </div>
        </template>

        <template #[`item.subscriber_count`]="{ item }">
          <template v-if="$can('subscribers:get_all', 'subscribers:get')">
            <router-link :to="`/subscribers/lists/${item.id}`">
              {{ $utils.formatNumber(item.subscriberCount) }}
              <span class="text-caption view">{{ $t('globals.buttons.view') }}</span>
            </router-link>
          </template>
          <template v-else>
            {{ $utils.formatNumber(item.subscriberCount) }}
          </template>
        </template>

        <template #[`item.subscriber_statuses`]="{ item }">
          <div class="fields stats">
            <p v-for="(count, status) in filterStatuses(item)" :key="status">
              <span class="stat-label">{{ $tc(`subscribers.status.${status}`, count) }}</span>
              <router-link :to="`/subscribers/lists/${item.id}?subscription_status=${status}`" :class="status">
                {{ $utils.formatNumber(count) }}
              </router-link>
            </p>
          </div>
        </template>

        <template #[`item.created_at`]="{ item }">
          {{ $utils.niceDate(item.createdAt) || '—' }}
        </template>

        <template #[`item.updated_at`]="{ item }">
          {{ $utils.niceDate(item.updatedAt) || '—' }}
        </template>

        <template #[`item.actions`]="{ item }">
          <row-actions
            v-if="$can('campaigns:manage', 'campaigns:manage_all', 'subscribers:import', 'lists:manage', 'lists:manage_all') || $canList(item.id, 'list:manage')"
            :label="item.name"
          >
            <v-list-item v-if="$can('lists:manage', 'lists:manage_all') || $canList(item.id, 'list:manage')"
              prepend-icon="mdi-pencil-outline" :title="$t('globals.buttons.edit')" data-cy="btn-edit" @click="showEditForm(item)" />
            <template v-if="$can('campaigns:manage', 'campaigns:manage_all')">
              <v-list-item :to="`/campaigns/new?list_record_id=${item.id}`" prepend-icon="mdi-rocket-launch-outline"
                :title="$t('campaigns.newCampaign')" data-cy="btn-campaign" />
              <v-list-item v-if="item.optin === 'double'" prepend-icon="mdi-account-check-outline"
                :title="$t('lists.sendOptinCampaign')" data-cy="btn-send-optin-campaign"
                @click="$utils.confirm(null, () => createOptinCampaign(item))" />
            </template>
            <v-list-item v-if="$can('subscribers:import')" :to="{ name: 'import', query: { list_record_id: item.id } }"
              prepend-icon="mdi-file-upload-outline" :title="$t('globals.terms.import')" data-cy="btn-import" />
            <v-list-item v-if="$can('lists:manage', 'lists:manage_all') || $canList(item.id, 'list:manage')"
              prepend-icon="mdi-trash-can-outline" :title="$t('globals.buttons.delete')" class="text-error"
              data-cy="btn-delete" @click="deleteList(item)" />
          </row-actions>
        </template>

        <template #no-data>
          <empty-placeholder
            v-if="!loading.listsFull"
            icon="mdi-format-list-bulleted-square"
            :label="$t('globals.messages.emptyState')"
            :action-label="$can('lists:manage_all') ? $t('lists.newList') : ''"
            @action="showNewForm"
          />
        </template>
      </admin-data-table>

    <v-dialog
      v-model="isFormVisible"
      max-width="680"
      scrollable
    >
      <list-form
        v-if="isFormVisible"
        :data="listFormData"
        :is-editing="isEditing"
        @finished="formFinished"
        @close="isFormVisible = false"
      />
    </v-dialog>
  </section>
</template>

<script>
import EntityAvatar from '../components/EntityAvatar.vue';
import { tableQuery, useRouteQuery } from '../composables/useRouteQuery.mjs';
import { mapState } from 'vuex';
import EmptyPlaceholder from '../components/EmptyPlaceholder.vue';
import PageHeader from '../components/PageHeader.vue';
import QueryBar from '../components/QueryBar.vue';
import BulkActionBar from '../components/BulkActionBar.vue';
import RowActions from '../components/RowActions.vue';
import AdminDataTable from '../components/AdminDataTable.vue';
import ListForm from './ListForm.vue';
import { events } from '../utils/events';

export default {
  setup() {
    return {
      routeQuery: useRouteQuery({
        ...tableQuery(['created_at', 'name', 'type', 'status', 'updated_at', 'subscriber_count']),
        query: '', tags: [], type: ['', 'public', 'private'], optin: ['', 'single', 'double'], status: ['active', 'archived', 'all'],
      }),
    };
  },

  components: {
    EntityAvatar,
    ListForm,
    EmptyPlaceholder,
    PageHeader,
    QueryBar,
    BulkActionBar,
    AdminDataTable,
    RowActions,
  },

  data() {
    return {
      // Current list item being edited.
      curItem: null,
      isEditing: false,
      isFormVisible: false,
      lists: [],
      queryParams: this.routeQuery.read(),
      bulk: { checked: [], all: false },
    };
  },

  methods: {
    restoreQuery(state) {
      this.queryParams = state;
      this.bulk.checked = [];
      this.bulk.all = false;
    },

    onPageChange(p) {
      this.queryParams.page = p;
      this.getLists();
    },

    onSearchSubmit() {
      this.queryParams.page = 1;
      this.getLists();
    },

    onSort(field, direction) {
      this.queryParams.orderBy = field;
      this.queryParams.order = direction;
      this.getLists();
    },

    nextSortDirection(field) {
      return this.queryParams.orderBy === field && this.queryParams.order === 'asc' ? 'desc' : 'asc';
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
      this.getLists();
    },

    updateCheckedLists(rows) {
      this.bulk.checked = rows;
      this.onTableCheck();
    },

    // Show the edit list form.
    showEditForm(list) {
      this.curItem = list;
      this.isFormVisible = true;
      this.isEditing = true;
    },

    // Show the new list form.
    showNewForm() {
      this.curItem = {};
      this.isFormVisible = true;
      this.isEditing = false;
    },

    formFinished() {
      this.getLists(true);
    },

    filterStatuses(list) {
      const statuses = { confirmed: 0 };
      if (list.optin === 'double') statuses.unconfirmed = 0;
      return { ...statuses, unsubscribed: 0, ...list.subscriberStatuses };
    },

    // refreshMinimal also reloads the store's minimal lists (dropdowns on other
    // pages). Only mutations change them, so paging/sorting/search skip it.
    getLists(refreshMinimal = false) {
      this.routeQuery.save(this.queryParams);
      this.$api.queryLists({
        page: this.queryParams.page,
        per_page: this.queryParams.perPage,
        query: this.queryParams.query.replace(/[^\p{L}\p{N}\s]/gu, ' '),
        order_by: this.queryParams.orderBy,
        order: this.queryParams.order,
        status: this.queryParams.status === 'all' ? '' : this.queryParams.status,
        type: this.queryParams.type,
        optin: this.queryParams.optin,
        tag: this.queryParams.tags,
      }).then((resp) => {
        this.lists = resp;
      });

      if (refreshMinimal === true) {
        this.$api.getLists({ minimal: true, per_page: 'all', status: 'active' });
      }
    },

    refreshAll() {
      this.getLists(true);
    },

    deleteList(list) {
      this.$utils.confirm(
        this.$t('lists.confirmDelete'),
        () => {
          this.$api.deleteList(list.id).then(() => {
            this.getLists(true);

            this.$utils.toast(this.$t('globals.messages.deleted', { name: list.name }));
          });
        },
      );
    },

    // Mark all lists in the query as selected.
    onSelectAll() {
      this.bulk.all = true;
    },

    onTableCheck() {
      // Disable bulk.all selection if there are no rows checked in the table.
      if (this.bulk.checked.length !== this.lists.total) {
        this.bulk.all = false;
      }
    },

    isListChecked(id) {
      return this.bulk.checked.some((item) => item.id === id);
    },

    toggleListSelection(list, checked) {
      if (checked) {
        if (!this.isListChecked(list.id)) {
          this.bulk.checked = [...this.bulk.checked, list];
        }
      } else {
        this.bulk.checked = this.bulk.checked.filter((item) => item.id !== list.id);
      }
      this.onTableCheck();
    },

    toggleCurrentPageLists(checked) {
      if (checked) {
        const checkedMap = new Map(this.bulk.checked.map((item) => [item.id, item]));
        this.listRows.forEach((row) => {
          checkedMap.set(row.id, row);
        });
        this.bulk.checked = [...checkedMap.values()];
      } else {
        const currentIDs = new Set(this.listRows.map((row) => row.id));
        this.bulk.checked = this.bulk.checked.filter((item) => !currentIDs.has(item.id));
      }
      this.onTableCheck();
    },

    deleteLists() {
      const name = this.$tc('globals.terms.list', this.numSelectedCampaigns);

      const fn = () => {
        const params = {};
        if (!this.bulk.all && this.bulk.checked.length > 0) {
          // If 'all' is not selected, delete lists by IDs.
          params.record_id = this.bulk.checked
            .map((l) => l.id)
            .filter((id) => typeof id === 'string' && id.length > 0);
        } else {
          // 'All' is selected, delete by query.
          params.query = this.queryParams.query.replace(/[^\p{L}\p{N}\s]/gu, ' ');
          params.all = this.bulk.all;
        }

        this.$api.deleteLists(params)
          .then(() => {
            this.getLists(true);
            this.$utils.toast(this.$tc(
              'globals.messages.deletedCount',
              this.numSelectedLists,
              { num: this.numSelectedLists, name },
            ));
          });
      };

      this.$utils.confirm(this.$tc(
        'globals.messages.confirmDelete',
        this.numSelectedLists,
        { num: this.numSelectedLists, name: name.toLowerCase() },
      ), fn);
    },

    createOptinCampaign(list) {
      const data = {
        name: this.$t('lists.optinTo', { name: list.name }),
        subject: this.$t('lists.confirmSub', { name: list.name }),
        list_record_ids: [list.id],
        from_email: this.settings['app.from_email'],
        content_type: 'richtext',
        messenger: 'email',
        type: 'optin',
      };

      this.$api.createCampaign(data).then((d) => {
        this.$router.push({ name: 'campaign', hash: '#content', params: { id: d.id } });
      });
      return false;
    },
  },

  computed: {
    ...mapState(['loading', 'settings']),

    listRows() {
      return this.lists.results ?? [];
    },

    tableHeaders() {
      return [
        { title: this.$t('globals.fields.name'), key: 'name', sortable: true },
        { title: this.$t('globals.fields.type'), key: 'type', sortable: true },
        { title: this.$t('globals.terms.subscribers'), key: 'subscriber_count', sortable: true },
        { title: this.$tc('globals.terms.subscriptions', 2), key: 'subscriber_statuses', sortable: false },
        { title: this.$t('globals.fields.createdAt'), key: 'created_at', sortable: true, width: '14%' },
        { title: this.$t('globals.fields.updatedAt'), key: 'updated_at', sortable: true, width: '14%' },
        {
          title: '',
          key: 'actions',
          width: '52px',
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

    listPageCount() {
      if (!this.lists.perPage || !this.lists.total) {
        return 1;
      }
      return Math.max(1, Math.ceil(this.lists.total / this.lists.perPage));
    },

    numSelectedLists() {
      return this.bulk.all ? this.lists.total : this.bulk.checked.length;
    },

    listFormData() {
      const item = this.curItem && typeof this.curItem === 'object' ? this.curItem : {};
      const normalized = { ...item };
      normalized.tags = Array.isArray(item.tags) ? item.tags : [];
      return normalized;
    },
  },

  created() {
    this.routeQuery.onChange((state) => {
      this.restoreQuery(state);
      this.getLists();
    });
    events.$on('page.refresh', this.refreshAll);
  },

  beforeUnmount() {
    events.$off('page.refresh', this.refreshAll);
  },

  mounted() {
    this.getLists();
  },
};
</script>

<style scoped>
.lists {
  --lists-border: rgba(var(--v-border-color), var(--v-border-opacity));
  --lists-border-strong: rgba(var(--v-border-color), calc(var(--v-border-opacity) * 2));
  --lists-surface-soft: rgb(var(--v-theme-surface-light));
}

.stats p {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  margin: 0;
  line-height: 1.5;
}

.tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.query-form {
  align-items: center;
  display: flex;
  gap: 12px;
}

.query-input {
  flex: 1;
}

.query-input :deep(.v-field) {
  border-radius: 12px;
}

.query-submit {
  border-radius: 12px;
  min-height: 44px;
  min-width: 44px;
}

.actions {
  align-items: center;
  display: inline-flex;
  gap: 10px;
}

:deep(.lists-table) {
  background: rgb(var(--v-theme-surface));
  border: 1px solid var(--lists-border);
  border-radius: 16px;
  overflow: hidden;
}

:deep(.lists-table thead th) {
  background: var(--lists-surface-soft);
  border-bottom: 1px solid var(--lists-border-strong) !important;
  color: rgba(var(--v-theme-on-surface), var(--v-high-emphasis-opacity));
  font-weight: 600;
}

:deep(.lists-table tbody tr:hover) {
  background: rgb(var(--v-theme-surface-light));
}

:deep(.lists-table .v-data-table__tr--selected) {
  background: rgba(var(--v-theme-primary), 0.08);
}

.sort-button {
  background: none;
  border: 0;
  cursor: pointer;
  font: inherit;
  padding: 0;
}

.table-wrap {
  overflow-x: auto;
}

.admin-dialog-frame {
  background: transparent;
  box-shadow: none;
  overflow: visible;
}

.admin-overlay {
  padding: 16px;
  z-index: 2400;
}

.table-pagination {
  align-items: center;
  display: flex;
  gap: 8px;
  justify-content: flex-end;
  margin-bottom: 16px;
}

.page-indicator {
  background: rgb(var(--v-theme-primary));
  border-radius: 6px;
  color: #fff;
  min-width: 40px;
  padding: 10px 12px;
  text-align: center;
}

.tag-list > a { max-width: 100%; }
.tag-list:empty { display: none; }
.tag-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}

.list-tag-chip {
  background: rgba(var(--v-theme-primary), 0.08);
  color: rgb(var(--v-theme-primary));
}

.list-type-chip.public {
  background: rgba(var(--v-theme-success), 0.12);
  color: rgb(var(--v-theme-success));
}

.list-type-chip.private {
  background: rgb(var(--v-theme-surface-light));
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
}

.list-optin-chip.single {
  background: rgb(var(--v-theme-surface-light));
  color: rgb(var(--v-theme-primary));
}

.list-optin-chip.double {
  background: rgba(var(--v-theme-warning), 0.12);
  color: rgb(var(--v-theme-warning));
}

.link-button,
.icon-button {
  background: none;
  border: 0;
  cursor: pointer;
  padding: 0;
}

.link-button {
  color: inherit;
  font: inherit;
}

@media (max-width: 960px) {
  .query-form {
    align-items: stretch;
    flex-direction: column;
  }

  .query-submit {
    width: 100%;
  }
}
</style>

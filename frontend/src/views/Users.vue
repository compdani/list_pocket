<template>
  <section class="users">
    <page-header :title="$t('globals.terms.users')" :count="users.length">
      <template #actions>
        <v-btn
          v-if="$can('users:manage')"
          color="primary"
          variant="flat"
          prepend-icon="mdi-plus"
          data-cy="btn-new"
          @click="showNewForm"
        >
          {{ $t('users.newUser') }}
        </v-btn>
      </template>
    </page-header>

    <query-bar
      v-model="local.query"
      :placeholder="$t('users.username')"
      :search-label="$t('globals.buttons.search')"
      @update:model-value="local.page = 1"
      @submit="getUsers"
    />

    <v-data-table
      v-if="ready"
      :page="local.page"
      :items-per-page="local.perPage"
      :items-per-page-options="[10, 20, 25, 50]"
      :sort-by="sortBy"
      @update:options="options"
      :headers="tableHeaders"
      :items="filteredUsers"
      :hide-default-footer="!filteredUsers.length"
      :loading="loading.users"
      class="admin-data-table users-table"
      item-value="id"
    >
      <template v-if="!filteredUsers.length" #loading>
        <v-skeleton-loader type="table-row@8" />
      </template>
      <template #[`item.username`]="{ item }">
        <div class="d-flex align-start ga-2">
          <entity-avatar :record-id="item.recordId || item.record_id || item.id" :name="item.name" :status="item.status" :fallback="item.username || item.email" />
          <div class="flex-grow-1" style="min-width: 0">
            <button
              type="button"
              class="link-button"
              @click="showEditForm(item)"
            >
              {{ item.username }}
            </button>
            <div class="user-meta mt-2">
              <v-chip v-if="item.status === 'disabled'" size="small" variant="tonal" color="warning">
                {{ $t(`users.status.${item.status}`) }}
              </v-chip>
              <v-chip v-if="item.type === 'api'" size="small" variant="tonal">
                <v-icon start size="small">mdi-code-tags</v-icon>
                {{ $t(`users.type.${item.type}`) }}
              </v-chip>
            </div>
            <div class="text-caption text-medium-emphasis mt-2">
              {{ item.name || '—' }}
            </div>
          </div>
        </div>
      </template>

      <template #[`item.role`]="{ item }">
        <div class="role-stack">
          <router-link :to="{ name: 'userRoles' }" class="role-link">
            <v-chip size="small" :color="item.userRole && item.userRole.id === 1 ? 'success' : 'primary'" variant="tonal">
              <v-icon start size="small">mdi-account-outline</v-icon>
              {{ item.userRole ? item.userRole.name : '—' }}
            </v-chip>
          </router-link>
          <router-link v-if="item.listRole" :to="{ name: 'listRoles' }" class="role-link">
            <v-chip size="small" variant="tonal">
              <v-icon start size="small">mdi-format-list-bulleted-square</v-icon>
              {{ item.listRole.name }}
            </v-chip>
          </router-link>
        </div>
      </template>

      <template #[`item.email`]="{ item }">
        <span>{{ item.email || '—' }}</span>
      </template>

      <template #[`item.createdAt`]="{ item }">
        {{ $utils.niceDate(item.createdAt) }}
      </template>

      <template #[`item.updatedAt`]="{ item }">
        {{ $utils.niceDate(item.updatedAt) }}
      </template>

      <template #[`item.loggedinAt`]="{ item }">
        {{ item.loggedinAt ? $utils.niceDate(item.loggedinAt, true) : '—' }}
      </template>

      <template #[`item.actions`]="{ item }">
        <div class="action-group">
          <v-tooltip :text="$t('globals.buttons.edit')" location="top">
            <template #activator="{ props }">
              <v-btn
                :aria-label="$t('globals.buttons.edit')"
                v-if="$can('users:manage')"
                v-bind="props"
                icon="mdi-pencil-outline"
                size="x-small"
                variant="text"
                data-cy="btn-edit"
                @click="showEditForm(item)"
              />
            </template>
          </v-tooltip>

          <v-tooltip :text="$t('globals.buttons.delete')" location="top">
            <template #activator="{ props }">
              <v-btn
                :aria-label="$t('globals.buttons.delete')"
                v-if="$can('users:manage')"
                v-bind="props"
                icon="mdi-trash-can-outline"
                size="x-small"
                variant="text"
                color="error"
                data-cy="btn-delete"
                @click="deleteUser(item)"
              />
            </template>
          </v-tooltip>
        </div>
      </template>

      <template #no-data>
        <empty-placeholder v-if="!loading.users" />
      </template>
    </v-data-table>

    <v-overlay
      :model-value="isFormVisible"
      class="admin-overlay align-center justify-center"
      scrim="rgba(15, 23, 42, 0.45)"
      @update:model-value="handleDialogModelUpdate"
    >
      <div class="admin-dialog-frame user-dialog-frame">
        <user-form
          v-if="isFormVisible"
          :data="curItem"
          :is-editing="isEditing"
          @finished="formFinished"
          @close="closeForm"
        />
      </div>
    </v-overlay>
  </section>
</template>

<script>
import QueryBar from '../components/QueryBar.vue';
import PageHeader from '../components/PageHeader.vue';
import EntityAvatar from '../components/EntityAvatar.vue';
import { useLocalTable } from '../composables/useRouteQuery.mjs';
import { mapState } from 'vuex';
import EmptyPlaceholder from '../components/EmptyPlaceholder.vue';
import UserForm from './UserForm.vue';

export default {
  setup() { return useLocalTable(['', 'username', 'email', 'createdAt', 'updatedAt', 'loggedinAt']); },
  components: {
    PageHeader,
    QueryBar,
    EntityAvatar,
    EmptyPlaceholder,
    UserForm,
  },

  data() {
    return {
      curItem: null,
      isEditing: false,
      isFormVisible: false,
      users: [],
      ready: false,
    };
  },

  computed: {
    ...mapState(['loading']),

    filteredUsers() {
      const q = this.local.query.trim().toLowerCase();
      if (!q) {
        return this.users;
      }

      return this.users.filter((item) => [item.username, item.name, item.email]
        .filter(Boolean)
        .some((value) => value.toLowerCase().includes(q)));
    },

    tableHeaders() {
      return [
        { title: this.$t('users.username'), key: 'username' },
        { title: this.$tc('users.role'), key: 'role', sortable: false },
        { title: this.$t('subscribers.email'), key: 'email' },
        { title: this.$t('globals.fields.createdAt'), key: 'createdAt' },
        { title: this.$t('globals.fields.updatedAt'), key: 'updatedAt' },
        { title: this.$t('users.lastLogin'), key: 'loggedinAt' },
        { title: '', key: 'actions', align: 'end', sortable: false, width: 100 },
      ];
    },
  },

  methods: {
    showEditForm(item) {
      this.curItem = item;
      this.isFormVisible = true;
      this.isEditing = true;
    },

    showNewForm() {
      this.curItem = {};
      this.isFormVisible = true;
      this.isEditing = false;
    },

    closeForm() {
      this.isFormVisible = false;
      this.curItem = null;
      this.isEditing = false;

      if (this.$route.params.id) {
        this.$router.push({ name: 'users' });
      }
    },

    handleDialogModelUpdate(value) {
      if (!value) {
        this.closeForm();
      }
    },

    formFinished() {
      this.getUsers();
    },

    getUsers() {
      this.$api.queryUsers().then((resp) => {
        this.users = resp;
        this.ready = true;
      });
    },

    deleteUser(item) {
      this.$utils.confirm(this.$t('globals.messages.confirm'), () => {
        this.$api.deleteUser(item.recordId || item.record_id || item.id).then(() => {
          this.getUsers();
          this.$utils.toast(this.$t('globals.messages.deleted', { name: item.name || item.username }));
        });
      });
    },
  },

  created() {
    this.$events.$on('page.refresh', this.getUsers);
  },

  beforeUnmount() {
    this.$events.$off('page.refresh', this.getUsers);
  },

  mounted() {
    if (this.$route.params.id) {
      this.$api.getUser(this.$route.params.id).then((data) => {
        this.showEditForm(data);
      });
    } else {
      this.getUsers();
    }
  },
};
</script>

<style scoped>
.users {
  --users-border: rgba(var(--v-border-color), var(--v-border-opacity));
  --users-border-strong: rgba(var(--v-border-color), calc(var(--v-border-opacity) * 2));
  --users-surface-soft: rgb(var(--v-theme-surface-light));
}

.users-table {
  border: 1px solid var(--users-border);
  border-radius: 16px;
  overflow: hidden;
}

.users-table :deep(thead th) {
  background: var(--users-surface-soft);
  border-bottom: 1px solid var(--users-border-strong) !important;
  font-weight: 600;
}

.users-table :deep(tbody td) {
  padding-top: 16px !important;
  padding-bottom: 16px !important;
  vertical-align: top;
}

.link-button {
  color: rgb(var(--v-theme-primary));
  cursor: pointer;
  font: inherit;
  font-weight: 700;
  text-align: left;
}

.role-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.role-link {
  text-decoration: none;
}

.action-group {
  display: flex;
  justify-content: flex-end;
}

.user-dialog-frame {
  max-width: min(860px, calc(100vw - 32px));
  width: 100%;
}
</style>

<template>
  <div class="admin-table-shell">
    <div class="table-wrap" :class="{ 'mobile-cards': smAndDown }">
      <v-data-table-server
        v-bind="attrs"
        :mobile="smAndDown"
        density="compact"
        :headers="headers"
        :items="items"
        :items-length="itemsLength"
        :loading="loading"
        :page="page"
        :items-per-page="itemsPerPage"
        hide-default-footer
      >
        <template v-for="(_, name) in slots" :key="name" #[name]="slotProps">
          <slot :name="name" v-bind="slotProps || {}" />
        </template>
        <!-- Placeholder rows on first load only; later reloads keep the
             current rows and show the progress bar instead. -->
        <template v-if="!slots.loading && !items.length" #loading>
          <v-skeleton-loader type="table-row@8" />
        </template>
        <template v-if="!slots['no-data']" #no-data>
          <empty-placeholder
            v-if="!loading"
            :icon="emptyIcon"
            :label="emptyLabel"
            :action-label="emptyActionLabel"
            :action-to="emptyActionTo"
          />
        </template>
      </v-data-table-server>
    </div>
    <div v-if="pageCount > 1" class="table-pagination">
      <v-pagination
        :length="pageCount"
        :model-value="page"
        rounded="circle"
        :total-visible="smAndDown ? 4 : 7"
        @update:model-value="$emit('update:page', $event)"
      />
    </div>
  </div>
</template>

<script setup>
import { computed, useAttrs, useSlots } from 'vue';
import { useDisplay } from 'vuetify';
import EmptyPlaceholder from './EmptyPlaceholder.vue';

defineOptions({ inheritAttrs: false });

const props = defineProps({
  headers: { type: Array, default: () => [] },
  items: { type: Array, default: () => [] },
  itemsLength: { type: Number, default: 0 },
  loading: { type: Boolean, default: false },
  page: { type: Number, default: 1 },
  itemsPerPage: { type: Number, default: 20 },
  emptyIcon: { type: String, default: '' },
  emptyLabel: { type: String, default: '' },
  emptyActionLabel: { type: String, default: '' },
  emptyActionTo: { type: [String, Object], default: null },
});

defineEmits(['update:page']);

const { smAndDown } = useDisplay();
const attrs = useAttrs();
const slots = useSlots();

const pageCount = computed(() => {
  if (!props.itemsPerPage || !props.itemsLength) {
    return 1;
  }
  return Math.max(1, Math.ceil(props.itemsLength / props.itemsPerPage));
});
</script>

<style scoped>
.table-wrap :deep(table) {
  table-layout: fixed;
  width: 100%;
}

.table-wrap :deep(.admin-data-table :is(th, td)) {
  padding: 12px 10px;
  vertical-align: middle;
  overflow-wrap: anywhere;
  white-space: normal;
}

.table-wrap :deep(.v-chip__content) {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Grid rows inside a table row group otherwise occupy one anonymous cell. */
.mobile-cards :deep(table),
.mobile-cards :deep(tbody) {
  display: block;
  width: 100%;
}

.mobile-cards :deep(thead),
.mobile-cards :deep(.v-data-table-rows-no-data),
.mobile-cards :deep(.v-data-table-rows-loading) {
  display: table;
  table-layout: fixed;
  width: 100%;
}

.table-wrap :deep(.v-data-table__tr--mobile) {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  margin: 10px;
  padding: 4px 8px 10px;
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 12px;
}

.table-wrap :deep(.v-data-table__tr--mobile > td) {
  grid-column: 1 / -1;
  grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
  gap: 10px;
  min-width: 0;
  height: auto;
  min-height: 32px;
  padding-block: 4px;
  border: none !important;
}

.table-wrap :deep(.v-data-table__tr--mobile > .v-data-table__td--select-row),
.table-wrap :deep(.v-data-table__tr--mobile > td:last-child) {
  grid-area: 1 / 1;
  display: flex;
  justify-content: flex-start;
  padding: 0;
}

.table-wrap :deep(.v-data-table__tr--mobile > td:last-child) {
  grid-column: 2;
}

@media (max-width: 360px) {
  .table-wrap :deep(.v-data-table__tr--mobile > td) {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }

  .table-wrap :deep(.v-data-table__td-title) {
    color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
    font-size: 0.75rem;
  }
}

.table-wrap :deep(.v-data-table__td-value) {
  min-width: 0;
  text-align: start;
}

.table-wrap {
  overflow-x: auto;
}

.table-pagination {
  align-items: center;
  display: flex;
  gap: 8px;
  justify-content: flex-end;
  margin: 16px 0;
}
</style>

<template>
  <form class="management-query mb-4" @submit.prevent="$emit('submit')">
    <div class="query-main-row">
      <v-text-field
        :model-value="modelValue"
        class="query-input"
        name="query"
        :placeholder="placeholder"
        :aria-label="placeholder"
        prepend-inner-icon="mdi-magnify"
        variant="outlined"
        density="compact"
        hide-details
        :disabled="disabled"
        :data-cy="inputCy"
        @update:model-value="$emit('update:modelValue', $event)"
      />
      <slot name="filters" />
      <v-btn
        type="submit"
        class="query-submit"
        color="primary"
        icon="mdi-magnify"
        variant="flat"
        :aria-label="searchLabel || placeholder"
        :disabled="disabled"
        :data-cy="submitCy"
      />
    </div>
    <slot />
  </form>
</template>

<script setup>
defineProps({
  modelValue: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  searchLabel: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  inputCy: { type: String, default: 'query' },
  submitCy: { type: String, default: 'btn-query' },
});

defineEmits(['update:modelValue', 'submit']);
</script>

<style scoped>
.query-main-row {
  align-items: center;
  display: flex;
  gap: 12px;
}

.query-input {
  flex: 1;
  min-width: 0;
}

.query-input :deep(.v-field) {
  border-radius: 12px;
}

:deep(.query-tags) {
  max-width: 320px;
  min-width: 220px;
}

.query-submit {
  flex-shrink: 0;
  border-radius: 12px;
  height: 40px;
  width: 40px;
}

@media (max-width: 960px) {
  .query-main-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 44px;
  }

  .query-submit {
    grid-area: 1 / 2;
    width: 44px;
  }

  .query-main-row > :not(.query-input, .query-submit) {
    grid-column: 1 / -1;
  }

  :deep(.query-tags) {
    min-width: 0;
    max-width: none;
    width: 100%;
  }
}
</style>

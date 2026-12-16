<template>
  <v-menu location="bottom end">
    <template #activator="{ props }">
      <v-btn
        v-bind="props"
        icon="mdi-dots-vertical"
        variant="text"
        size="small"
        data-cy="row-actions"
        :aria-label="[$t('globals.buttons.more'), label].filter(Boolean).join(' — ')"
      />
    </template>
    <v-list density="compact" min-width="210">
      <slot />
    </v-list>
  </v-menu>
</template>

<script setup>
defineProps({ label: { type: String, default: '' } });
</script>

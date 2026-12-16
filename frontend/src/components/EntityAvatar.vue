<template>
  <v-avatar :size="size" class="entity-avatar" aria-hidden="true"
    :class="{ muted }" :style="{ '--hue': hue, fontSize: Math.round(size * 0.38) + 'px' }">
    {{ letters }}
  </v-avatar>
</template>

<script setup>
import { computed } from 'vue';
import { avatarHue, initials } from '../utils/crm.mjs';

const props = defineProps({
  recordId: { type: [String, Number], required: true },
  status: { type: String, default: '' },
  name: { type: String, default: '' },
  fallback: { type: String, default: '' },
  size: { type: Number, default: 28 },
});

const letters = computed(() => initials(props.name, props.fallback));
const hue = computed(() => avatarHue(props.recordId));
const muted = computed(() => ['blocklisted', 'disabled', 'archived'].includes(props.status));
</script>

<style>
.entity-avatar {
  flex: none;
  font-weight: 600;
  background-color: hsl(var(--hue) 62% 92%);
  color: hsl(var(--hue) 68% 22%);
}
.entity-avatar.muted {
  background-color: #e6e8ec;
  color: #505763;
}
.v-theme--dark .entity-avatar {
  background-color: hsl(var(--hue) 38% 23%);
  color: hsl(var(--hue) 74% 86%);
}
.v-theme--dark .entity-avatar.muted {
  background-color: #353943;
  color: #c9ced6;
}
</style>

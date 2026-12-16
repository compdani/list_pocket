<template>
  <div class="settings-search" @keydown.esc.stop="open = false">
    <v-text-field
      :model-value="query"
      :autofocus="!!query && !route.hash"
      :label="$t('settings.search')"
      prepend-inner-icon="mdi-magnify"
      density="compact"
      variant="outlined"
      clearable
      hide-details
      autocomplete="off"
      role="combobox"
      aria-autocomplete="list"
      aria-controls="setting-matches"
      :aria-expanded="visible"
      :aria-activedescendant="visible && results.length ? 'setting-result-' + active : undefined"
      @update:model-value="update"
      @focus="open = true"
      @blur="open = false"
      @keydown.down.prevent="move(1)"
      @keydown.up.prevent="move(-1)"
      @keydown.enter.stop.prevent="choose(results[active])"
    />
    <div v-if="visible" id="setting-matches" class="results bg-surface elevation-6 rounded-lg" role="listbox">
      <div v-if="!results.length" class="pa-4 text-medium-emphasis" role="status">{{ $t('settings.noSearchResults') }}</div>
      <div
        v-for="(row, i) in results"
        :id="'setting-result-' + i"
        :key="row.id"
        role="option"
        :aria-selected="i === active"
        class="result"
        @mousedown.prevent
        @click="choose(row)"
      >
        <span class="text-caption text-medium-emphasis">{{ row.group }}</span>
        <strong>{{ row.label }}</strong>
        <span v-if="row.hint" class="hint text-caption">{{ row.hint }}</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { searchSettings } from './search.mjs';

const props = defineProps({ index: { type: Array, required: true } });
const emit = defineEmits(['select']);
const route = useRoute();
const router = useRouter();
const query = ref('');
const active = ref(0);
const open = ref(false);
const visible = computed(() => open.value && !!query.value.trim());
const results = computed(() => searchSettings(props.index, query.value));

watch(() => route.query.q, (q) => {
  query.value = typeof q === 'string' ? q : '';
  active.value = 0;
}, { immediate: true });

function update(value) {
  query.value = value || '';
  open.value = true;
  active.value = 0;
  router.replace({ query: { ...route.query, q: query.value || undefined }, hash: '' });
}

function move(delta) {
  const count = results.value.length;
  if (!count) return;
  open.value = true;
  active.value = (active.value + delta + count) % count;
  nextTick(() => document.getElementById('setting-result-' + active.value)?.scrollIntoView({ block: 'nearest' }));
}

function choose(row) {
  if (!row || !visible.value) return;
  open.value = false;
  emit('select', row, query.value);
}
</script>

<style scoped>
.settings-search { flex: 1; max-width: 480px; position: relative; min-width: 0; }
.results { position: absolute; inset-inline: 0; top: calc(100% + 6px); max-height: min(50dvh, 440px); overflow: auto; overscroll-behavior: contain; }
.result { padding: 8px 14px; display: grid; cursor: pointer; overflow-wrap: anywhere; }
.result:hover, .result[aria-selected=true] { background: rgba(var(--v-theme-primary), 0.10); }
.result[aria-selected=true] { box-shadow: inset 3px 0 rgb(var(--v-theme-primary)); }
.hint { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
@media (max-width: 768px) {
  .settings-search { order: 3; flex-basis: 100%; max-width: none; }
}
</style>

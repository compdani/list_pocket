<template>
  <div class="mb-4">
    <v-select v-if="rules.length > 1" :model-value="!!form.activityRules.any" :disabled="disabled"
      :items="[{ title: 'Match all conditions (AND)', value: false }, { title: 'Match any condition (OR)', value: true }]"
      label="Campaign activity" variant="outlined" density="comfortable" hide-details class="mb-3"
      data-cy="activity-match" @update:model-value="commit(rules, $event)" />
    <div v-for="(rule, i) in rows" :key="i" :class="{ 'rule-panel': rules.length > 1 }">
      <v-autocomplete :model-value="rule.source" :items="options" :disabled="disabled" item-value="id"
        :item-title="item => item.name || item.id" :clearable="rules.length < 2" no-filter hide-details
        :label="rules.length > 1 ? 'Campaign ' + (i + 1) : 'Filter by previous campaign (optional)'"
        placeholder="Search completed email campaigns" data-cy="activity-source" variant="outlined"
        @focus="search('')" @update:search="search" @update:model-value="setSource(i, $event)" />
      <template v-if="rule.source">
        <div class="rule-fields mt-3">
          <v-select :model-value="rule.activity" :items="activities" label="Recipient activity" data-cy="activity-condition"
            :disabled="disabled" variant="outlined" hide-details @update:model-value="patch(i, { activity: $event })" />
          <v-select :model-value="rule.days" :items="ranges" :disabled="disabled" variant="outlined" hide-details
            :label="['opened', 'clicked', 'opened_no_click'].includes(rule.activity) ? 'Activity date' : 'Send date'" data-cy="activity-days"
            @update:model-value="patch(i, { days: $event })" />
        </div>
        <v-btn v-if="rules.length > 1 && !disabled" variant="text" size="small" class="mt-2" @click="remove(i)">Remove condition</v-btn>
      </template>
    </div>
    <template v-if="rules.length">
      <v-btn v-if="!disabled" class="mt-2" variant="text" color="primary" prepend-icon="mdi-plus"
        data-cy="add-condition" @click="add">Add condition</v-btn>
      <p class="text-caption text-medium-emphasis mt-2">
        List and tag filters always apply. Each condition needs a retained send record.
        Opens exclude suspected privacy activity. “Did not open” excludes any open, click or follow-up outside the sequence.
      </p>
      <v-alert v-if="rules.some(r => !activities.some(a => a.value === r.activity))" type="warning" variant="tonal">
        Individual tracking is disabled. Choose Was sent or remove the condition.
      </v-alert>
    </template>
  </div>
</template>
<script>
import { conditions } from '../api/activityRules.mjs';

export default {
  props: { form: Object, activities: Array, disabled: Boolean, campaignId: String },
  emits: ['change', 'sources'],
  data: () => ({
    options: [], timer: null, seq: 0,
    ranges: [0, 1, 3, 7, 14, 30, 60, 90, 180, 365].map((value) => ({
      value, title: value ? (value === 1 ? 'Last 24 hours' : `Last ${value} days`) : 'All available history',
    })),
  }),
  computed: {
    rules() { return conditions(this.form); },
    rows() { return this.rules.length ? this.rules : [{ source: null }]; },
    selected() { return [...new Set(this.rules.map((r) => r.source))]; },
  },
  watch: {
    selected: {
      immediate: true,
      handler(ids) {
        ids.forEach(async (id) => {
          if (!id || this.options.some((c) => c.id === id)) return;
          try {
            const source = await this.$api.getCampaign(id, { no_body: true });
            if (this.selected.includes(id)) this.merge([source]);
          } catch { /* Keep the source ID so unavailable campaigns cannot widen the audience. */ }
        });
      },
    },
  },
  beforeUnmount() { clearTimeout(this.timer); this.seq += 1; },
  methods: {
    merge(items) {
      const selected = this.options.filter((item) => this.selected.includes(item.id));
      this.options = [...new Map([...selected, ...items].map((item) => [item.id, item])).values()];
      this.$emit('sources', this.options);
    },
    search(query) {
      clearTimeout(this.timer);
      const seq = ++this.seq;
      this.timer = setTimeout(async () => {
        const data = await this.$api.searchSourceCampaigns(query || '');
        if (seq !== this.seq) return;
        this.merge((data.results || []).filter((c) => c.type === 'regular' && c.messenger === 'email' && c.id !== this.campaignId));
      }, 250);
    },
    commit(rules, any = this.form.activityRules?.any) {
      const [first, ...extra] = rules;
      this.$emit('change', {
        nonOpenerSource: first?.source || '', engagement: first?.activity || '',
        activityRules: { days: first?.days || 0, any: !!any && !!extra.length, extra },
      });
    },
    patch(index, values) {
      this.commit(this.rules.map((rule, i) => (i === index ? { ...rule, ...values } : rule)));
    },
    setSource(index, source) {
      if (!source) { this.remove(index); return; }
      if (this.rules.length) this.patch(index, { source });
      else this.commit([{ source, activity: this.activities[0].value, days: 0 }]);
    },
    add() {
      this.commit([...this.rules, { ...this.rules[0] }]);
    },
    remove(index) {
      const remaining = this.rules.filter((_, i) => i !== index);
      if (remaining.length) this.commit(remaining);
      else this.$utils.confirm('Remove the activity filter? Everyone matching your lists and tags will be eligible.', () => this.commit([]));
    },
  },
};
</script>
<style scoped>
.rule-panel { padding: 16px; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 12px; margin-bottom: 12px; }
.rule-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
@media (max-width: 600px) { .rule-fields { grid-template-columns: 1fr; } }
</style>

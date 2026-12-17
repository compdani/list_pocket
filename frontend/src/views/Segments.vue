<template>
  <section>
    <page-header v-if="!draft" title="My segments" :count="segments.length">
      <template #subtitle>Private audience rules. Editing a segment leaves existing campaigns unchanged.</template>
      <template #actions>
        <v-btn variant="text" :to="{ name: 'campaigns' }">Campaigns</v-btn>
        <v-btn color="primary" prepend-icon="mdi-plus" data-cy="new-segment" @click="edit()">New segment</v-btn>
      </template>
    </page-header>
    <template v-if="!draft">
      <v-text-field v-model="search" label="Search by name, list or tag" clearable density="compact" variant="outlined" />
      <v-progress-linear v-if="loading" indeterminate />
      <v-alert v-else-if="!filtered.length" variant="tonal" type="info">
        {{ segments.length ? 'No matching segments.' : 'Create a segment here or save filters from the Audience step of a campaign.' }}
      </v-alert>
      <v-card v-else variant="outlined">
        <div v-for="item in filtered" :key="item.id" class="segment d-flex flex-wrap align-center ga-3 pa-4">
          <div class="flex-grow-1">
            <h2 class="text-subtitle-1 font-weight-bold">{{ item.name }}</h2>
            <p class="text-body-2">{{ listNames(item).join(', ') }}</p>
            <p class="text-caption text-medium-emphasis">
              {{ (item.rules.includeTags || []).length }} included tags · {{ (item.rules.excludeTags || []).length }} excluded tags ·
              {{ ruleSummary(item) }}
            </p>
          </div>
          <v-btn variant="tonal" color="primary" size="small" @click="edit(item)">Edit</v-btn>
          <v-btn variant="text" size="small" @click="edit(item, true)">Duplicate</v-btn>
          <v-btn variant="text" size="small" color="error" @click="remove(item)">Delete</v-btn>
        </div>
      </v-card>
    </template>
    <v-card v-else variant="outlined" max-width="820" class="mx-auto">
      <v-card-title class="pt-5">{{ draft.id ? 'Edit segment' : 'New segment' }}</v-card-title>
      <v-card-text>
        <v-text-field v-model="draft.name" label="Segment name" data-cy="manager-name" maxlength="100" variant="outlined" />
        <v-select v-model="draft.listRecordIds" :items="lists" item-title="name" item-value="id" multiple chips
          closable-chips label="Lists" data-cy="manager-lists" variant="outlined" />
        <activity-filters :form="draft" :activities="activities" @change="Object.assign(draft, $event)" />
        <v-combobox v-for="field in tagFields" :key="field.key" v-model="draft[field.key]"
          :items="tags" multiple chips closable-chips :label="field.label" variant="outlined" />
        <p v-if="issue" class="text-body-2 text-medium-emphasis py-2">{{ issue }}</p>
        <div v-else class="d-flex align-center flex-wrap ga-2" aria-live="polite">
          <strong>{{ count === null ? 'Counting…' : count === false ? 'Estimate unavailable' : count.toLocaleString() + ' eligible email recipients' }}</strong>
          <v-btn v-if="$can('subscribers:get', 'subscribers:get_all')" size="small" variant="text" @click="preview = true">View recipients</v-btn>
        </div>
      </v-card-text>
      <v-card-actions>
        <v-btn :disabled="saving" @click="draft = null">Cancel</v-btn>
        <v-spacer />
        <v-btn color="primary" variant="flat" :loading="saving" :disabled="!!issue || !draft.name.trim()" data-cy="manager-save" @click="save">Save segment</v-btn>
      </v-card-actions>
    </v-card>
    <campaign-recipients v-if="preview && request" :audience="request" @close="preview = false" />
  </section>
</template>
<script>
import { mapState } from 'vuex';
import PageHeader from '../components/PageHeader.vue';
import ActivityFilters from '../components/ActivityFilters.vue';
import CampaignRecipients from '../components/CampaignRecipients.vue';
import { activitiesFor, conditions, normalizeActivityRules } from '../api/activityRules.mjs';

export default {
  components: { ActivityFilters, PageHeader, CampaignRecipients },
  data: () => ({
    segments: [], tags: [], draft: null, loading: true, saving: false, preview: false, search: '',
    count: null, seq: 0, timer: null,
    tagFields: [{ key: 'includeTags', label: 'Include any subscriber tag' }, { key: 'excludeTags', label: 'Exclude subscriber tags' }],
  }),
  computed: {
    ...mapState(['serverConfig']),
    lists() { return this.$store.state.lists.results || []; },
    activities() {
      const privacy = this.serverConfig.privacy;
      return activitiesFor(privacy?.individual_tracking && !privacy.disable_tracking);
    },
    filtered() {
      const q = (this.search || '').trim().toLowerCase();
      return this.segments.filter((s) => [s.name, ...this.listNames(s), ...(s.rules.includeTags || []),
        ...(s.rules.excludeTags || [])].some((v) => v.toLowerCase().includes(q)));
    },
    issue() {
      if (!this.draft || (!this.draft.listRecordIds.length && !this.draft.includeTags.some((tag) => tag.trim()))) {
        return 'Select a list or include a subscriber tag to estimate recipients.';
      }
      if (this.draft.listRecordIds.some((id) => !this.lists.some((l) => l.id === id))) return 'Remove unavailable lists before saving.';
      if (conditions(this.draft).some((r) => !this.activities.some((a) => a.value === r.activity))) return 'Choose an available activity filter.';
      return '';
    },
    request() {
      if (this.issue) return null;
      const d = this.draft;
      return {
        messenger: 'email', type: 'regular', list_record_ids: d.listRecordIds,
        include_tags: d.includeTags, exclude_tags: d.excludeTags,
        non_opener_source: d.nonOpenerSource || '', engagement: d.engagement || '', activity_rules: d.activityRules,
      };
    },
  },
  watch: {
    request: {
      deep: true,
      handler(request) {
        clearTimeout(this.timer);
        const seq = ++this.seq;
        this.count = null;
        if (!request) return;
        this.timer = setTimeout(async () => {
          try {
            const result = await this.$api.estimateCampaignAudience(request);
            if (this.seq === seq) this.count = result.count;
          } catch {
            if (this.seq === seq) this.count = false;
          }
        }, 300);
      },
    },
  },
  async mounted() {
    try { this.segments = await this.$api.getAudienceSegments(); } finally { this.loading = false; }
    this.tags = await this.$api.getSubscriberTagsCatalog();
  },
  beforeUnmount() { clearTimeout(this.timer); this.seq += 1; },
  methods: {
    listNames(item) {
      return item.rules.listRecordIds.map((id) => this.lists.find((l) => l.id === id)?.name || 'Unavailable list');
    },
    ruleSummary(item) {
      const n = conditions(item.rules).length;
      if (!n) return 'No activity filter';
      if (n === 1) return '1 activity condition';
      return `${n} conditions · match ${item.rules.activityRules.any ? 'any' : 'all'}`;
    },
    edit(item, duplicate = false) {
      const r = item?.rules || {};
      this.draft = {
        id: duplicate ? '' : item?.id, name: duplicate ? `Copy of ${item.name}` : item?.name || '',
        listRecordIds: [...(r.listRecordIds || [])], includeTags: [...(r.includeTags || [])], excludeTags: [...(r.excludeTags || [])],
        nonOpenerSource: r.nonOpenerSource || '', engagement: r.engagement || '', activityRules: normalizeActivityRules(r.activityRules),
      };
    },
    async save() {
      if (this.saving || this.issue) return;
      const data = { name: this.draft.name.trim(), rules: this.request };
      this.saving = true;
      try {
        const saved = this.draft.id ? await this.$api.updateAudienceSegment(this.draft.id, data) : await this.$api.saveAudienceSegment(data);
        this.segments = [saved, ...this.segments.filter((s) => s.id !== saved.id)].sort((a, b) => a.name.localeCompare(b.name));
        this.draft = null;
        this.$utils.toast('Segment saved');
      } finally { this.saving = false; }
    },
    remove(item) {
      this.$utils.confirm('Delete this segment? Existing campaigns will keep their filters.', async () => {
        await this.$api.deleteAudienceSegment(item.id);
        this.segments = this.segments.filter((s) => s.id !== item.id);
      });
    },
  },
};
</script>
<style scoped>
.segment + .segment { border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); }
.segment h2 { overflow-wrap: anywhere; }
</style>

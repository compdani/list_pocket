<template>
  <v-btn size="small" variant="outlined" data-cy="my-segments" @click="open">My segments</v-btn>
  <v-dialog v-model="visible" max-width="560" scrollable>
    <v-card>
      <v-card-title class="d-flex align-center">My segments
        <v-spacer />
        <v-btn aria-label="Close segments" icon="mdi-close" variant="text" @click="visible = false" />
      </v-card-title>
      <v-card-text>
        <p class="text-body-2 mb-4">Save your list, tag and activity filters for future campaigns. Only you can see these segments.</p>
        <v-form @submit.prevent="save">
          <v-text-field v-model="name" label="Segment name" maxlength="100" variant="outlined" density="compact"
            data-cy="segment-name" hide-details />
          <v-btn class="my-3" color="primary" type="submit" :disabled="!name.trim() || !audience || busy" data-cy="save-segment">
            Save current filters
          </v-btn>
          <p v-if="!audience" class="text-caption">Select a list or include a subscriber tag before saving.</p>
        </v-form>
        <v-divider class="my-4" />
        <v-progress-linear v-if="busy" indeterminate />
        <p v-else-if="!segments.length">No saved segments yet.</p>
        <template v-else>
          <v-select v-model="selected" :items="segments" item-title="name" item-value="id"
            label="Saved segments" variant="outlined" return-object hide-details />
          <div v-if="selected" class="mt-4 text-body-2">
            <p>{{ listNames.join(', ') }}</p>
            <p v-if="selected.rules.includeTags?.length">Include any of {{ selected.rules.includeTags.join(', ') }}</p>
            <p v-if="selected.rules.excludeTags?.length">Exclude {{ selected.rules.excludeTags.join(', ') }}</p>
            <p v-for="(line, index) in summary" :key="index">{{ line }}</p>
            <v-alert v-if="issue" type="warning" variant="tonal" class="mt-3">{{ issue }}</v-alert>
            <p v-else class="mt-3 text-medium-emphasis">Applying replaces the current audience filters. Recipients are recalculated.</p>
            <div class="d-flex justify-space-between mt-4">
              <v-btn variant="text" color="error" @click="remove">Delete</v-btn>
              <v-btn color="primary" :disabled="!!issue || busy" data-cy="apply-segment" @click="apply">Apply segment</v-btn>
            </div>
          </div>
        </template>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script>
import { conditions, describeActivity } from '../api/activityRules.mjs';

export default {
  props: {
    audience: Object, lists: Array, activities: Array, email: Boolean,
  },
  emits: ['apply'],
  data: () => ({ visible: false, busy: false, name: '', segments: [], selected: null, sources: [] }),
  computed: {
    listNames() {
      return this.selected.rules.listRecordIds.map((id) => this.lists.find((l) => l.id === id)?.name);
    },
    summary() {
      return describeActivity(this.selected.rules, this.sources);
    },
    issue() {
      if (!this.listNames.length || this.listNames.some((name) => !name)) return 'One or more lists are unavailable.';
      if (!this.selected.rules.nonOpenerSource) return '';
      if (!this.email || conditions(this.selected.rules).some((r) => !this.activities.some((a) => a.value === r.activity))) return 'This activity filter is unavailable for the current channel or tracking settings.';
      if (!this.sources.length) return 'Checking the original campaign…';
      if (this.sources.some((s) => s.status !== 'finished')) return 'The original campaign is unavailable.';
      return '';
    },
  },
  watch: {
    async selected(segment) {
      this.sources = [];
      if (!segment) return;
      const ids = [...new Set(conditions(segment.rules).map((r) => r.source))];
      const data = await Promise.all(ids.map((id) => this.$api.getCampaign(id, { no_body: true }).catch(() => ({ id, name: 'Unavailable' }))));
      if (this.selected?.id === segment.id) this.sources = data;
    },
  },
  methods: {
    async open() {
      this.visible = true;
      this.name = '';
      this.selected = null;
      this.busy = true;
      try {
        this.segments = await this.$api.getAudienceSegments();
        this.selected = this.segments[0] || null;
      } finally { this.busy = false; }
    },
    async save() {
      if (this.busy || !this.name.trim() || !this.audience) return;
      this.busy = true;
      try {
        const segment = await this.$api.saveAudienceSegment({ name: this.name.trim(), rules: this.audience });
        this.segments.unshift(segment);
        this.selected = this.segments[0];
        this.name = '';
        this.$utils.toast('Segment saved');
      } finally { this.busy = false; }
    },
    remove() {
      const id = this.selected.id;
      this.$utils.confirm('Delete this saved segment? Existing campaigns will keep their filters.', async () => {
        await this.$api.deleteAudienceSegment(id);
        this.segments = this.segments.filter((s) => s.id !== id);
        this.selected = this.segments[0] || null;
      });
    },
    apply() {
      this.$emit('apply', this.selected.rules, this.sources);
      this.visible = false;
    },
  },
};
</script>

<template>
  <div v-if="$can('subscribers:manage')" class="d-flex flex-wrap ga-1">
    <v-btn v-for="kind in ['views', 'clicks']" :key="kind" size="small" variant="text" color="error"
      :disabled="disabled || busy || !count" @click="confirm(kind)">
      {{ $t('subscribers.clear.' + kind) }}
    </v-btn>
  </div>
</template>

<script>
export default {
  props: {
    subscriberId: { type: [String, Number], default: '' },
    selection: { type: Object, default: null },
    count: { type: Number, default: 1 },
    disabled: Boolean,
  },
  emits: ['cleared'],
  data: () => ({ busy: false }),
  methods: {
    confirm(kind) {
      const { subscriberId, selection, count } = this;
      if (!subscriberId && !selection) return;
      this.$utils.confirm(this.$t('subscribers.clear.confirm.' + kind, { num: count }), async () => {
        if (this.busy) return;
        this.busy = true;
        try {
          const result = subscriberId
            ? await this.$api.clearSubscriberActivity(subscriberId, kind)
            : await this.$api.clearSubscriberActivityBulk(kind, { ...selection, expected: count });
          this.$utils.toast(this.$t('subscribers.clear.done', { num: result.deleted }));
          this.$emit('cleared');
        } finally {
          this.busy = false;
        }
      });
    },
  },
};
</script>

<template>
  <section class="mt-5" data-cy="conversions">
    <v-divider class="mb-4" />
    <div class="d-flex align-center ga-2">
      <h3 class="text-subtitle-1 font-weight-bold">Conversions</h3>
      <v-spacer />
      <v-btn variant="text" size="small" :loading="loading" @click="load">Refresh conversions</v-btn>
    </div>
    <p v-if="failed" role="alert">Couldn’t load conversions. Try refreshing.</p>
    <template v-else-if="rows.length">
      <v-table density="compact">
        <thead><tr><th>Goal</th><th>Events</th><th>People</th><th>Conversion rate</th><th>Value</th></tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.goal + ':' + row.currency">
            <td>{{ row.goal }}</td><td>{{ row.events }}</td><td>{{ row.people }}</td>
            <td>{{ sent ? (row.people * 100 / sent).toFixed(2) + '%' : '—' }}</td>
            <td>{{ row.currency ? row.currency + ' ' + (row.amountCents / 100).toFixed(2) : '—' }}</td>
          </tr>
        </tbody>
      </v-table>
      <p class="text-caption">Unique recipients per goal and currency divided by sends. Repeat events contribute to value.</p>
    </template>
    <p v-else-if="!loading" class="text-body-2">No conversions reported. Connect a checkout, signup form or custom goal.</p>
    <details class="mt-2 text-body-2">
      <summary class="text-primary" style="cursor:pointer">How to report conversions</summary>
      <p class="mt-2">Carry the campaign ID from the email link into your site’s session. After a confirmed action,
        have your server send an authenticated POST to the endpoint below. Keep credentials off the public page.</p>
      <code class="text-break">/mailapi/campaigns/{{ id }}/conversions</code>
      <pre style="white-space:pre-wrap;overflow-wrap:anywhere" class="my-2">{{ example }}</pre>
      <p>Use a unique event ID for each action. Only sent recipients qualify. For registration or custom goals,
        change the goal name and omit the amount and currency.</p>
    </details>
  </section>
</template>
<script>
export default {
  props: { id: String, sent: Number },
  data: () => ({
    loading: false, failed: false, rows: [],
    example: JSON.stringify({ event_id: 'order-104', goal: 'purchase', email: 'reader@example.org', amount_cents: 4500, currency: 'USD' }, null, 2),
  }),
  mounted() { this.load(); },
  methods: {
    async load() {
      this.loading = true;
      try {
        this.rows = await this.$api.campaignConversions(this.id);
        this.failed = false;
      } catch { this.failed = true; }
      finally { this.loading = false; }
    },
  },
};
</script>

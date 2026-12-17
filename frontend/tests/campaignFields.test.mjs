import { test } from 'node:test';
import assert from 'node:assert/strict';
import { camelCampaignKey, getBatching, normalizeTagsArray } from '../src/api/campaignFields.mjs';

test('campaign detail and list responses keep custom keys verbatim', () => {
  for (const prefix of ['', '.results.*']) {
    for (const key of ['attribs.my_key', 'attribs.myKey', 'attribs.items.*.nested_key',
      'attribs.channel_fields.sender_id', 'headers.*.X_Custom']) {
      assert.equal(camelCampaignKey(prefix + '.' + key), false, key);
    }
    assert.equal(camelCampaignKey(prefix + '.send_at'), true);
  }
});

test('batching reads API attributes without renaming them', () => {
  const batching = { enabled: true, batch_size: 31, repeat_value: 2, repeat_unit: 'days',
    days: [1, 4], start_time: '08:00', end_time: '16:00', timezone: 'UTC' };
  assert.deepEqual(getBatching({ batching }), {
    enabled: true, batchSize: 31, repeatValue: 2, repeatUnit: 'days',
    days: [1, 4], startTime: '08:00', endTime: '16:00', timezone: 'UTC',
  });
  assert.equal(getBatching(null).batchSize, 500);
});

test('confirming delivery preserves completed audience checks unless tags change', async () => {
  const { reactive, watch, nextTick } = await import('vue');
  const form = reactive({ includeTags: [], excludeTags: ['VIP'] });
  let rechecks = 0;
  const stop = watch(() => [form.includeTags, form.excludeTags], () => { rechecks += 1; }, { deep: true });
  form.includeTags = normalizeTagsArray(form.includeTags);
  form.excludeTags = normalizeTagsArray(form.excludeTags);
  await nextTick();
  assert.equal(rechecks, 0);
  form.includeTags = normalizeTagsArray([' News ', 'news', '']);
  await nextTick();
  assert.deepEqual(form.includeTags, ['News']);
  assert.equal(rechecks, 1);
  stop();
});

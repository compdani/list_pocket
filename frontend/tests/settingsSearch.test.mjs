import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fields, parentAnchor, searchSettings, settingsIndex } from '../src/views/settings/search.mjs';

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
const en = JSON.parse(read('../../i18n/en.json'));
const tabs = Object.keys(fields).map((key) => ({ key, label: en[`settings.${key}.name`] }));
const index = settingsIndex(tabs, (key) => en[key], 2, true);

test('all 11 tabs have translated, unique search entries and real anchors', () => {
  assert.equal(tabs.length, 11);
  assert.equal(new Set(index.map((row) => row.id)).size, index.length);
  for (const { key } of tabs) {
    const file = key === 'textMessaging' ? 'text-messaging' : key;
    const source = read(`../src/views/settings/${file}.vue`)
      + (key === 'ai' ? read('../src/views/settings/AIBuilder.vue') : '');
    for (const [anchor, label, hint] of fields[key]) {
      assert.ok(en[label], label);
      if (hint) assert.ok(en[hint], hint);
      const dynamic = anchor.startsWith('privacy.') || ['whatsapp-access_token', 'whatsapp-app_secret', 'whatsapp-verify_token'].includes(anchor);
      assert.ok(source.includes(dynamic ? `key: '${anchor.replace('whatsapp-', '')}'` : `data-setting="${anchor}"`), anchor);
    }
  }
});

test('search ranks section and label matches over hints, including repeated SMTP settings', () => {
  const ids = (q) => searchSettings(index, q).map((row) => row.id);
  assert.deepEqual(ids('smtp host').slice(0, 2), ['smtp-host', 'smtp-host-2']);
  assert.equal(ids('TIMEOUT builder')[0], 'ai-builder-timeout');
  assert.ok(ids('collected subscribers').includes('privacy.allow_export'));
  assert.deepEqual(ids('   '), []);
  assert.equal(parentAnchor('bounces-port'), 'bounces-enable-mailbox');
  assert.equal(parentAnchor('whatsapp-access_token'), 'whatsapp-provider');
});

test('localized and plugin labels are searchable without indexing settings values', () => {
  const plugin = { key: 'plugin:sample', label: 'Sample', props: { fields: [
    { key: 'region', label: 'Région', help: 'Location', value: 'private-value' },
  ] } };
  const rows = settingsIndex([...tabs, plugin], (k) => (k === 'settings.general.language' ? 'Sprache' : en[k]), 1, false);
  assert.equal(searchSettings(rows, 'sprache')[0].tab, 'general');
  assert.equal(searchSettings(rows, 'region')[0].id, 'plugin:sample-region');
  assert.deepEqual(searchSettings(rows, 'private-value'), []);
  assert.ok(!rows.some((row) => row.id === 'ai-import' || row.id.startsWith('whatsapp-consent')));
});

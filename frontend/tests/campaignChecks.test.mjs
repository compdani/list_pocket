import { test } from 'node:test';
import assert from 'node:assert/strict';
import { campaignWarnings } from '../src/api/campaignChecks.mjs';

const form = { subject: 'Friday offers', preheader: 'Early access' };
test('a failed render does not claim that the template lacks an unsubscribe link', () => {
  const warnings = campaignWarnings(form, { renderFailed: true, recent: 5 });
  assert.deepEqual(warnings.map(w => w.step), ['content', 'audience']);
  assert.match(warnings[0].message, /render/);
});

test('check active alternative subjects and preview text only', () => {
  const draft = { ...form, subjectB: 'Test', resendSubject: 'x'.repeat(71) };
  assert.deepEqual(campaignWarnings(draft, { unsubscribe: true }), []);
  const warnings = campaignWarnings({ ...draft, testEnabled: true, resendDays: 3, preheader: form.subject }, null);
  assert.deepEqual(warnings.map(w => w.step), ['campaign', 'review', 'campaign']);
});

test('audience and content warnings remain independently actionable', () => {
  const warnings = campaignWarnings(form, { invalidImages: 2, missingAlt: 1, missing: 5, duplicate: 3 });
  assert.deepEqual(warnings.map(w => w.step), ['content', 'content', 'content', 'content', 'audience']);
  assert.ok(warnings.some(w => w.message.includes('{{ UnsubscribeURL }}')));
});

test('click-based tests warn when the sample has no tracked link', () => {
  const draft = { ...form, testEnabled: true, subjectB: 'Next week', subjectSettings: { metric: 'clicks' } };
  const checks = { unsubscribe: true, trackedLink: false };
  assert.match(campaignWarnings(draft, checks)[0].message, /No tracked link/);
  assert.deepEqual(campaignWarnings(draft, { ...checks, trackedLink: true }), []);
  assert.deepEqual(campaignWarnings(form, checks), []);
});

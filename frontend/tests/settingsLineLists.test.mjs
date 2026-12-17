import test from 'node:test';
import assert from 'node:assert/strict';
import { normalizeLineLists } from '../src/views/settings/lineLists.mjs';

test('SNS topic ARNs survive save and reload with case and order intact', () => {
  const topics = ['arn:aws:sns:us-east-1:123456789012:ses-bounces', 'arn:aws:sns:us-east-1:123456789012:SES-Mail'];
  const form = { 'bounce.ses_topic_arns': '  ' + topics.join('\r\n\n') + '  \n' };
  normalizeLineLists(form);
  assert.deepEqual(form['bounce.ses_topic_arns'], topics);
  const saved = JSON.parse(JSON.stringify(form));
  normalizeLineLists(saved);
  assert.equal(saved['bounce.ses_topic_arns'].join('\n'), topics.join('\n'));
});

test('saving other settings preserves both domain lists and allows clearing SNS topics', () => {
  const form = {
    'privacy.domain_blocklist': ' Example.COM\nsecond.org ',
    'privacy.domain_allowlist': 'Allowed.NET',
    'bounce.ses_topic_arns': ' \n',
  };
  normalizeLineLists(form);
  assert.deepEqual(form['privacy.domain_blocklist'], ['example.com', 'second.org']);
  assert.deepEqual(form['privacy.domain_allowlist'], ['allowed.net']);
  assert.deepEqual(form['bounce.ses_topic_arns'], []);
});

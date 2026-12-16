import test from 'node:test';
import assert from 'node:assert/strict';
import { avatarHue, initials } from '../src/utils/crm.mjs';

test('avatar hue is stable for record IDs and stays in the hue range', () => {
  assert.equal(avatarHue(42), avatarHue('42'));
  assert.notEqual(avatarHue('contact1'), avatarHue('contact2'));
  for (const id of ['', 'aa', 'ß', '😀', 101, 'abc123']) {
    assert.ok(avatarHue(id) >= 0 && avatarHue(id) < 360);
  }
});

test('avatar initials support whitespace, fallback, and Unicode code points', () => {
  assert.equal(initials('   ', 'ada@example.org'), 'AE');
  assert.equal(initials('😀 Smith'), '😀S');
  assert.equal(initials('李华'), '李华');
  assert.equal(initials('', ''), '?');
});

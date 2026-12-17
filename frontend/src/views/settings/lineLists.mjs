// The settings API uses arrays. Textareas edit the same values as newline-separated strings.
export function normalizeLineLists(settings) {
  for (const key of ['bounce.ses_topic_arns', 'privacy.domain_blocklist', 'privacy.domain_allowlist']) {
    const value = settings[key];
    const lines = Array.isArray(value) ? value : String(value ?? '').split('\n');
    settings[key] = lines.map(line => String(line ?? '').trim()).filter(Boolean)
      .map(line => key.startsWith('privacy.') ? line.toLowerCase() : line);
  }
}

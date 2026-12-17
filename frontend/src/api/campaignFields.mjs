// Only the API envelope belongs to us. Keep nested user keys and mail headers verbatim.
export function camelCampaignKey(path) {
  return !/^\.(?:results\.\*\.)?(?:attribs|headers)\./.test(path);
}

export function getBatching(attribs) {
  const value = attribs?.batching || {};
  return {
    enabled: !!value.enabled,
    batchSize: Number(value.batch_size || 500),
    repeatValue: Number(value.repeat_value || 1),
    repeatUnit: value.repeat_unit || 'hours',
    days: Array.isArray(value.days) ? value.days : [],
    startTime: value.start_time || '',
    endTime: value.end_time || '',
    timezone: value.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone || '',
  };
}

export function normalizeTagsArray(values = []) {
  const seen = new Set();
  const normalized = (Array.isArray(values) ? values : [])
    .map((tag) => String(tag || '').trim())
    .filter((tag) => {
      const key = tag.toLowerCase();
      if (!key || seen.has(key)) {
        return false;
      }
      seen.add(key);
      return true;
    });
  // Replacing unchanged audience arrays restarts pre-send checks during confirmation.
  return Array.isArray(values) && values.length === normalized.length
    && values.every((tag, i) => tag === normalized[i]) ? values : normalized;
}

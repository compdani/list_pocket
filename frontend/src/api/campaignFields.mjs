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

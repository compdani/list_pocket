export function activitiesFor(tracking) {
  const sent = { value: 'sent', title: 'Was sent' };
  return tracking ? [
    { value: '', title: 'Did not open' },
    { value: 'opened', title: 'Opened' },
    { value: 'opened_no_click', title: 'Opened but did not click' },
    { value: 'clicked', title: 'Clicked' },
    { value: 'not_clicked', title: 'Did not click' },
    sent,
  ] : [sent];
}

export function normalizeActivityRules(value) {
  return {
    any: !!value?.any,
    days: value?.days || 0,
    extra: (value?.extra || []).map((rule) => ({ ...rule })),
  };
}

export function conditions(form) {
  if (!form.nonOpenerSource) return [];
  const { days, extra } = normalizeActivityRules(form.activityRules);
  return [{ source: form.nonOpenerSource, activity: form.engagement || '', days }, ...extra];
}

export function describeActivity(form, sources) {
  const rules = conditions(form);
  const lines = rules.map(({ activity, source, days }) => {
    const name = sources.find((item) => item.id === source)?.name || source;
    const title = activitiesFor(true).find((item) => item.value === activity)?.title || 'Unknown activity';
    return [title, name, days ? `Last ${days} days` : ''].filter(Boolean).join(' · ');
  });
  if (lines.length > 1) lines.unshift(form.activityRules.any ? 'Match any condition (OR)' : 'Match all conditions (AND)');
  return lines;
}

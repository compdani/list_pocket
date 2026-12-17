export function totals(rows) {
  return rows.reduce((sum, row) => ({
    sent: sum.sent + row.sent, clicks: sum.clicks + row.clicks, opens: sum.opens + row.opens,
  }), { sent: 0, clicks: 0, opens: 0 });
}

export function rate(row, key) {
  return row?.sent ? 100 * row[key] / row.sent : null;
}

// Compare pooled click rates, so a tiny send doesn't carry the same weight as a large one.
export function bestWindow(history, byDay) {
  const groups = new Map();
  for (const row of history) {
    if (!row.started || !row.sent) continue;
    const date = new Date(row.started);
    if (!Number.isFinite(date.getTime())) continue;
    const hour = Math.floor(date.getHours() / 4) * 4;
    const label = byDay ? date.toLocaleDateString(undefined, { weekday: 'long' })
      : [hour, hour + 4].map(h => String(h).padStart(2, '0') + ':00').join('–');
    if (!groups.has(label)) groups.set(label, []);
    groups.get(label).push(row);
  }
  const ranked = [...groups].filter(([, rows]) => rows.length >= 3)
    .map(([label, rows]) => ({ label, count: rows.length, ...totals(rows) }))
    .sort((a, b) => rate(b, 'clicks') - rate(a, 'clicks'));
  if (ranked.length < 2 || rate(ranked[0], 'clicks') === rate(ranked[1], 'clicks')) return null;
  return ranked[0];
}

// Use the midpoint of the strongest four-hour window, allowing time for review.
export function nextSendTime(rows, now = new Date()) {
  const history = rows.filter(row => !row.selected);
  const window = bestWindow(history, false);
  if (!window) return null;
  const day = bestWindow(history, true);
  const hour = Number(window.label.slice(0, 2)) + 2;
  for (let offset = 0; offset <= 8; offset++) {
    const date = new Date(now.getFullYear(), now.getMonth(), now.getDate() + offset, hour);
    if (date.getHours() !== hour || date - now < 3600000) continue;
    if (day && date.toLocaleDateString(undefined, { weekday: 'long' }) !== day.label) continue;
    return { date, window, day };
  }
  return null;
}

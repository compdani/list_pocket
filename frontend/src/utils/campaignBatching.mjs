// A batched campaign goes back to 'scheduled' between batches, with send_at
// moved to the next batch (cmd/manager_store.go ScheduleCampaignBatch). Shown
// as plain "Scheduled", it reads as if nothing had been sent yet.

/** Batching is on, from a list or editor campaign (raw attribs) or a dashboard row. */
function batchingEnabled(campaign) {
  if (typeof campaign?.batching === 'boolean') return campaign.batching;
  return campaign?.attribs?.batching?.enabled === true;
}

/** True between two batches of a campaign that has already sent some. */
export function isSendingInBatches(campaign) {
  if (!campaign || campaign.status !== 'scheduled' || campaign.subjectTest) return false;
  return Number(campaign.sent) > 0 && batchingEnabled(campaign);
}

/** Sent, total and percent (0 to 100) for a progress bar; total is 0 when unknown. */
export function sendProgress(campaign) {
  const sent = Math.max(0, Number(campaign?.sent) || 0);
  const toSend = Math.max(0, Number(campaign?.toSend) || 0);
  return { sent, toSend, percent: toSend > 0 ? Math.min(100, (sent / toSend) * 100) : 0 };
}

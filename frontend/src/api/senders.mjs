function mailbox(value) {
  const text = String(value || '').trim();
  return (text.match(/<([^<>]+)>$/)?.[1] || text).trim().toLowerCase();
}

export function senderWarning(from, config) {
  const address = mailbox(from);
  if (!address.includes('@') || String(from).includes('{{')) return '';
  const domain = address.slice(address.lastIndexOf('@'));
  const enabled = (config.smtp_senders || []).flatMap((s) => s.from_addresses || []).map(mailbox);
  const disabled = (config.disabled_senders || []).map(mailbox);
  if (enabled.includes(address)) return '';
  const matched = enabled.some((item) => item.endsWith(domain));
  if (!matched && config.has_default_pool === false) return 'campaigns.senderNoPool';
  if (disabled.includes(address) || (!matched && disabled.some((item) => item.endsWith(domain)))) {
    return 'campaigns.senderDisabled';
  }
  return matched ? '' : 'campaigns.senderFallback';
}

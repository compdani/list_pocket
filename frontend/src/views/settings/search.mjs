// Stable anchor, translated label and optional hint. Keep the index independent of lazy tab modules.
export const fields = {
  ai: [
    ['ai-builder-models', 'settings.ai.builderModels', 'settings.ai.builderModelsHelp'],
    ['ai-builder-model', 'settings.ai.builderModel', 'settings.ai.builderModelHelp'],
    ['ai-builder-timeout', 'settings.ai.builderTimeout', 'settings.ai.builderTimeoutHelp'],
    ['ai-provider', 'settings.ai.provider'],
    ['ai-model', 'settings.ai.model'],
    ['ai-plan', 'settings.ai.planTitle', 'settings.ai.planHelp'],
    ['ai-import', 'settings.ai.importTitle', 'settings.ai.importHelp'],
  ],
  appearance: [
    ['appearance-admin-css', 'settings.appearance.customCSS', 'settings.appearance.adminHelp'],
    ['appearance-admin-js', 'settings.appearance.customJS', 'settings.appearance.adminHelp'],
    ['appearance-public-css', 'settings.appearance.customCSS', 'settings.appearance.publicHelp'],
    ['appearance-public-js', 'settings.appearance.customJS', 'settings.appearance.publicHelp'],
  ],
  bounces: [
    ['bounces-enable', 'settings.bounces.enable'],
    ['bounces-count', 'settings.bounces.count', 'settings.bounces.countHelp'],
    ['bounces-action', 'settings.bounces.action'],
    ['bounces-enable-webhooks', 'settings.bounces.enableWebhooks'],
    ['bounces-enable-ses', 'settings.bounces.enableSES'],
    ['bounces-ses-topic-arns', 'settings.bounces.sesTopicArns', 'settings.bounces.sesTopicArnsHelp'],
    ['bounces-enable-sendgrid', 'settings.bounces.enableSendgrid'],
    ['bounces-sendgrid-key', 'settings.bounces.sendgridKey', 'globals.messages.passwordChange'],
    ['bounces-enable-postmark', 'settings.bounces.enablePostmark'],
    ['bounces-postmark-username', 'settings.bounces.postmarkUsername', 'settings.bounces.postmarkUsernameHelp'],
    ['bounces-postmark-password', 'settings.bounces.postmarkPassword', 'globals.messages.passwordChange'],
    ['bounces-enable-forwardemail', 'settings.bounces.enableForwardemail'],
    ['bounces-forwardemail-key', 'settings.bounces.forwardemailKey', 'globals.messages.passwordChange'],
    ['bounces-enable-brevo', 'settings.bounces.enableBrevo'],
    ['bounces-brevo-token', 'settings.bounces.brevoToken', 'settings.bounces.brevoTokenHelp'],
    ['bounces-enable-mailbox', 'settings.bounces.enableMailbox'],
    ['bounces-type', 'settings.bounces.type'],
    ['bounces-host', 'settings.mailserver.host', 'settings.mailserver.hostHelp'],
    ['bounces-port', 'settings.mailserver.port', 'settings.mailserver.portHelp'],
    ['bounces-auth-protocol', 'settings.mailserver.authProtocol'],
    ['bounces-username', 'settings.mailserver.username'],
    ['bounces-password', 'settings.mailserver.password', 'settings.mailserver.passwordHelp'],
    ['bounces-tls', 'settings.mailserver.tls', 'settings.mailserver.tlsHelp'],
    ['bounces-skip-tls', 'settings.mailserver.skipTLS', 'settings.mailserver.skipTLSHelp'],
    ['bounces-scan-interval', 'settings.bounces.scanInterval', 'settings.bounces.scanIntervalHelp'],
  ],
  general: [
    ['general-site-name', 'settings.general.siteName'],
    ['general-root-url', 'settings.general.rootURL', 'settings.general.rootURLHelp'],
    ['general-logo-url', 'settings.general.logoURL', 'settings.general.logoURLHelp'],
    ['general-favicon-url', 'settings.general.faviconURL', 'settings.general.faviconURLHelp'],
    ['general-from-emails', 'settings.general.fromEmails', 'settings.general.fromEmailsHelp'],
    ['general-admin-notif-emails', 'settings.general.adminNotifEmails', 'settings.general.adminNotifEmailsHelp'],
    ['general-enable-public-sub-page', 'settings.general.enablePublicSubPage', 'settings.general.enablePublicSubPageHelp'],
    ['general-send-optin-confirm', 'settings.general.sendOptinConfirm', 'settings.general.sendOptinConfirmHelp'],
    ['general-enable-public-archive', 'settings.general.enablePublicArchive', 'settings.general.enablePublicArchiveHelp'],
    ['general-enable-public-archive-rsscontent', 'settings.general.enablePublicArchiveRSSContent', 'settings.general.enablePublicArchiveRSSContentHelp'],
    ['general-check-updates', 'settings.general.checkUpdates', 'settings.general.checkUpdatesHelp'],
    ['general-language', 'settings.general.language'],
  ],
  messengers: [
    ['messengers-enabled', 'globals.buttons.enabled'],
    ['messengers-name', 'globals.fields.name', 'settings.messengers.nameHelp'],
    ['messengers-url', 'settings.messengers.url', 'settings.messengers.urlHelp'],
    ['messengers-username', 'settings.messengers.username'],
    ['messengers-password', 'settings.messengers.password', 'globals.messages.passwordChange'],
    ['messengers-max-conns', 'settings.messengers.maxConns', 'settings.messengers.maxConnsHelp'],
    ['messengers-retries', 'settings.messengers.retries', 'settings.messengers.retriesHelp'],
    ['messengers-timeout', 'settings.messengers.timeout', 'settings.messengers.timeoutHelp'],
  ],
  performance: [
    ['performance-concurrency', 'settings.performance.concurrency', 'settings.performance.concurrencyHelp'],
    ['performance-message-rate', 'settings.performance.messageRate', 'settings.performance.messageRateHelp'],
    ['performance-batch-size', 'settings.performance.batchSize', 'settings.performance.batchSizeHelp'],
    ['performance-max-err-threshold', 'settings.performance.maxErrThreshold', 'settings.performance.maxErrThresholdHelp'],
    ['performance-sliding-window', 'settings.performance.slidingWindow', 'settings.performance.slidingWindowHelp'],
    ['performance-sliding-window-rate', 'settings.performance.slidingWindowRate', 'settings.performance.slidingWindowRateHelp'],
    ['performance-sliding-window-duration', 'settings.performance.slidingWindowDuration', 'settings.performance.slidingWindowDurationHelp'],
  ],
  privacy: [
    ['privacy-disable-tracking', 'settings.privacy.disableTracking', 'settings.privacy.disableTrackingHelp'],
    ['privacy-individual-sub-tracking', 'settings.privacy.individualSubTracking', 'settings.privacy.individualSubTrackingHelp'],
    ['privacy-optin-throttle', 'settings.privacy.optinThrottle', 'settings.privacy.optinThrottleHelp'],
    ['privacy-domain-blocklist', 'settings.privacy.domainBlocklist', 'settings.privacy.domainBlocklistHelp'],
    ['privacy-domain-allowlist', 'settings.privacy.domainAllowlist', 'settings.privacy.domainAllowlistHelp'],
    ['privacy.require_signed_links', 'settings.privacy.requireSignedLinks', 'settings.privacy.requireSignedLinksHelp'],
    ['privacy.unsubscribe_header', 'settings.privacy.listUnsubHeader', 'settings.privacy.listUnsubHeaderHelp'],
    ['privacy.allow_blocklist', 'settings.privacy.allowBlocklist', 'settings.privacy.allowBlocklistHelp'],
    ['privacy.allow_preferences', 'settings.privacy.allowPrefs', 'settings.privacy.allowPrefsHelp'],
    ['privacy.allow_export', 'settings.privacy.allowExport', 'settings.privacy.allowExportHelp'],
    ['privacy.allow_wipe', 'settings.privacy.allowWipe', 'settings.privacy.allowWipeHelp'],
    ['privacy.record_optin_ip', 'settings.privacy.recordOptinIP', 'settings.privacy.recordOptinIPHelp'],
  ],
  security: [
    ['security-enable-captcha', 'settings.security.enableCaptcha', 'settings.security.enableCaptchaHelp'],
    ['security-altcha-complexity', 'settings.security.altchaComplexity', 'settings.security.altchaComplexityHelp'],
    ['security-captcha-key', 'settings.security.captchaKey', 'settings.security.captchaKeyHelp'],
    ['security-captcha-secret', 'settings.security.captchaSecret'],
    ['security-corsdomains', 'settings.security.CORSDomains', 'settings.security.CORSDomainsHelp'],
  ],
  smtp: [
    ['smtp-enabled', 'globals.buttons.enabled'],
    ['smtp-host', 'settings.mailserver.host', 'settings.mailserver.hostHelp'],
    ['smtp-port', 'settings.mailserver.port', 'settings.mailserver.portHelp'],
    ['smtp-auth-protocol', 'settings.mailserver.authProtocol'],
    ['smtp-username', 'settings.mailserver.username'],
    ['smtp-password', 'settings.mailserver.password', 'settings.mailserver.passwordHelp'],
    ['smtp-name', 'globals.fields.name', 'settings.mailserver.nameHelp'],
    ['smtp-from-email', 'settings.general.fromEmail', 'settings.general.fromEmailHelp'],
    ['smtp-default-pool', 'settings.smtp.defaultPool', 'settings.smtp.defaultPoolHelp'],
    ['smtp-from-address', 'campaigns.fromAddress'],
    ['smtp-helo-host', 'settings.smtp.heloHost', 'settings.smtp.heloHostHelp'],
    ['smtp-tls', 'settings.mailserver.tls', 'settings.mailserver.tlsHelp'],
    ['smtp-skip-tls', 'settings.mailserver.skipTLS', 'settings.mailserver.skipTLSHelp'],
    ['smtp-max-conns', 'settings.mailserver.maxConns', 'settings.mailserver.maxConnsHelp'],
    ['smtp-retries', 'settings.smtp.retries', 'settings.smtp.retriesHelp'],
    ['smtp-idle-timeout', 'settings.mailserver.idleTimeout', 'settings.mailserver.idleTimeoutHelp'],
    ['smtp-wait-timeout', 'settings.mailserver.waitTimeout', 'settings.mailserver.waitTimeoutHelp'],
    ['smtp-set-custom-headers', 'settings.smtp.setCustomHeaders', 'settings.smtp.customHeadersHelp'],
    ['smtp-to-email', 'settings.smtp.toEmail'],
  ],
  textMessaging: [
    ['textMessaging-quo-enabled', 'settings.textMessaging.quoEnabled'],
    ['textMessaging-api-key', 'settings.textMessaging.apiKey'],
    ['textMessaging-from-number', 'settings.textMessaging.fromNumber', 'settings.textMessaging.fromHelp'],
    ['textMessaging-max-per-second', 'settings.textMessaging.maxPerSecond'],
    ['textMessaging-min-delay-ms', 'settings.textMessaging.minDelayMs'],
    ['textMessaging-sliding-enabled', 'settings.textMessaging.slidingEnabled'],
    ['textMessaging-sliding-seconds', 'settings.textMessaging.slidingSeconds'],
    ['textMessaging-sliding-max', 'settings.textMessaging.slidingMax'],
    ['textMessaging-max-send-errors', 'settings.textMessaging.maxSendErrors'],
    ['textMessaging-webhook-path', 'settings.textMessaging.webhookPath', 'settings.textMessaging.webhookUrlHelp'],
    ['textMessaging-webhook-url', 'settings.textMessaging.webhookUrl', 'settings.textMessaging.webhookUrlHelp'],
    ['textMessaging-webhook-secret', 'settings.textMessaging.webhookSecret'],
    ['textMessaging-test-to', 'settings.textMessaging.testTo'],
  ],
  whatsapp: [
    ['whatsapp-enabled', 'settings.whatsapp.enabled'],
    ['whatsapp-provider', 'settings.whatsapp.provider'],
    ['whatsapp-phone-number-id', 'settings.whatsapp.phoneNumberId'],
    ['whatsapp-waba-id', 'settings.whatsapp.wabaId'],
    ['whatsapp-api-version', 'settings.whatsapp.apiVersion'],
    ['whatsapp-whapi-risk-accept', 'settings.whatsapp.whapiRiskAccept'],
    ['whatsapp-whapi-token', 'settings.whatsapp.whapiToken'],
    ['whatsapp-max-per-second', 'settings.whatsapp.maxPerSecond', 'settings.whatsapp.maxPerSecondHelp'],
    ['whatsapp-consent-include-inherited', 'settings.whatsapp.consentIncludeInherited'],
    ['whatsapp-consent-attest', 'settings.whatsapp.consentAttest'],
    ['whatsapp-access_token', 'settings.whatsapp.accessToken'],
    ['whatsapp-app_secret', 'settings.whatsapp.appSecret'],
    ['whatsapp-verify_token', 'settings.whatsapp.verifyToken'],
    ['whatsapp-consent', 'settings.whatsapp.consentTitle', 'settings.whatsapp.consentHelp'],
  ],
};

function normalize(text) {
  return text.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
}

// Only field metadata belongs in search. Form values may contain credentials.
export function settingsIndex(tabs, translate, smtpCount, canManage) {
  return tabs.flatMap(({ key: tab, label: section, props }) => {
    const rows = fields[tab] || [];
    const entries = rows.flatMap(([anchor, labelKey, help]) => {
      if (!canManage && (anchor === 'ai-import' || anchor.startsWith('whatsapp-consent'))) return [];
      const label = translate(labelKey);
      const hint = help ? translate(help) : '';
      const count = tab === 'smtp' ? Math.max(1, smtpCount) : 1;
      return Array.from({ length: count }, (_, index) => {
        let group = section;
        if (count > 1) group += ' ' + (index + 1);
        if (tab === 'appearance') group += ' · ' + translate('settings.appearance.' + anchor.split('-')[1] + 'Name');
        return { tab, group, label, hint, anchor, index, id: index ? anchor + '-' + (index + 1) : anchor };
      });
    });
    for (const field of props?.fields || []) {
      entries.push({
        tab, group: section, label: field.label || field.key, hint: field.help || '',
        anchor: 'plugin-field-' + field.key, id: tab + '-' + field.key,
      });
    }
    if (!entries.length && !fields[tab]) entries.push({ tab, group: section, label: section, id: tab });
    return entries.map((entry) => ({
      ...entry,
      title: normalize(entry.label),
      heading: normalize([entry.group, entry.label].join(' ')),
      terms: normalize([entry.label, entry.group, entry.hint, entry.id].join(' ')),
    }));
  });
}

export function searchSettings(index, query) {
  const term = normalize(query);
  if (!term) return [];
  const words = term.split(' ');
  function rank(row) {
    if (row.title.startsWith(term)) return 0;
    if (row.title.includes(term)) return 1;
    if (words.every((word) => row.heading.includes(word))) return 2;
    return 3;
  }
  return index.filter((row) => words.every((word) => row.terms.includes(word)))
    .sort((a, b) => rank(a) - rank(b));
}

// Hidden controls lead to their prerequisite. Searching must never enable a
// provider or change a saved setting just to make a field visible.
export function parentAnchor(anchor) {
  if (anchor.startsWith('security-')) return 'security-enable-captcha';
  if (anchor.startsWith('whatsapp-consent')) return 'whatsapp-consent';
  if (anchor.startsWith('whatsapp-')) return 'whatsapp-provider';
  if (anchor.startsWith('messengers-')) return 'messengers-add';
  if (anchor.startsWith('textMessaging-sliding')) return 'textMessaging-sliding-enabled';
  if (anchor === 'textMessaging-webhook-url') return 'textMessaging-webhook-path';
  if (anchor.startsWith('bounces-')) {
    if (/^bounces-(type|host|port|auth-protocol|username|password|tls|skip-tls|scan-interval)$/.test(anchor)) return 'bounces-enable-mailbox';
    return 'bounces-enable-webhooks';
  }
  return '';
}

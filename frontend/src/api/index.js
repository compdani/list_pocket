import { camelCampaignKey } from './campaignFields.mjs';
import PocketBase from 'pocketbase';
import qs from 'qs';
import dayjs from 'dayjs';
import store from '../store';
import { models } from '../constants';
import Utils from '../utils';

const rootURL = (import.meta.env.VUE_APP_ROOT_URL || '/').trim();
const pbBaseURL = rootURL === '/' ? window.location.origin : rootURL.replace(/\/$/, '');
const pb = new PocketBase(pbBaseURL);
pb.autoCancellation(false);

pb.beforeSend = (url, sendOptions) => ({
  url,
  sendOptions: {
    ...sendOptions,
    credentials: 'omit',
  },
});

const utils = new Utils();

function setLoading(config, status) {
  if ('loading' in config) {
    store.commit('setLoading', { model: config.loading, status });
  }
}

function transformResponse(resp, config) {
  const payload = resp && typeof resp === 'object' && 'data' in resp ? resp.data : resp;

  let out = {};
  if (typeof payload === 'object') {
    if (payload && payload.constructor === Object) {
      out = { ...payload };
    } else if (payload) {
      out = [...payload];
    }

    switch (typeof config.camelCase) {
      case 'function':
        out = utils.camelKeys(out, config.camelCase);
        break;
      case 'boolean':
        if (config.camelCase) {
          out = utils.camelKeys(out);
        }
        break;
      default:
        out = utils.camelKeys(out);
        break;
    }
  } else {
    out = payload;
  }

  if ('store' in config) {
    store.commit('setModelResponse', { model: config.store, data: out });
  }

  return out;
}

function getErrorMessage(err) {
  if (err && err.response && err.response.message) {
    return err.response.message;
  }
  if (err && err.message) {
    return err.message;
  }
  return String(err);
}

async function send(method, url, data, config = {}) {
  setLoading(config, true);

  const baseRequestURL = url.startsWith('/api/')
    ? `/mailapi/${url.slice('/api/'.length)}`
    : url;
  const requestURL = config.params
    ? `${baseRequestURL}${baseRequestURL.includes('?') ? '&' : '?'}${qs.stringify(config.params, { arrayFormat: 'repeat' })}`
    : baseRequestURL;

  try {
    const requestConfig = {
      method,
    };

    if (data !== undefined) {
      requestConfig.body = data;
    }

    const response = await pb.send(requestURL, requestConfig);
    return transformResponse(response, config);
  } catch (err) {
    const msg = getErrorMessage(err);

    if (!config.disableToast) {
      utils.toast(msg, 'is-danger', 3000, false);
    }

    return Promise.reject(err);
  } finally {
    setLoading(config, false);
  }
}

function toUTCISOString(value) {
  if (value === null || typeof value === 'undefined' || value === '') {
    return null;
  }

  const parsed = dayjs(value);
  if (!parsed.isValid()) {
    return null;
  }

  return parsed.toDate().toISOString();
}

function getUserTimeZone() {
  try {
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return typeof tz === 'string' && tz.trim() ? tz : null;
  } catch {
    return null;
  }
}

function normalizeAnalyticsParams(params = {}) {
  const out = { ...params };
  ['from', 'to'].forEach((key) => {
    const normalized = toUTCISOString(out[key]);
    if (normalized) {
      // Always send analytics range bounds in UTC to the backend.
      out[key] = normalized;
    }
  });

  const userTimeZone = getUserTimeZone();
  if (userTimeZone) {
    out.tz = userTimeZone;
  }

  return out;
}

async function sendControlPlane(method, url, data, config = {}) {
  setLoading(config, true);

  try {
    const requestConfig = {
      method,
    };

    if (data !== undefined) {
      requestConfig.body = data;
    }

    const response = await pb.send(url, requestConfig);
    return transformResponse(response, config);
  } catch (err) {
    const msg = getErrorMessage(err);

    if (!config.disableToast) {
      utils.toast(msg, 'is-danger', 3000, false);
    }

    return Promise.reject(err);
  } finally {
    setLoading(config, false);
  }
}

const http = {
  get(url, config = {}) {
    return send('GET', url, undefined, config);
  },
  post(url, data = {}, config = {}) {
    return send('POST', url, data, config);
  },
  put(url, data = {}, config = {}) {
    return send('PUT', url, data, config);
  },
  delete(url, config = {}) {
    return send('DELETE', url, config.data, config);
  },
};

export const getAuthToken = () => pb.authStore.token;
export const clearAuthToken = () => pb.authStore.clear();
export const getAuthRecord = () => pb.authStore.record;
export const applyClientAuth = ({ token, record }) => {
  pb.authStore.save(token, record);
  return syncAuthProfile(record && record.profile ? record.profile : null);
};

// sendRawRequest dispatches an arbitrary HTTP request to the backend without
// running the usual response transform / store hooks. It's used by the super
// admin "API console" UI so operators can hit internal endpoints directly and
// see the raw response + any error, instead of triggering global toasts or
// normalizing the payload. `body` is sent as-is (already-parsed JS value).
export const sendRawRequest = async ({ method, url, body }) => {
  const verb = (method || 'GET').toUpperCase();
  const baseRequestURL = url.startsWith('/api/')
    ? `/mailapi/${url.slice('/api/'.length)}`
    : url;

  const startedAt = (typeof performance !== 'undefined' && performance.now)
    ? performance.now()
    : Date.now();

  try {
    const requestConfig = { method: verb };
    if (body !== undefined) {
      requestConfig.body = body;
    }
    const response = await pb.send(baseRequestURL, requestConfig);
    const endedAt = (typeof performance !== 'undefined' && performance.now)
      ? performance.now()
      : Date.now();
    return {
      ok: true,
      status: 200,
      data: response,
      durationMs: Math.round(endedAt - startedAt),
    };
  } catch (err) {
    const endedAt = (typeof performance !== 'undefined' && performance.now)
      ? performance.now()
      : Date.now();
    const status = err && typeof err.status === 'number' ? err.status : 0;
    const response = err && err.response !== undefined ? err.response : null;
    return {
      ok: false,
      status,
      data: response,
      error: getErrorMessage(err),
      durationMs: Math.round(endedAt - startedAt),
    };
  }
};

function normalizeAuthProfile(profile) {
  if (!profile) {
    return profile;
  }

  const normalized = utils.camelKeys(profile);
  if (!normalized.userRole) {
    normalized.userRole = { id: 0, permissions: [] };
  }
  if (!Array.isArray(normalized.userRole.permissions)) {
    normalized.userRole.permissions = [];
  }
  if (!normalized.listRole) {
    normalized.listRole = { lists: [] };
  }
  if (!Array.isArray(normalized.listRole.lists)) {
    normalized.listRole.lists = [];
  }

  if (normalized.role && (!normalized.userRole || !normalized.userRole.id)) {
    normalized.userRole = {
      ...normalized.userRole,
      id: Number(normalized.role) || 0,
      permissions: Array.isArray(normalized.userRole && normalized.userRole.permissions)
        ? normalized.userRole.permissions
        : [],
    };
  }

  return normalized;
}

function syncAuthProfile(profile) {
  const normalized = normalizeAuthProfile(profile);
  if (!normalized || !pb.authStore.record) {
    return normalized;
  }

  pb.authStore.save(pb.authStore.token, {
    ...pb.authStore.record,
    profile: normalized,
  });

  store.commit('setModelResponse', { model: models.profile, data: normalized });
  return normalized;
}

export const getStoredUserProfile = () => syncAuthProfile(pb.authStore.record && pb.authStore.record.profile
  ? pb.authStore.record.profile
  : null);

export const login = async ({ username, password, next }) => sendControlPlane(
  'POST',
  '/mailapi/auth/login',
  { username, password, next },
  { disableToast: true },
).then((resp) => {
  const data = resp || {};
  if (data.status === 'authenticated') {
    applyClientAuth(data);
  }
  return data;
});

export const verifyTwoFA = async ({ token, totpCode, next }) => sendControlPlane(
  'POST',
  '/mailapi/auth/twofa',
  { token, totp_code: totpCode, next },
  { disableToast: true },
).then((resp) => {
  const data = resp || {};
  if (data.status === 'authenticated') {
    applyClientAuth(data);
  }
  return data;
});

export const requestPasswordReset = async (email) => sendControlPlane(
  'POST',
  '/mailapi/auth/forgot',
  { email },
  { disableToast: true },
);

export const confirmProfileEmail = (token, password) => sendControlPlane(
  'POST', '/mailapi/auth/confirm-email', { token, current_password: password }, { disableToast: true },
);

export const resetPassword = async ({ token, email, password, password2 }) => sendControlPlane(
  'POST',
  '/mailapi/auth/reset',
  {
    token,
    email,
    password,
    password2,
  },
  { disableToast: true },
).then((resp) => {
  const data = resp || {};
  if (data.status === 'authenticated') {
    applyClientAuth(data);
  }
  return data;
});

// Check if user is authenticated
export const isAuthenticated = () => pb.authStore.isValid;

// Export pb instance for direct access to PocketBase SDK
export { pb };

// API calls accept the following config keys.
// loading: modelName (set's the loading status in the global store: eg: store.loading.lists = true)
// store: modelName (set's the API response in the global store. eg: store.lists: { ... } )

export const reloadApp = () => http.post('/api/admin/reload');

// Polls the public (unauthenticated) health endpoint until the server answers
// or `timeoutMs` passes. Requests run one at a time, and each is aborted after
// `requestTimeoutMs` so a hung connection can't stall the loop. Resolves true
// when healthy.
export async function waitForHealth({
  intervalMs = 1000,
  timeoutMs = 60000,
  requestTimeoutMs = 5000,
} = {}) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), requestTimeoutMs);
    try {
      // eslint-disable-next-line no-await-in-loop
      await pb.send('/health', { method: 'GET', signal: ctrl.signal, requestKey: null });
      return true;
    } catch {
      // Server still down; retry after the interval.
    } finally {
      clearTimeout(timer);
    }
    // eslint-disable-next-line no-await-in-loop
    await new Promise((r) => { setTimeout(r, intervalMs); });
  }
  return false;
}

// Dashboard
export const getDashboardWidgets = () => http.get('/api/dashboard/widgets', { disableToast: true });

export const getDashboardCounts = () => http.get(
  '/api/dashboard/counts',
  { loading: models.dashboard },
);

export const getDashboardCharts = () => http.get(
  '/api/dashboard/charts',
  { params: { tz: getUserTimeZone() || undefined }, loading: models.dashboard },
);

// Workflows. Definitions round-trip unchanged, so their keys stay as sent.
const flowOptions = { disableToast: true, camelCase: false };

export const getFlows = async () => http.get('/api/flows', flowOptions);

export const getFlow = async (id) => http.get(`/api/flows/${id}`, flowOptions);

export const getFlowCatalog = async () => http.get('/api/flows/catalog', flowOptions);

export const createFlow = async (data) => http.post('/api/flows', data, flowOptions);

export const saveFlowDraft = async (id, definition) => http.put(`/api/flows/${id}/draft`, { definition }, flowOptions);

export const publishFlow = async (id, note = '') => http.post(`/api/flows/${id}/publish`, { note }, flowOptions);

export const setFlowEnabled = async (id, enabled) => http.put(`/api/flows/${id}/enabled`, { enabled }, flowOptions);

export const duplicateFlow = async (id, title = '') => http.post(`/api/flows/${id}/duplicate`, { title }, flowOptions);

export const deleteFlow = async (id) => http.delete(`/api/flows/${id}`, flowOptions);

export const runFlow = async (id, input) => http.post(`/api/flows/${id}/run`, { input }, flowOptions);

export const enrollFlowSubscribers = async (id, subscribers) => http.post(`/api/flows/${id}/enroll`, { subscribers }, flowOptions);

export const testFlow = async (id, input) => http.post(`/api/flows/${id}/test`, { input }, flowOptions);

export const getFlowRuns = async (params) => http.get('/api/flow-runs', { ...flowOptions, params });

export const getFlowRun = async (id) => http.get(`/api/flow-runs/${id}`, flowOptions);

export const cancelFlowRun = async (id) => http.post(`/api/flow-runs/${id}/cancel`, {}, flowOptions);

export const getFlowApprovals = async (params) => http.get('/api/flow-approvals', { ...flowOptions, params });

export const decideFlowApproval = async (id, approved, edited) => http.post(`/api/flow-approvals/${id}/decide`, { approved, edited }, flowOptions);

// Lists.
export const getLists = (params) => http.get(
  '/api/lists',
  {
    params: (!params ? { per_page: 'all' } : params),
    loading: models.lists,
    store: models.lists,
  },
);

export const queryLists = (params) => http.get(
  '/api/lists',
  {
    params: (!params ? { per_page: 'all' } : params),
    loading: models.listsFull,
  },
);

export const getList = async (idOrRecordId) => http.get(
  `/api/lists/${idOrRecordId}`,
  { loading: models.list },
);

export const getListAnalytics = (id, params) => http.get(
  `/api/lists/${id}/analytics`,
  { params },
);

export const createList = (data) => http.post(
  '/api/lists',
  data,
  { loading: models.lists },
);

export const updateList = (data) => http.put(
  `/api/lists/${data.id}`,
  data,
  { loading: models.lists },
);

export const deleteList = (idOrRecordId) => http.delete(
  `/api/lists/${idOrRecordId}`,
  { loading: models.lists },
);

export const deleteLists = (params) => http.delete(
  '/api/lists',
  { params, loading: models.lists },
);

// Subscribers.
export const getSubscribers = async (params) => http.get(
  '/api/subscribers',
  {
    params,
    loading: models.subscribers,
    store: models.subscribers,
    camelCase: (keyPath) => !keyPath.startsWith('.results.*.attribs'),
  },
);

export const searchSubscribers = async (params) => http.get(
  '/api/subscribers',
  {
    params,
    disableToast: true,
    camelCase: (keyPath) => !keyPath.startsWith('.results.*.attribs'),
  },
);

export const getSubscriber = async (idOrRecordId) => http.get(
  `/api/subscribers/${idOrRecordId}`,
  { loading: models.subscribers },
);

export const getSubscriberActivity = async (idOrRecordId) => http.get(
  `/api/subscribers/${idOrRecordId}/activity`,
  { loading: models.subscribers },
);

export const getSubscriberTimeline = async (idOrRecordId, params = {}) => http.get(
  `/api/subscribers/${idOrRecordId}/timeline`,
  {
    params,
    loading: models.subscribers,
  },
);

export const getInboundEmailReplyAttachments = async (replyId) => http.get(
  `/api/inbound-email-replies/${replyId}/attachments`,
  { loading: models.subscribers },
);

export const getInboundEmailAttachmentDownloadUrl = (attachmentId) => (`/mailapi/inbound-email-attachments/${encodeURIComponent(attachmentId)}/download`);

export async function downloadInboundEmailAttachment(attachment) {
  const id = attachment.id || attachment.attachmentRecordId || attachment.attachment_record_id;
  if (!id) return;
  try {
    const response = await fetch(`${pbBaseURL}${getInboundEmailAttachmentDownloadUrl(id)}`, {
      headers: { Authorization: pb.authStore.token },
      credentials: 'omit',
    });
    if (!response.ok) throw new Error(`Download failed (${response.status})`);
    const objectURL = URL.createObjectURL(await response.blob());
    const link = document.createElement('a');
    link.href = objectURL;
    link.download = attachment.filename || attachment.originalName || attachment.original_name || 'attachment';
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
  } catch (err) {
    utils.toast(getErrorMessage(err), 'is-danger', 3000, false);
  }
}

export const getSubscriberBounces = async (idOrRecordId) => http.get(
  `/api/subscribers/${idOrRecordId}/bounces`,
  { loading: models.bounces },
);

export const deleteSubscriberBounces = async (idOrRecordId) => http.delete(
  `/api/subscribers/${idOrRecordId}/bounces`,
  { loading: models.bounces },
);

export const deleteBounce = async (id) => http.delete(
  `/api/bounces/${id}`,
  { loading: models.bounces },
);

export const deleteBounces = async (params) => http.delete(
  '/api/bounces',
  { params, loading: models.bounces },
);

export const blocklistBouncedSubscribers = async () => http.put(
  '/api/bounces/blocklist',
  { loading: models.bounces },
);

export const createSubscriber = (data) => http.post(
  '/api/subscribers',
  data,
  { loading: models.subscribers },
);

export const updateSubscriber = (data) => http.put(
  `/api/subscribers/${data.id}`,
  data,
  { loading: models.subscribers },
);

export const sendSubscriberOptin = (idOrRecordId) => http.post(
  `/api/subscribers/${idOrRecordId}/optin`,
  {},
  { loading: models.subscribers },
);

export const smsOptOutSubscriber = (idOrRecordId) => http.post(
  `/api/subscribers/${idOrRecordId}/sms-opt-out`,
  {},
  { loading: models.subscribers },
);

export const getTxMessages = async (params) => http.get(
  '/api/tx',
  {
    params,
    loading: models.txMessages,
    store: models.txMessages,
  },
);

export const getTxMessage = async (idOrRecordId) => http.get(
  `/api/tx/${idOrRecordId}`,
  { loading: models.txMessages },
);

export const deleteSubscriber = (idOrRecordId) => http.delete(
  `/api/subscribers/${idOrRecordId}`,
  { loading: models.subscribers },
);

export const addSubscribersToLists = (data) => http.put(
  '/api/subscribers/lists',
  data,
  { loading: models.subscribers },
);

export const addSubscribersToListsByQuery = (data) => http.put(
  '/api/subscribers/query/lists',
  data,

  { loading: models.subscribers },
);

export const blocklistSubscribers = (data) => http.put(
  '/api/subscribers/blocklist',
  data,
  { loading: models.subscribers },
);

export const blocklistSubscribersByQuery = (data) => http.put(
  '/api/subscribers/query/blocklist',
  data,
  { loading: models.subscribers },
);

export const clearSubscriberActivity = (id, kind) => http.delete(
  `/api/subscribers/${id}/activity/${kind}`,
);

export const clearSubscriberActivityBulk = (kind, selection) => http.post(
  `/api/subscribers/query/activity/${kind}`, selection,
);

export const deleteSubscribers = (params) => http.delete(
  '/api/subscribers',
  { params, loading: models.subscribers },
);

export const deleteSubscribersByQuery = (data) => http.post(
  '/api/subscribers/query/delete',
  data,
  { loading: models.subscribers },
);

// Subscriber import.
export const importSubscribers = (data) => http.post('/api/import/subscribers', data);

export const getImportStatus = () => http.get('/api/import/subscribers');

export const getImportLogs = async () => http.get(
  '/api/import/subscribers/logs',
  { camelCase: false },
);

export const stopImport = () => http.delete('/api/import/subscribers');

// Bounces.
export const getBounces = async (params) => http.get(
  '/api/bounces',
  { params, loading: models.bounces },
);

// Campaigns.
export const getAudienceSegments = () => http.get('/api/audience-segments');
export const saveAudienceSegment = (data) => http.post('/api/audience-segments', data);
export const updateAudienceSegment = (id, data) => http.put(`/api/audience-segments/${id}`, data);
export const deleteAudienceSegment = (id) => http.delete(`/api/audience-segments/${id}`);

export const estimateCampaignAudience = (data) => http.post('/api/campaigns/audience', data);
export const getCampaignFollowUps = (id) => http.get(`/api/campaigns/${id}/follow-ups`);

// Audience lookups must not replace the campaign table in Vuex.
export const searchSourceCampaigns = (query) => http.get('/api/campaigns', {
  params: { query, status: 'finished', no_body: true, per_page: 50, order_by: 'created_at', order: 'DESC' },
  camelCase: camelCampaignKey,
});

export const getCampaigns = async (params) => http.get('/api/campaigns', {
  params,
  loading: models.campaigns,
  store: models.campaigns,
  camelCase: camelCampaignKey,
});

// params: e.g. { no_body: true } to skip the (possibly large) HTML body.
export const getCampaign = async (idOrRecordId, params = undefined) => http.get(`/api/campaigns/${idOrRecordId}`, {
  params,
  loading: models.campaigns,
  camelCase: camelCampaignKey,
});

// getCampaignRaw returns the campaign exactly as the API sends it (snake_case
// keys, attribs untouched), for sending it back to the API, e.g. when cloning.
export const getCampaignRaw = async (idOrRecordId) => http.get(`/api/campaigns/${idOrRecordId}`, {
  loading: models.campaigns,
  camelCase: false,
});

export const getCampaignStats = async () => http.get('/api/campaigns/running/stats', {});

export const createCampaign = async (data) => http.post(
  '/api/campaigns',
  data,
  { loading: models.campaigns, camelCase: camelCampaignKey },
);

export const getCampaignViewCounts = async (params) => http.get(
  '/api/campaigns/analytics/views',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignUniqueViewCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_unique',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignUniqueViewTotalCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_unique_total',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignClickCounts = async (params) => http.get(
  '/api/campaigns/analytics/clicks',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignBounceCounts = async (params) => http.get(
  '/api/campaigns/analytics/bounces',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignUnsubscribeCounts = async (params) => http.get(
  '/api/campaigns/analytics/unsubscribes',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignLinkCounts = async (params) => http.get(
  '/api/campaigns/analytics/links',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignRawViewCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_raw',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignRawViewTotalCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_raw_total',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignUniqueRawViewCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_unique_raw',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignUniqueRawViewTotalCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_unique_raw_total',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignSuspectedViewCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_suspected',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignUniqueSuspectedViewCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_unique_suspected',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const getCampaignUniqueSuspectedViewTotalCounts = async (params) => http.get(
  '/api/campaigns/analytics/views_unique_suspected_total',
  { params: normalizeAnalyticsParams(params), loading: models.campaigns },
);

export const convertCampaignContent = async (data) => http.post(
  `/api/campaigns/${data.id}/content`,
  data,
  { loading: models.campaigns },
);

export const testCampaign = async (data) => http.post(
  `/api/campaigns/${data.id}/test`,
  data,
  { loading: models.campaigns },
);

export const updateCampaign = async (idOrRecordId, data) => http.put(
  `/api/campaigns/${idOrRecordId}`,
  data,
  { loading: models.campaigns, camelCase: camelCampaignKey },
);

export const changeCampaignStatus = async (idOrRecordId, status, winner) => http.put(
  `/api/campaigns/${idOrRecordId}/status`,
  { status, winner },

  { loading: models.campaigns },
);

export const getCampaignRecover = async (idOrRecordId) => http.get(
  `/api/campaigns/${idOrRecordId}/recover`,
  { loading: models.campaigns },
);

export const recoverCampaign = async (idOrRecordId) => http.post(
  `/api/campaigns/${idOrRecordId}/recover`,
  {},
  { loading: models.campaigns },
);

export const updateCampaignArchive = async (idOrRecordId, data) => http.put(
  `/api/campaigns/${idOrRecordId}/archive`,
  data,
  { loading: models.campaigns },
);

export const deleteCampaign = async (idOrRecordId) => http.delete(
  `/api/campaigns/${idOrRecordId}`,
  { loading: models.campaigns },
);

export const deleteCampaigns = (params) => http.delete(
  '/api/campaigns',
  { params, loading: models.campaigns },
);

// Media.
export const getMedia = async (params) => http.get(
  '/api/media',
  { params, loading: models.media, store: models.media },
);

export const uploadMedia = (data) => http.post(
  '/api/media',
  data,
  { loading: models.media },
);

export const deleteMedia = (id) => http.delete(
  `/api/media/${id}`,
  { loading: models.media },
);

export const listPictures = (params = {}) => http.get('/api/pictures', { params, camelCase: false });

export const uploadPicture = (file) => {
  const data = new FormData();
  data.set('file', file);
  return http.post('/api/pictures', data, { camelCase: false });
};

export const updatePictureTags = (id, tags) => http.put(`/api/pictures/${id}/tags`, { tags });

export const deletePicture = (id) => http.delete(`/api/pictures/${id}`);

export const getSubscriberTagsCatalog = () => http.get('/api/subscriber-tags');

function isUniqueConstraintError(err) {
  const chunks = [err && err.message ? String(err.message) : ''];
  const data = err && (err.data ?? err.response);
  if (data !== undefined && data !== null) {
    try {
      chunks.push(typeof data === 'string' ? data : JSON.stringify(data));
    } catch {
      chunks.push(String(data));
    }
  }
  const blob = chunks.join(' ').toLowerCase();
  return (
    blob.includes('unique')
    || blob.includes('already exists')
    || blob.includes('not_unique')
    || blob.includes('duplicate')
  );
}

/** Tags not present in alreadyHave (case-insensitive). */
function tagsMissingFromCatalog(tags, alreadyHave = []) {
  const have = new Set(
    (Array.isArray(alreadyHave) ? alreadyHave : [])
      .map((t) => String(t || '').trim().toLowerCase())
      .filter(Boolean),
  );
  return [...new Set(
    tags
      .map((tag) => String(tag || '').trim())
      .filter(Boolean),
  )].filter((tag) => !have.has(tag.toLowerCase()));
}

export const ensureSubscriberTags = async (tags = [], alreadyHave = []) => {
  const normalized = tagsMissingFromCatalog(tags, alreadyHave);
  if (!normalized.length) {
    return;
  }

  for (const tag of normalized) {
    try {
      // eslint-disable-next-line no-await-in-loop
      await http.post('/api/subscriber-tags', { tag });
    } catch (err) {
      if (!isUniqueConstraintError(err)) {
        throw err;
      }
    }
  }
};

// Campaign tag catalog (PocketBase collection) — labels for campaigns, not subscriber audience tags.
export const getCampaignTagsCatalog = () => http.get('/api/campaign-tags');

export const ensureCampaignTags = async (tags = [], alreadyHave = []) => {
  const normalized = tagsMissingFromCatalog(tags, alreadyHave);
  if (!normalized.length) {
    return;
  }

  for (const tag of normalized) {
    try {
      // eslint-disable-next-line no-await-in-loop
      await http.post('/api/campaign-tags', { tag });
    } catch (err) {
      if (!isUniqueConstraintError(err)) {
        throw err;
      }
    }
  }
};

// Templates.
export const createTemplate = async (data) => http.post(
  '/api/templates',
  data,
  { loading: models.templates },
);

export const getTemplates = async () => http.get(
  '/api/templates',
  { loading: models.templates, store: models.templates },
);

export const getTemplate = async (id) => http.get(
  `/api/templates/${id}`,
  { loading: models.templates },
);

export const updateTemplate = async (data) => http.put(
  `/api/templates/${data.id}`,
  data,
  { loading: models.templates },
);

export const makeTemplateDefault = async (id) => http.put(
  `/api/templates/${id}/default`,
  {},
  { loading: models.templates },
);

export const deleteTemplate = async (id) => http.delete(
  `/api/templates/${id}`,
  { loading: models.templates },
);

// AI campaign builder.
export const createAICampaignBuilderJob = async (data) => http.post(
  '/api/ai/campaign-builder/jobs',
  data,
  { loading: models.campaigns },
);

export const getAICampaignBuilderJob = async (id) => http.get(
  `/api/ai/campaign-builder/jobs/${id}`,
  { loading: models.campaigns, disableToast: true },
);

export const cancelAICampaignBuilderJob = async (id) => http.post(
  `/api/ai/campaign-builder/jobs/${id}/cancel`,
  {},
  { loading: models.campaigns, disableToast: true },
);

export const streamAICampaignBuilderJob = async (id, { onJob, signal } = {}) => {
  const token = pb.authStore.token;
  const response = await fetch(`${pbBaseURL}/mailapi/ai/campaign-builder/jobs/${encodeURIComponent(id)}/stream`, {
    method: 'GET',
    headers: {
      Accept: 'text/event-stream',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    signal,
  });

  if (!response.ok || !response.body) {
    throw new Error(`SSE request failed (${response.status})`);
  }

  const decoder = new TextDecoder('utf-8');
  const reader = response.body.getReader();
  let buffer = '';
  let eventType = '';
  let data = '';

  const emit = () => {
    if (!data) {
      eventType = '';
      return;
    }
    const payloadText = data.endsWith('\n') ? data.slice(0, -1) : data;
    let payload = {};
    try {
      payload = JSON.parse(payloadText);
    } catch {
      payload = {};
    }

    if (eventType === 'job' && typeof onJob === 'function') {
      onJob(payload);
    }
    eventType = '';
    data = '';
  };

  while (true) {
    // eslint-disable-next-line no-await-in-loop
    const { done, value } = await reader.read();
    if (done) {
      emit();
      break;
    }

    buffer += decoder.decode(value, { stream: true });
    let idx = buffer.indexOf('\n');
    while (idx !== -1) {
      const rawLine = buffer.slice(0, idx).replace(/\r$/, '');
      buffer = buffer.slice(idx + 1);

      if (rawLine === '') {
        emit();
      } else if (rawLine.startsWith(':')) {
        // SSE comment/heartbeat.
      } else if (rawLine.startsWith('event:')) {
        eventType = rawLine.slice(6).trim();
      } else if (rawLine.startsWith('data:')) {
        data += `${rawLine.slice(5).trim()}\n`;
      }

      idx = buffer.indexOf('\n');
    }
  }
};

// Settings.
export const getServerConfig = async () => http.get(
  '/api/config',
  { loading: models.serverConfig, store: models.serverConfig, camelCase: false },
);

export const getSettings = async () => http.get(
  '/api/settings',
  { loading: models.settings, store: models.settings, camelCase: false },
);

export const updateSettings = async (data) => http.put(
  '/api/settings',
  data,
  { loading: models.settings },
);

export const updateSettingsByKey = async (key, data) => http.put(
  `/api/settings/${key}`,
  data,
  { loading: models.settings },
);

export const testSMTP = async (data) => http.post(
  '/api/settings/smtp/test',
  data,
  { loading: models.settings, disableToast: true },
);

export const getAIBuilderSettings = async () => http.get(
  '/api/settings/ai-builder',
  { loading: models.settings },
);

export const updateAIBuilderSettings = async (data) => http.put(
  '/api/settings/ai-builder',
  data,
  { loading: models.settings },
);

// Plugin responses keep their keys as sent: settings keys and i18n message keys
// are data, and camelCasing them would break the lookups.
export const getPluginsUI = async () => http.get('/api/plugins/ui', { disableToast: true, camelCase: false });

export const getPlugins = async () => http.get('/api/plugins', { disableToast: true, camelCase: false });

export const installPlugin = async (file) => {
  const data = new FormData();
  data.append('file', file);
  return http.post('/api/plugins', data, { disableToast: true, camelCase: false });
};

export const enablePlugin = async (id) => http.post(`/api/plugins/${id}/enable`, {}, { disableToast: true, camelCase: false });

export const disablePlugin = async (id) => http.post(`/api/plugins/${id}/disable`, {}, { disableToast: true, camelCase: false });

export const uninstallPlugin = async (id, purge = false) => http.delete(
  `/api/plugins/${id}${purge ? '?purge=1' : ''}`,
  { disableToast: true, camelCase: false },
);

export const getSubscriberChannels = async (id) => http.get(
  `/api/subscribers/${id}/channels`,
  { disableToast: true, camelCase: false },
);

export const addSubscriberChannelAddress = async (id, channel, address) => http.post(
  `/api/subscribers/${id}/channels/address`,
  { channel, address },
  { disableToast: true },
);

export const removeSubscriberChannelAddress = async (id, channel, address) => http.delete(
  `/api/subscribers/${id}/channels/address`,
  { disableToast: true, data: { channel, address } },
);

export const setSubscriberChannelConsent = async (id, channel, listId, status) => http.put(
  `/api/subscribers/${id}/channels/consent`,
  { channel, list_id: listId, status },
  { disableToast: true },
);

export const getPluginSettings = async (id) => http.get(`/api/plugins/${id}/settings`, { disableToast: true, camelCase: false });

export const updatePluginSettings = async (id, values) => http.put(
  `/api/plugins/${id}/settings`,
  values,
  { disableToast: true, camelCase: false },
);

// WhatsApp responses keep their keys as sent, because they're passed back unchanged.
const whatsAppOptions = { disableToast: true, camelCase: false };

export const getWhatsAppSettings = async () => http.get('/api/settings/whatsapp', whatsAppOptions);

export const updateWhatsAppSettings = async (data) => http.put('/api/settings/whatsapp', data, whatsAppOptions);

export const testWhatsAppSettings = async () => http.post('/api/settings/whatsapp/test', {}, whatsAppOptions);

export const copyWhatsAppConsent = async (data) => http.post('/api/settings/whatsapp/consent-copy', data, whatsAppOptions);

export const getWhatsAppTemplates = async (refresh = false) => http.get(
  `/api/whatsapp/templates${refresh ? '?refresh=1' : ''}`,
  whatsAppOptions,
);

export const getWhatsAppCampaignStats = async (id) => http.get(`/api/campaigns/${id}/whatsapp-stats`, whatsAppOptions);

export const getWhatsAppThread = async (id) => http.get(`/api/subscribers/${id}/whatsapp`, whatsAppOptions);

export const sendWhatsAppReply = async (id, body) => http.post(`/api/subscribers/${id}/whatsapp/reply`, { body }, whatsAppOptions);

export const getWhatsAppChannels = async () => http.get('/api/whatsapp/channels', whatsAppOptions);

export const getWhatsAppChannelPosts = async () => http.get('/api/whatsapp/channel-posts', whatsAppOptions);

export const createWhatsAppChannelPost = async (data) => http.post('/api/whatsapp/channel-posts', data, whatsAppOptions);

export const updateWhatsAppChannelPost = async (id, data) => http.put(`/api/whatsapp/channel-posts/${id}`, data, whatsAppOptions);

export const deleteWhatsAppChannelPost = async (id) => http.delete(`/api/whatsapp/channel-posts/${id}`, whatsAppOptions);

export const retryWhatsAppChannelPost = async (id) => http.post(`/api/whatsapp/channel-posts/${id}/retry`, {}, whatsAppOptions);

export const getTextMessagingSettings = async () => http.get(
  '/api/settings/text-messaging',
  { disableToast: true },
);

export const updateTextMessagingSettings = async (data) => http.put(
  '/api/settings/text-messaging',
  data,
  { disableToast: true },
);

export const testTextMessagingSettings = async (data) => http.post(
  '/api/settings/text-messaging/test',
  data,
  { disableToast: true },
);

export const getLogs = async () => http.get(
  '/api/logs',
  { loading: models.logs, camelCase: false },
);

export const getLang = async (lang) => http.get(
  `/api/lang/${lang}`,
  { loading: models.lang, camelCase: false },
);

export const logout = async () => {
  pb.authStore.clear();
};

export const deleteGCCampaignAnalytics = async (typ, beforeDate) => http.delete(
  `/api/maintenance/analytics/${typ}`,
  {
    loading: models.maintenance,
    params: { before_date: toUTCISOString(beforeDate) || beforeDate },
  },
);

export const deleteGCSubscribers = async (typ) => http.delete(
  `/api/maintenance/subscribers/${typ}`,
  { loading: models.maintenance },
);

export const deleteGCSubscriptions = async (beforeDate) => http.delete(
  '/api/maintenance/subscriptions/unconfirmed',
  {
    loading: models.maintenance,
    params: { before_date: toUTCISOString(beforeDate) || beforeDate },
  },
);

// Users.
export const getUsers = () => http.get(
  '/api/users',
  {
    loading: models.users,
    store: models.users,
  },
);

export const queryUsers = () => http.get(
  '/api/users',
  {
    loading: models.users,
    store: models.users,
  },
);

export const getUser = async (idOrRecordId) => http.get(
  `/api/users/${idOrRecordId}`,
  { loading: models.users },
);

export const createUser = (data) => http.post(
  '/api/users',
  data,
  { loading: models.users },
);

export const updateUser = (data) => http.put(
  `/api/users/${data.id}`,
  data,
  { loading: models.users },
);

export const deleteUser = (idOrRecordId) => http.delete(
  `/api/users/${idOrRecordId}`,
  { loading: models.users },
);

export const getUserProfile = () => Promise.resolve(getStoredUserProfile());

export const refreshUserProfile = () => http.get(
  '/api/profile',
  { loading: models.users, store: models.profile },
).then((profile) => syncAuthProfile(profile));

export const updateUserProfile = (data) => http.put(
  '/api/profile',
  data,
  { loading: models.users, store: models.profile },
).then((profile) => syncAuthProfile(profile));

export const getUserRoles = async () => http.get(
  '/api/roles/users',
  { loading: models.userRoles, store: models.userRoles },
);

export const getListRoles = async () => http.get(
  '/api/roles/lists',
  { loading: models.listRoles, store: models.listRoles },
);

export const createUserRole = (data) => http.post(
  '/api/roles/users',
  data,
  { loading: models.userRoles },
);

export const createListRole = (data) => http.post(
  '/api/roles/lists',
  data,
  { loading: models.listRoles },
);

export const updateUserRole = (data) => http.put(
  `/api/roles/users/${data.id}`,
  data,
  { loading: models.userRoles },
);

export const updateListRole = (data) => http.put(
  `/api/roles/lists/${data.id}`,
  data,
  { loading: models.userRoles },
);

export const deleteRole = (id) => http.delete(
  `/api/roles/${id}`,
  { loading: models.userRoles },
);

// TOTP 2FA APIs
export const getTOTPQR = (id) => http.get(
  `/api/users/${id}/twofa/totp`,
  { camelCase: true },
);

export const enableTOTP = (id, data) => http.put(
  `/api/users/${id}/twofa`,
  data,
);

export const disableTOTP = (id, data) => http.delete(
  `/api/users/${id}/twofa`,
  { data },
);

export const getInboundEmailInbox = (params) => http.get(
  '/api/inbound-emails',
  { params },
);

export const getInboundEmailByID = (id) => http.get(
  `/api/inbound-emails/${id}`,
);

export const updateInboundEmailSpamStatus = (id, status) => http.put(
  `/api/inbound-emails/${id}/spam`,
  { status },
);

export const getInboundSpamRules = (params) => http.get(
  '/api/inbound-email-spam-rules',
  { params },
);

export const deleteInboundSpamRule = (id) => http.delete(
  `/api/inbound-email-spam-rules/${id}`,
);

export const deleteGCSpamInboundEmails = () => http.delete(
  '/api/maintenance/inbound-emails/spam',
);

// CRM. These show their own errors, because most are shown next to the control that
// caused them.
const crmOptions = { disableToast: true };

export const getContactProfile = async (id) => http.get(`/api/subscribers/${id}/profile`, crmOptions);

export const updateContactProfile = async (id, data) => http.put(`/api/subscribers/${id}/profile`, data, crmOptions);

export const getCRMAssignees = async () => http.get('/api/crm/assignees', crmOptions);

export const getBoards = async () => http.get('/api/boards', crmOptions);

export const getBoard = async (board) => http.get(`/api/boards/${board}`, crmOptions);

export const createBoard = async (data) => http.post('/api/boards', data, crmOptions);

export const updateBoard = async (board, data) => http.put(`/api/boards/${board}`, data, crmOptions);

export const deleteBoard = async (board) => http.delete(`/api/boards/${board}`, crmOptions);

export const createBoardStage = async (board, data) => http.post(`/api/boards/${board}/stages`, data, crmOptions);

export const updateBoardStage = async (board, stage, data) => http.put(`/api/boards/${board}/stages/${stage}`, data, crmOptions);

export const reorderBoardStages = async (board, stages) => http.put(`/api/boards/${board}/stages/order`, { stages }, crmOptions);

export const deleteBoardStage = async (board, stage, moveTo) => http.delete(`/api/boards/${board}/stages/${stage}`, { ...crmOptions, params: moveTo ? { move_to: moveTo } : {} });

export const addBoardCards = async (board, subscribers, stage) => http.post(`/api/boards/${board}/cards`, { subscribers, stage }, crmOptions);

export const moveBoardCard = async (board, subscriber, data) => http.put(`/api/boards/${board}/cards/${subscriber}`, data, crmOptions);

export const removeBoardCard = async (board, subscriber) => http.delete(`/api/boards/${board}/cards/${subscriber}`, crmOptions);

export const getContactBoards = async (id) => http.get(`/api/subscribers/${id}/boards`, crmOptions);

export const getContactNotes = async (id) => http.get(`/api/subscribers/${id}/notes`, crmOptions);

export const createContactNote = async (id, body) => http.post(`/api/subscribers/${id}/notes`, { body }, crmOptions);

export const updateContactNote = async (id, noteId, data) => http.put(`/api/subscribers/${id}/notes/${noteId}`, data, crmOptions);

export const deleteContactNote = async (id, noteId) => http.delete(`/api/subscribers/${id}/notes/${noteId}`, crmOptions);

export const getContactTasks = async (id) => http.get(`/api/subscribers/${id}/tasks`, crmOptions);

export const getAllContactTasks = async (params) => http.get('/api/crm/tasks', { ...crmOptions, params });

export const createContactTask = async (id, data) => http.post(`/api/subscribers/${id}/tasks`, data, crmOptions);

export const updateContactTask = async (id, taskId, data) => http.put(`/api/subscribers/${id}/tasks/${taskId}`, data, crmOptions);

export const deleteContactTask = async (id, taskId) => http.delete(`/api/subscribers/${id}/tasks/${taskId}`, crmOptions);

export const getConversations = async (params) => http.get('/api/conversations', { ...crmOptions, params });

export const getConversationThread = async (key) => http.get('/api/conversations/thread', { ...crmOptions, params: { key } });

export const markConversationRead = async (key) => http.post('/api/conversations/read', { key }, crmOptions);

export const setConversationClosed = async (key, closed) => http.put('/api/conversations/closed', { key, closed }, crmOptions);

export const sendConversationReply = async (data) => http.post('/api/conversations/reply', data, crmOptions);

export const campaignCalendar = params => http.get('/api/campaign-calendar', { params });
export const moveCampaign = (id, at, revision) => http.put(`/api/campaign-calendar/${id}`, { at, revision });
export const campaignInsights = (id, heatmap = false) => http.get(`/api/campaigns/${id}/insights`, { params: { heatmap } });

export const getCampaignLibrary = () => http.get('/api/campaign-library');
export const getCampaignOrganization = (id, version) => http.get(`/api/campaign-library/${id}`, { params: { version } });
export const organizeCampaign = (id, edit) => http.put(`/api/campaign-library/${id}`, edit);
export const saveCampaignPreset = (data) => http.post('/api/campaign-presets', data);
export const getCampaignPreset = (id) => http.get(`/api/campaign-presets/${id}`);
export const deleteCampaignPreset = (id) => http.delete(`/api/campaign-presets/${id}`);

export const getCampaignReview = id => http.get(`/api/campaign-reviews/${id}`);
export const postCampaignReview = (id, data) => http.post(`/api/campaign-reviews/${id}`, data);

export const campaignInbox = (count = false) => http.get('/api/campaign-inbox', { params: { count }, disableToast: true });
export const markCampaignInbox = (id, token, seen) => http.put('/api/campaign-inbox', { id, token, seen });

export const campaignConversions = id => http.get(`/api/campaigns/${id}/conversions`);

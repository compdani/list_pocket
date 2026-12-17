import { createApp, h, ref } from 'vue';
import { createStore } from 'vuex';
import { createRouter, createMemoryHistory } from 'vue-router';
import vuetify from '../../src/plugins/vuetify';
import Rich from '../../src/components/RichtextEditor.vue';
import Editor from '../../src/components/Editor.vue';
import Variable from '../../src/components/flow/HtmlVariableDialog.vue';
import Compose from '../../src/components/flow/EmailComposeModal.vue';
import Template from '../../src/views/TemplateForm.vue';
import Segments from '../../src/views/Segments.vue';
import CampaignInsights from '../../src/components/CampaignInsights.vue';
import CampaignInbox from '../../src/views/CampaignInbox.vue';
import CampaignCalendar from '../../src/views/CampaignCalendar.vue';
import Campaign from '../../src/views/Campaign.vue';
import en from '../../../i18n/en.json';
import de from '../../../i18n/de.json';
import fixture from './fixture.html?raw';
import { sanitizeHTML } from '../../src/components/richtext/sanitize';

window.sanitize = sanitizeHTML;
window.fixture = fixture;
const mode = location.hash.slice(1);
const data = ref(fixture);
const campaign = { id: 'abc', name: 'Sample', subject: 'Hi', status: 'draft', body: fixture, contentType: 'richtext', lists: [{ id: 'news', name: 'Newsletter' }], media: [], headers: [], sendAt: null, tags: [], attribs: {}, messenger: 'email' };
if (mode === 'manual-winner') Object.assign(campaign, {
  status: 'paused', subjectB: 'Another subject', subjectSettings: { metric: 'manual', percent: 20, hours: 6 },
  subjectTest: { awaiting: true, winner: '', decideAt: '2026-01-01T00:00:00Z', sentA: 10, sentB: 10,
    opensA: 5, opensB: 4, clicksA: 1, clicksB: 3, clicksMeasured: true },
});
window.changes = [];
const previous = { id: 'prev', type: 'regular', status: 'finished', messenger: 'email', name: 'January news' };
const segments = [];
let review = { state: '', required: false, revision: 0 };
const props = () => ({
  ref: 'rich', modelValue: data.value,
  'onUpdate:modelValue': (value) => { data.value = value; window.changes.push(value); },
});
const app = createApp({
  render() {
    switch (mode) {
      case 'compose': return h(Compose, { input: { body: fixture, content_type: 'richtext' } });
      case 'variable': return h(Variable, { ...props(), name: 'HTML' });
      case 'template': return h(Template, { ref: 'template', data: { type: 'tx', editorMode: 'richtext', body: fixture } });
      case 'insights': return h(CampaignInsights, { campaign });
      case 'inbox': return h(CampaignInbox);
      case 'calendar': return h(CampaignCalendar);
      case 'segments': return h(Segments);
      case 'manual-winner':
      case 'new-campaign':
      case 'campaign': return h(Campaign, { key: this.$route.params.id });
      case 'editor': return h(Editor, { modelValue: campaign, contentTypes: { richtext: 'Rich text' } });
      default: return h('div', [h(Rich, props()), h(Rich, { modelValue: '<p>Second</p>' }), h(Rich, { disabled: true, modelValue: 'Locked' })]);
    }
  },
});
const t = (k) => (mode === 'dark' ? de[k] : '') || en[k] || k;
const router = createRouter({ history: createMemoryHistory(), routes: [
  { path: '/campaigns/calendar', name: 'campaignCalendar', component: CampaignCalendar },
  { path: '/campaigns/:id', name: 'campaign', component: Campaign },
  ...['campaigns', 'templates', 'lists', 'list', 'campaignAnalytics', 'settings', 'media', 'subscribers_list'].map((name) => ({ name, path: '/' + name, component: Rich })),
] });
Object.assign(app.config.globalProperties, {
  $t: t, $tc: t, $can: () => true, $canList: () => true, $docsUrl: (v) => v,
  $events: { $on() {}, $off() {}, $emit() {} },
  $utils: new Proxy({ confirm: (message, proceed) => { if (window.confirmDelivery) proceed(); }, formatNumber: String, toast: (error) => { window.message = error; } }, { get: (obj, k) => obj[k] || (() => '') }),
  $api: {
    campaignConversions: async () => [{ goal: 'purchase', currency: 'USD', amountCents: 4500, people: 2, events: 3 }],
    campaignInsights: async (id, map) => window.sendHistory || (map ? {
      html: '<a href="https://heatmap.invalid/0">Read</a><a href="https://heatmap.invalid/0">Again</a><img src="https://example.org/pixel"><script>alert(1)</script>',
      counts: [7],
    } : [{ selected: true, sent: 100, clicks: 10, opens: 30 }, { sent: 100, clicks: 4, opens: 40 }]),
    campaignCalendar: async ({ from, to, compare }) => {
      const date = new Date(to);
      date.setDate(date.getDate() - 3);
      date.setHours(14, 30, 0, 0);
      const item = { id: 'abc', name: 'Summer newsletter', status: 'scheduled', at: window.moved?.at || date.toISOString(),
        movable: true, messenger: 'email', revision: 'version' };
      const reminder = { ...item, id: 'later', name: 'Reminder', shared: 8, followUp: true };
      window.calendarRange = { from, to };
      return compare ? [reminder] : [item, reminder];
    },
    moveCampaign: async (id, at, revision) => { window.moved = { id, at, revision }; },
    changeCampaignStatus: async (id, status, winner) => { window.delivery = { id, status, winner }; },
    createCampaign: async (body) => {
      window.createdCampaign = body;
      return { id: 'abc' };
    },
    ensureSubscriberTags: async () => {}, getSubscriberTagsCatalog: async () => [], estimateCampaignAudience: async ({ preview, review }) => {
      if (review) {
        window.reviewRequest = review;
        return { count: 42, checks: window.reviewChecks || { unsubscribe: true, fieldsChecked: true } };
      }
      if (!preview) return { count: 42 };
      if (preview.fatigue) return { results: [{ name: 'Frequent', address: 'frequent@example.org', emails: 4 }] };
      const address = preview.page === 1 ? 'first@example.org' : 'second@example.org';
      return { results: address.includes(preview.search) ? [{ name: 'Reader', address }] : [], hasMore: preview.page === 1 };
    },
    updateCampaign: async (id, body) => {
      window.savedCampaign = body;
      return { ...campaign, body: body.body, subject: body.subject, attribs: body.attribs };
    },
    searchSourceCampaigns: async () => ({ results: [previous] }),
    campaignInbox: async () => ['pending', 'approved', 'scheduled', 'failure'].map((kind, index) => ({
      kind, name: 'Campaign ' + index, status: index === 3 ? 'paused' : 'draft', id: 'c' + index,
      token: 'token-' + index, seen: index === 1, stamp: '2026-12-18T12:00:00Z',
    })),
    markCampaignInbox: async (id, token, seen) => { window.readItem = { id, token, seen }; },
    getCampaignReview: async () => ({ review: { ...review, canDecide: !!window.reviewer }, events: [] }),
    postCampaignReview: async (id, entry) => {
      window.reviewEntry = entry;
      review = { state: entry.action === 'request' ? 'pending' : 'approved', required: entry.required, revision: review.revision + 1 };
      return { review, events: [{ id: 1, author: 'Alex', action: entry.action, comment: entry.comment, created: new Date().toISOString() }] };
    },
    getCampaignLibrary: async () => ({ presets: [{ id: 7, name: 'Weekly' }], items: [] }),
    getCampaignPreset: async () => ({ subject: 'This week', preheader: 'Highlights', contentType: 'html',
      body: '<p>Fresh news</p>', bodySource: 'Source', altbody: 'Plain text' }),
    getCampaignOrganization: async (id, version) => (version
      ? { subject: 'Last week', preheader: 'Previous preview', body: '<p>Restored text</p>', contentType: 'richtext' }
      : { versions: [{ id: 1, subject: 'Last week', captured: '2026-01-01T00:00:00Z' }] }),
    getAudienceSegments: async () => [...segments],
    updateAudienceSegment: async (id, data) => ({ ...segments.find(s => s.id === id), name: data.name }),
    saveAudienceSegment: async ({ name, rules }) => {
      const segment = { name, id: 'saved', rules: {
        listRecordIds: rules.list_record_ids, includeTags: rules.include_tags, excludeTags: rules.exclude_tags,
        nonOpenerSource: rules.non_opener_source, engagement: rules.engagement, activityRules: rules.activity_rules,
      } };
      segments.push(segment);
      return segment;
    },
    getCampaign: async (id) => id === 'prev' ? previous : campaign, getCampaignTagsCatalog: async () => [], getTemplates: async () => [],
    listPictures: async () => ({ items: [{ id: 'p', file: 'logo.png', tags: ['Brand'] }], totalItems: 1 }),
    uploadPicture: async () => { if (window.fail) throw Error('failed'); return { file: 'logo.png' }; },
    pb: { files: { getURL: () => '/pictures/logo.png' } },
  },
});
if (mode === 'dark') vuetify.theme.change('dark');
app.use(vuetify).use(createStore({ state: { serverConfig: { langs: [], channels: [], privacy: { individual_tracking: true } }, settings: {}, loading: {}, templates: [], lists: { results: [{ id: 'news', name: 'Newsletter' }] }, media: {} } }));
router.push(mode === 'new-campaign' ? '/campaigns/new?list_record_id=news' : '/campaigns/abc#content').then(() => { app.use(router); window.vm = app.mount('#app'); });

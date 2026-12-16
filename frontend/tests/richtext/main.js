import { createApp, h, ref } from 'vue';
import { createStore } from 'vuex';
import { createRouter, createMemoryHistory } from 'vue-router';
import vuetify from '../../src/plugins/vuetify';
import Rich from '../../src/components/RichtextEditor.vue';
import Editor from '../../src/components/Editor.vue';
import Variable from '../../src/components/flow/HtmlVariableDialog.vue';
import Compose from '../../src/components/flow/EmailComposeModal.vue';
import Template from '../../src/views/TemplateForm.vue';
import Campaign from '../../src/views/Campaign.vue';
import en from '../../../i18n/en.json';
import de from '../../../i18n/de.json';
import fixture from './fixture.html?raw';
import { sanitizeHTML } from '../../src/components/richtext/sanitize';

window.sanitize = sanitizeHTML;
window.fixture = fixture;
const mode = location.hash.slice(1);
const data = ref(fixture);
const campaign = { id: 'abc', name: 'Sample', subject: 'Hi', status: 'draft', body: fixture, contentType: 'richtext', lists: [], tags: [], attribs: {}, messenger: 'email' };
window.changes = [];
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
      case 'campaign': return h(Campaign);
      case 'editor': return h(Editor, { modelValue: campaign, contentTypes: { richtext: 'Rich text' } });
      default: return h('div', [h(Rich, props()), h(Rich, { modelValue: '<p>Second</p>' }), h(Rich, { disabled: true, modelValue: 'Locked' })]);
    }
  },
});
const t = (k) => (mode === 'dark' ? de[k] : '') || en[k] || k;
const router = createRouter({ history: createMemoryHistory(), routes: [
  { path: '/campaigns/:id', name: 'campaign', component: Campaign },
  ...['campaigns', 'templates', 'lists', 'list', 'campaignAnalytics', 'settings', 'media', 'subscribers_list'].map((name) => ({ name, path: '/' + name, component: Rich })),
] });
Object.assign(app.config.globalProperties, {
  $t: t, $tc: t, $can: () => true, $canList: () => true, $docsUrl: (v) => v,
  $events: { $on() {}, $off() {}, $emit() {} },
  $utils: new Proxy({ toast: (error) => { window.message = error; } }, { get: (obj, k) => obj[k] || (() => '') }),
  $api: {
    getCampaign: async () => campaign, getCampaignTagsCatalog: async () => [], getTemplates: async () => [],
    listPictures: async () => ({ items: [{ id: 'p', file: 'logo.png', tags: ['Brand'] }], totalItems: 1 }),
    uploadPicture: async () => { if (window.fail) throw Error('failed'); return { file: 'logo.png' }; },
    pb: { files: { getURL: () => '/pictures/logo.png' } },
  },
});
if (mode === 'dark') vuetify.theme.change('dark');
app.use(vuetify).use(createStore({ state: { serverConfig: { langs: [], channels: [] }, settings: {}, loading: {}, templates: [], lists: { results: [] }, media: {} } }));
router.push('/campaigns/abc#content').then(() => { app.use(router); window.vm = app.mount('#app'); });

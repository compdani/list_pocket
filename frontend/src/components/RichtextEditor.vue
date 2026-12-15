<template>
  <div class="richtext-editor" v-if="isRichtextReady">
    <tiny-mce v-model="internalEditorValue" :disabled="disabled" :init="richtextConf" license-key="gpl" />

    <!-- Source code editor modal -->
    <v-dialog v-model="isRichtextSourceVisible" max-width="1200">
      <v-card>
        <v-card-text class="pt-0 preview">
          <code-editor lang="html" v-model="richTextSourceBody" key="richtext-source" />
        </v-card-text>
        <v-card-actions class="justify-end">
          <v-btn @click="onFormatRichtextHTML" variant="text">
            {{ $t('campaigns.formatHTML') }}
          </v-btn>
          <v-btn @click="() => { this.isRichtextSourceVisible = false; }" variant="text">
            {{ $t('globals.buttons.close') }}
          </v-btn>
          <v-btn @click="onSaveRichTextSource" color="primary">
            {{ $t('globals.buttons.save') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- Insert HTML snippet modal -->
    <v-dialog v-model="isInsertHTMLVisible" max-width="750">
      <v-card>
        <v-card-text class="pt-0 preview">
          <code-editor lang="html" v-model="insertHTMLSnippet" key="richtext-snippet" />
        </v-card-text>
        <v-card-actions class="justify-end">
          <v-btn @click="onFormatRichtextHTMLSnippet" variant="text">
            {{ $t('campaigns.formatHTML') }}
          </v-btn>
          <v-btn @click="() => { this.isInsertHTMLVisible = false; }" variant="text">
            {{ $t('globals.buttons.close') }}
          </v-btn>
          <v-btn @click="onInsertHTML" color="primary">
            {{ $t('globals.buttons.insert') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- image picker modal -->
    <v-dialog v-model="isMediaVisible" max-width="900">
      <v-card>
        <v-card-text class="pt-0">
          <media
            v-if="isMediaVisible"
            is-modal
            type="pictures"
            @selected="onMediaSelect"
            @close="isMediaVisible = false"
          />
        </v-card-text>
      </v-card>
    </v-dialog>
  </div>
</template>

<script>
import { defineAsyncComponent } from 'vue';
import { mapState } from 'vuex';

import TinyMce from '@tinymce/tinymce-vue';
import 'tinymce/skins/ui/oxide/skin.css';

import { colors, uris } from '../constants';

const Media = defineAsyncComponent(() => import('../views/Media.vue'));
// Only needed once the HTML source / snippet dialogs open.
const CodeEditor = defineAsyncComponent(() => import('./CodeEditor.vue'));

let tinyMceLoader;
const GO_TEMPLATE_PATTERN = /\{\{[\s\S]*?\}\}/g;

function encodeGoTemplates(html = '') {
  return String(html).replace(GO_TEMPLATE_PATTERN, (match) => (
    match
      .replace(/\{/g, '&#123;')
      .replace(/\}/g, '&#125;')
  ));
}

function decodeGoTemplates(html = '') {
  return String(html)
    .replace(/&#123;|&lbrace;/g, '{')
    .replace(/&#125;|&rbrace;/g, '}');
}

function loadTinyMceRuntime() {
  if (!tinyMceLoader) {
    tinyMceLoader = (async () => {
      const { default: tinymce } = await import('tinymce/tinymce');
      if (typeof window !== 'undefined') {
        window.tinymce = tinymce;
      }
      if (typeof globalThis !== 'undefined') {
        globalThis.tinymce = tinymce;
      }

      await Promise.all([
        import('tinymce/models/dom'),
        import('tinymce/icons/default'),
        import('tinymce/themes/silver'),
        import('tinymce/plugins/anchor'),
        import('tinymce/plugins/autolink'),
        import('tinymce/plugins/autoresize'),
        import('tinymce/plugins/charmap'),
        import('tinymce/plugins/emoticons'),
        import('tinymce/plugins/emoticons/js/emojis'),
        import('tinymce/plugins/fullscreen'),
        import('tinymce/plugins/help'),
        import('tinymce/plugins/image'),
        import('tinymce/plugins/link'),
        import('tinymce/plugins/lists'),
        import('tinymce/plugins/searchreplace'),
        import('tinymce/plugins/table'),
        import('tinymce/plugins/visualblocks'),
        import('tinymce/plugins/visualchars'),
        import('tinymce/plugins/wordcount'),
      ]);

      return tinymce;
    })();
  }

  return tinyMceLoader;
}

// Map of app language codes (i18n/*.json) to TinyMCE 8 language pack files in
// public/static/tinymce/lang. Languages without a pack fall back to English.
const LANGS = {
  bg: 'bg-BG',
  ca: 'ca',
  'cs-cz': 'cs',
  cy: 'cy',
  da: 'da',
  de: 'de',
  el: 'el',
  eo: 'eo',
  es: 'es',
  fi: 'fi',
  fr: 'fr-FR',
  'fr-CA': 'fr-FR',
  he: 'he-IL',
  hu: 'hu-HU',
  it: 'it',
  jp: 'ja',
  ko: 'ko-KR',
  nl: 'nl',
  no: 'nb-NO',
  pl: 'pl',
  pt: 'pt-PT',
  'pt-BR': 'pt-BR',
  ro: 'ro',
  ru: 'ru',
  se: 'sv-SE',
  sk: 'sk',
  sl: 'sl-SI',
  tr: 'tr',
  uk: 'uk',
  vi: 'vi',
  'zh-CN': 'zh-CN',
  'zh-TW': 'zh-TW',
};

export default {
  components: {
    Media,
    'tiny-mce': TinyMce,
    'code-editor': CodeEditor,
  },

  emits: ['update:modelValue'],

  props: {
    disabled: { type: Boolean, default: false },
    preserveGoTemplate: { type: Boolean, default: false },
    // Fills its container, where the page's default is to grow with the content.
    fill: { type: Boolean, default: false },
    modelValue: {
      type: String,
      default: '',
    },
  },

  data() {
    return {
      isPreviewing: false,
      isMediaVisible: false,
      isReady: false,
      isRichtextReady: false,
      isRichtextSourceVisible: false,
      isInsertHTMLVisible: false,
      insertHTMLSnippet: '',
      isTrackLink: false,
      richtextConf: {},
      richTextSourceBody: '',
      contentType: '',
      internalEditorValue: '',
      isSyncingEditorValue: false,
      lastEmittedModelValue: null,
    };
  },

  methods: {
    focus() { this.editor?.focus(); },

    getAssistantSelection() { return this.editor?.selection?.getContent({ format: 'html' }) || ''; },
    encodeEditorValue(value) {
      return this.preserveGoTemplate ? encodeGoTemplates(value) : value;
    },

    decodeEditorValue(value) {
      return this.preserveGoTemplate ? decodeGoTemplates(value) : value;
    },

    syncInternalValueFromModel() {
      const incomingModelValue = String(this.modelValue || '');
      if (this.lastEmittedModelValue !== null && incomingModelValue === this.lastEmittedModelValue) {
        this.lastEmittedModelValue = null;
        return;
      }
      const decodedInternalValue = this.decodeEditorValue(this.internalEditorValue || '');
      if (decodedInternalValue === incomingModelValue) {
        return;
      }
      const encodedValue = this.encodeEditorValue(this.modelValue || '');
      if (encodedValue === this.internalEditorValue) {
        return;
      }
      this.isSyncingEditorValue = true;
      this.internalEditorValue = encodedValue;
      this.$nextTick(() => {
        this.isSyncingEditorValue = false;
      });
    },

    async initRichtextEditor() {
      await loadTinyMceRuntime();
      const { lang } = this.serverConfig;

      this.richtextConf = {
        init_instance_callback: () => { this.isReady = true; },
        urlconverter_callback: this.onEditorURLConvert,

        setup: (editor) => {
          // Keep this component's own instance: tinymce.activeEditor is whichever
          // editor was focused last, which is wrong when two are mounted.
          this.editor = editor;
          editor.addShortcut('ctrl+s', 'Save content', () => {
            this.$events.$emit('campaign.update', {});
          });
          editor.addShortcut('f9', 'Preview', () => {
            this.$events.$emit('campaign.preview', {});
          });

          editor.on('init', () => {
            editor.focus();
          });

          // Custom HTML editor.
          editor.ui.registry.addButton('html', {
            icon: 'sourcecode',
            tooltip: 'Source code',
            onAction: this.onRichtextViewSource,
          });

          editor.ui.registry.addButton('insert-html', {
            icon: 'code-sample',
            tooltip: 'Insert HTML',
            onAction: this.onOpenInsertHTML,
          });

          editor.on('CloseWindow', () => {
            editor.selection.getNode().scrollIntoView(false);
          });
        },

        license_key: 'gpl',
        promotion: false,
        browser_spellcheck: true,
        min_height: this.fill ? 300 : 500,
        ...(this.fill ? { height: '100%' } : {}),
        toolbar_sticky: !this.fill,
        entity_encoding: 'raw',
        convert_urls: true,
        verify_html: !this.preserveGoTemplate,
        extended_valid_elements: this.preserveGoTemplate ? '*[*]' : undefined,
        plugins: [
          'anchor', ...(this.fill ? [] : ['autoresize']), 'autolink', 'charmap', 'emoticons', 'fullscreen',
          'help', 'image', 'link', 'lists', 'searchreplace',
          'table', 'visualblocks', 'visualchars', 'wordcount',
        ],
        toolbar: `undo redo | blocks styles fontsize |
                  bold italic underline strikethrough forecolor backcolor subscript superscript |
                  alignleft aligncenter alignright alignjustify |
                  bullist numlist table image insert-html | outdent indent | link removeformat |
                  html fullscreen help`,
        base_url: `${uris.static}/tinymce`,
        font_size_formats: '10px 11px 12px 14px 15px 16px 18px 24px 36px',
        skin: false,
        content_css: false,
        content_style: `
          body { font-family: 'Inter', sans-serif; font-size: 15px; }
          img { max-width: 100%; }
          img.img-float-left { float: left; margin: 0 1em 1em 0; }
          img.img-float-right { float: right; margin: 0 0 1em 1em; }
          a { color: ${colors.primary}; }
          table, td { border-color: #ccc;}
        `,

        language: LANGS[lang] || null,
        language_url: LANGS[lang] ? `${uris.static}/tinymce/lang/${LANGS[lang]}.js` : null,

        image_advtab: true,
        image_class_list: [
          { title: 'None', value: '' },
          { title: 'Float left', value: 'img-float-left' },
          { title: 'Float right', value: 'img-float-right' },
        ],

        file_picker_types: 'image',
        file_picker_callback: (callback) => {
          this.isMediaVisible = true;
          this.imageCallack = callback;
        },
      };

      this.isRichtextReady = true;
    },

    onEditorURLConvert(url) {
      let u = url;
      // Only http(s) links can be tracked; mailto:, tel:, anchors and template
      // expressions are left alone. Don't append the suffix twice on re-save.
      if (this.isTrackLink && /^https?:\/\//i.test(u) && !u.endsWith('@TrackLink')) {
        u = `${u}@TrackLink`;
      }

      this.isTrackLink = false;
      return u;
    },

    onRichtextViewSource() {
      this.richTextSourceBody = this.decodeEditorValue(this.modelValue);
      this.isRichtextSourceVisible = true;
    },

    onOpenInsertHTML() {
      this.isInsertHTMLVisible = true;
    },

    onInsertHTML() {
      this.isInsertHTMLVisible = false;
      this.editor?.execCommand('mceInsertContent', false, this.encodeEditorValue(this.insertHTMLSnippet));
      this.insertHTMLSnippet = '';
    },

    async onFormatRichtextHTML() {
      this.richTextSourceBody = await this.beautifyHTML(this.richTextSourceBody);
    },

    async onFormatRichtextHTMLSnippet() {
      this.insertHTMLSnippet = await this.beautifyHTML(this.insertHTMLSnippet);
    },

    onSaveRichTextSource() {
      const decoded = this.decodeEditorValue(this.richTextSourceBody);
      const encoded = this.encodeEditorValue(decoded);
      this.isSyncingEditorValue = true;
      this.internalEditorValue = encoded;
      this.lastEmittedModelValue = decoded;
      this.$emit('update:modelValue', decoded);
      this.editor?.setContent(encoded);
      this.$nextTick(() => {
        this.isSyncingEditorValue = false;
      });
      this.richTextSourceBody = '';
      this.isRichtextSourceVisible = false;
    },

    onMediaSelect(media) {
      this.imageCallack(media.url);
      this.isMediaVisible = false;
    },

    async beautifyHTML(str) {
      // Pad all tags with linebreaks.
      let s = this.trimLines(str.replace(/(<(?!(\/)?a|span)([^>]+)>)/ig, '\n$1\n'), true);
      // Remove extra linebreaks.
      s = s.replace(/\n+/g, '\n');

      try {
        // js-beautify is only fetched when someone formats HTML.
        const { html } = await import('js-beautify');
        s = html(s).trim();
      } catch (error) {
        // eslint-disable-next-line no-console
        console.log('error formatting HTML', error);
      }

      return s;
    },

    trimLines(str, removeEmptyLines) {
      const out = str.split('\n');
      for (let i = 0; i < out.length; i += 1) {
        const line = out[i].trim();
        if (removeEmptyLines) {
          out[i] = line;
        } else if (line === '') {
          out[i] = '';
        }
      }

      return out.join('\n').replace(/\n\s*\n\s*\n/g, '\n\n');
    },
  },

  mounted() {
    this.syncInternalValueFromModel();
    void this.initRichtextEditor();
  },

  computed: {
    ...mapState(['serverConfig']),
  },

  watch: {
    modelValue() {
      this.syncInternalValueFromModel();
    },

    internalEditorValue(newValue) {
      if (this.isSyncingEditorValue) {
        return;
      }
      const decodedNext = this.decodeEditorValue(newValue);
      const decodedCurrent = this.decodeEditorValue(this.modelValue || '');
      if (decodedNext === decodedCurrent) {
        return;
      }
      this.lastEmittedModelValue = decodedNext;
      this.$emit('update:modelValue', decodedNext);
    },
  },
};
</script>

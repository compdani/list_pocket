<template>
  <div class="richtext-editor" :class="{ 'richtext-fill': fill }">
    <div ref="host" class="richtext-host" />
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
import './richtext/editor.js';
import './richtext/richtext.css';
import toolbar from './richtext/toolbar.html?raw';
import sprite from './richtext/icons.svg?no-inline';
import { sanitizeHTML, decodeGoTemplates, restoreTableActions } from './richtext/sanitize.js';

let sequence = 0;
const escapeLabel = (text) => String(text).replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;');

export default {
  components: {
    Media: defineAsyncComponent(() => import('../views/Media.vue')),
    CodeEditor: defineAsyncComponent(() => import('./CodeEditor.vue')),
  },
  emits: ['update:modelValue'],
  props: {
    disabled: Boolean,
    preserveGoTemplate: Boolean,
    fill: Boolean,
    modelValue: { type: String, default: '' },
  },
  data() {
    return {
      isRichtextSourceVisible: false, isInsertHTMLVisible: false, isMediaVisible: false,
      richTextSourceBody: '', insertHTMLSnippet: '',
    };
  },
  mounted() { this.mountEditor(); },
  beforeUnmount() { this.element?.remove(); },
  watch: {
    disabled() { this.mountEditor(); },
    modelValue(value) {
      if (value !== this.current) this.load(value);
    },
    isMediaVisible(open) {
      if (!open) {
        this.resumeImage?.(this.pickedURL);
        this.resumeImage = null;
        this.pickedURL = null;
      }
    },
  },
  methods: {
    mountEditor() {
      const root = document.createElement('richtext-editor');
      const prefix = 'lp' + (++sequence) + '-';
      root.innerHTML = toolbar.replace(/(id|popovertarget)="rte-/g, '$1="' + prefix + 'rte-')
        .replaceAll('__sprite__', sprite)
        .replace(/\[\[([\w.]+)\]\]/g, (_, key) => escapeLabel(this.$t(key)));
      root.translateLabel = (...args) => this.$t(...args);
      root.plural = (...args) => this.$tc(...args);
      root.toggleAttribute('disabled', this.disabled);
      root.openCode = (cmd) => {
        if (cmd === 'source') {
          this.richTextSourceBody = this.current;
          this.isRichtextSourceVisible = true;
        } else {
          this.insertHTMLSnippet = '';
          this.isInsertHTMLVisible = true;
        }
      };
      root.browse = (resume) => {
        this.resumeImage = resume;
        this.isMediaVisible = true;
      };
      root.upload = async (blob) => {
        const file = blob.name ? blob : new File([blob], 'paste.' + blob.type.split('/')[1], { type: blob.type });
        const record = await this.$api.uploadPicture(file);
        return this.$api.pb.files.getURL(record, Array.isArray(record.file) ? record.file[0] : record.file);
      };
      root.uploadError = (error) => this.$utils.toast(error.message, 'is-danger');
      this.element = root;
      this.$refs.host.replaceChildren(root);
      this.load(this.modelValue);
      root.addEventListener('input', (event) => {
        if (event.target !== root || this.disabled || root.value === this.snapshot) return;
        this.snapshot = root.value;
        // Keep a full email's document shell when editing its visible body.
        const shell = /<body(?:\s|>)/i.test(this.current) && !/<\/body>/i.test(this.current)
          ? sanitizeHTML(this.current) : this.current;
        const html = /<body(?:\s|>)/i.test(shell)
          ? shell.replace(/(<body[^>]*>)[\s\S]*?(<\/body>)/i, (_, start, end) => start + this.snapshot + end)
          : this.snapshot;
        this.current = sanitizeHTML(html);
        this.$emit('update:modelValue', this.current);
      });
    },
    load(value) {
      this.current = value || '';
      this.element.value = this.current;
      // Squire normalizes on load. Only emit actual edits, never that normalization.
      this.snapshot = this.element.value;
    },
    focus() { this.element?.editor?.focus(); },
    getAssistantSelection() {
      const range = this.element?.editor?.getSelection();
      if (!range || range.collapsed || !this.element.content.contains(range.commonAncestorContainer)) return '';
      const holder = document.createElement('div');
      holder.append(range.cloneContents());
      return decodeGoTemplates(restoreTableActions(holder.innerHTML));
    },
    onInsertHTML() {
      this.focus();
      this.element.editor.insertHTML(this.insertHTMLSnippet);
      this.element.sync();
      this.isInsertHTMLVisible = false;
    },
    onSaveRichTextSource() {
      if (this.richTextSourceBody !== this.current) {
        this.load(sanitizeHTML(this.richTextSourceBody));
        this.$emit('update:modelValue', this.current);
      }
      this.isRichtextSourceVisible = false;
    },
    async onFormatRichtextHTML() {
      const { html } = await import('js-beautify');
      this.richTextSourceBody = html(this.richTextSourceBody);
    },
    async onFormatRichtextHTMLSnippet() {
      const { html } = await import('js-beautify');
      this.insertHTMLSnippet = html(this.insertHTMLSnippet);
    },
    onMediaSelect(media) {
      this.pickedURL = media.url;
      this.isMediaVisible = false;
    },
  },
};
</script>

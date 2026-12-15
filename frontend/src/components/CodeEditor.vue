<template>
  <div ref="editor" class="code-editor" />
</template>

<script>
import { markRaw } from 'vue';
import { Compartment, EditorState, Prec } from '@codemirror/state';
import {
  EditorView, keymap, highlightActiveLine, lineNumbers, highlightActiveLineGutter, tooltips,
} from '@codemirror/view';
import { acceptCompletion, autocompletion } from '@codemirror/autocomplete';
import {
  defaultKeymap, history, historyKeymap, indentWithTab,
} from '@codemirror/commands';
import { defaultHighlightStyle, syntaxHighlighting, bracketMatching } from '@codemirror/language';
import { search, searchKeymap, highlightSelectionMatches } from '@codemirror/search';
import { vsCodeLight } from './editor-theme';
import { codeHintPath } from '../utils/codeHintPath.mjs';

// Language packs load on demand, so an editor only pulls in the grammar it
// shows. Each loader resolves to the language extension(s).
const LANGS = {
  html: () => import('@codemirror/lang-html').then((m) => [m.html()]),
  css: () => import('@codemirror/lang-css').then((m) => [m.css()]),
  javascript: () => import('@codemirror/lang-javascript').then((m) => [m.javascript()]),
  json: () => import('@codemirror/lang-json').then((m) => [m.json()]),
  markdown: () => import('@codemirror/lang-markdown').then((m) => [m.markdown()]),
};

export default {
  emits: ['update:modelValue', 'blur'],

  props: {
    modelValue: { type: String, default: '' },
    lang: { type: String, default: 'html' },
    disabled: Boolean,
    autofocus: { type: Boolean, default: true },
    // For JavaScript: takes a property path ([] for globals) and returns CodeMirror completions.
    completions: { type: Function, default: null },
  },

  data() {
    return {
      data: '',
      editor: null,
    };
  },

  created() {
    // Not reactive: CodeMirror's objects must not be proxied.
    this.language = new Compartment();
    this.focusTimer = null;
    this.unmounted = false;
  },

  methods: {
    async loadLanguage() {
      const load = LANGS[this.lang] || LANGS.html;
      const extensions = await load();

      if (this.completions && this.lang === 'javascript') {
        const { localCompletionSource } = await import('@codemirror/lang-javascript');
        const source = (context) => {
          const at = codeHintPath(context);
          const options = at ? this.completions(at.path) : [];
          if (!options.length) return null;
          return { from: context.pos - at.name.length, options, validFor: /^[\w$]*$/ };
        };
        extensions.push(
          // Replaces the language's own list, which has things such as import that may not apply.
          autocompletion({ override: [source, localCompletionSource] }),
          // Inside a panel the popup would be clipped, so it hangs off the page instead.
          tooltips({ parent: document.body }),
          Prec.high(keymap.of([{ key: 'Tab', run: acceptCompletion }])),
        );
      }

      if (this.unmounted || !this.editor) return;
      this.editor.dispatch({ effects: this.language.reconfigure(extensions) });
    },

    getAssistantSelection() {
      const state = this.editor?.state;
      if (!state) return '';
      const { from, to } = state.selection.main;
      return state.doc.sliceString(from, to);
    },
  },

  mounted() {
    const onUpdate = EditorView.updateListener.of((update) => {
      if (update.docChanged) {
        this.$emit('update:modelValue', update.state.doc.toString());
      }
    });
    const onBlur = EditorView.domEventHandlers({
      blur: () => { this.$emit('blur'); },
    });

    // Prepare the full config.
    const stateCfg = EditorState.create({
      // Initial value.
      doc: this.modelValue,

      extensions: [
        EditorView.baseTheme({}),
        // Filled in once the language pack has loaded.
        this.language.of([]),
        history(),
        highlightActiveLine(),
        bracketMatching(),
        highlightSelectionMatches(),
        lineNumbers(),
        highlightActiveLineGutter(),
        keymap.of([...defaultKeymap, ...historyKeymap, ...searchKeymap, indentWithTab]),

        // Readonly?
        EditorState.readOnly.of(this.disabled),
        EditorView.editable.of(!this.disabled),

        // Syntax highlighting and theme.
        syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
        EditorView.lineWrapping,

        vsCodeLight,

        search({
          top: true, // Places the search panel at the top of the editor
        }),

        // On content change.
        onUpdate,
        onBlur,
      ],
    });

    // Create the editor.
    this.editor = markRaw(new EditorView({
      state: stateCfg,
      parent: this.$refs.editor,
    }));

    this.loadLanguage();

    if (this.autofocus) {
      this.$nextTick(() => {
        this.focusTimer = window.setTimeout(() => {
          this.focusTimer = null;
          this.editor?.focus();
        }, 100);
      });
    }
  },

  beforeUnmount() {
    this.unmounted = true;
    if (this.focusTimer) {
      window.clearTimeout(this.focusTimer);
      this.focusTimer = null;
    }
    if (this.editor) {
      this.editor.destroy();
      this.editor = null;
    }
  },

  watch: {
    modelValue(val) {
      if (!this.editor) {
        return;
      }

      // Typing comes back here as the same text; only replace the document for outside changes.
      const next = val ?? '';
      if (next === this.editor.state.doc.toString()) {
        return;
      }

      this.editor.dispatch({
        changes: { from: 0, to: this.editor.state.doc.length, insert: next },
      });
    },
  },
};
</script>

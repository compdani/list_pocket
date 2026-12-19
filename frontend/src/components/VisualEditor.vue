<template>
  <div class="visual-editor-wrapper">
    <iframe
      ref="visualEditor"
      id="visual-editor"
      class="visual-editor email-builder-container"
      title="Visual email editor"
    />

    <!-- image picker -->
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

const Media = defineAsyncComponent(() => import('../views/Media.vue'));

export default {
  components: {
    Media,
  },

  props: {
    source: { type: String, default: '' },
    height: { type: String, default: 'auto' },
  },

  data() {
    return {
      isMediaVisible: false,
    };
  },

  methods: {
    getAssistantSelection() { return this.$refs.visualEditor?.contentWindow?.getSelection()?.toString() || ''; },
    loadScript() {
      return new Promise((resolve, reject) => {
        const iframe = this.$refs.visualEditor;
        if (iframe.contentWindow.EmailBuilder) {
          resolve();
          return;
        }

        const script = document.createElement('script');
        script.id = 'email-builder-script';
        script.src = '/admin/static/email-builder/email-builder.umd.js';
        script.onload = () => {
          resolve();
        };
        script.onerror = reject;

        // Append script to iframe's head
        iframe.contentDocument.head.appendChild(script);
      });
    },

    render(source) {
      const iframe = this.$refs.visualEditor;

      // If the editor is not-rendered, render it the first time. This can happen
      // on first loads and importing an email template via render().
      const em = iframe.contentWindow.EmailBuilder;
      if (!em || !em.isRendered('visual-editor-container')) {
        iframe.contentWindow.EmailBuilder.render('visual-editor-container', {
          data: {},
          onChange: (data, body) => {
            // Hack to fix quotes in Go {{ templating }} in the HTML body.
            const tpl = body.replace(/\{\{[^}]*\}\}/g, (match) => match.replace(/&quot;/g, '"'));
            this.$emit('change', { source: JSON.stringify(data), body: tpl });
          },
        });
      }

      if (!source) {
        return;
      }

      // setDocument() will trigger onChange() that produces both bodySource and body (HTML).
      // On init, the `data: source` above sets the content in the editor, but doesn't trigger
      // onChange(), which is required to set the source+HTML state in the parent for preview to work.
      // Couldn't figure out if there was an on load/on init event etc. in email-builder, so brute force it
      // with a timer.
      // Up to 10 attempts, 100ms apart; cleared on unmount.
      let n = 0;
      window.clearInterval(this.initTimer);
      this.initTimer = window.setInterval(() => {
        const container = iframe.contentWindow?.document.getElementById('visual-editor-container');
        if (container && container.hasChildNodes()) {
          em.resetDocument(source);
          window.clearInterval(this.initTimer);
          this.initTimer = null;
          return;
        }

        n += 1;
        if (n >= 10) {
          window.clearInterval(this.initTimer);
          this.initTimer = null;
        }
      }, 100);
    },

    // Inject media URL into the image URL input field in the visual editor sidebar.
    onMediaSelect(media) {
      const iframe = this.$refs.visualEditor;
      const input = iframe.contentDocument.querySelector('.image-url input');
      if (input) {
        const nativeInputValueSetter = Object.getOwnPropertyDescriptor(
          window.HTMLInputElement.prototype,
          'value',
        ).set;
        nativeInputValueSetter.call(input, media.url);

        const inputEvent = new Event('input', { bubbles: true });
        input.dispatchEvent(inputEvent);
      }

      this.isMediaVisible = false;
    },

    // Observe DOM changes in the iframe to inject media selector
    // into the image URL input fields.
    onSidebarMount(msg) {
      if (!msg.data) {
        return;
      }

      if (msg.data === 'visualeditor.select-media') {
        this.isMediaVisible = true;
      }
    },
  },

  mounted() {
    // Initialize iframe content
    const iframe = this.$refs.visualEditor;
    iframe.style.height = this.height;

    // Set basic iframe HTML structure
    iframe.srcdoc = `
      <!DOCTYPE html>
      <html>
        <head>
          <style>
            html, body { margin: 0; padding: 0; width: 100%; height: 100%; overflow: hidden; }
            #visual-editor-container { width: 100%; height: 100%; }
          </style>
        </head>
        <body>
          <div id="visual-editor-container"></div>
        </body>
      </html>
    `;

    iframe.onload = () => {
      this.loadScript().then(() => {
        let source = null;
        if (this.$props.source) {
          source = JSON.parse(this.$props.source);
        }

        this.render(source);
      }).catch((error) => {
        /* eslint-disable-next-line no-console */
        console.error('Failed to load email-builder script:', error);
      });
    };

    window.addEventListener('message', this.onSidebarMount, false);
  },

  unmounted() {
    window.clearInterval(this.initTimer);
    this.initTimer = null;
    window.removeEventListener('message', this.onSidebarMount, false);
  },
};
</script>

<style lang="css">
.visual-editor-wrapper {
  width: 100%;
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  height: 100%;
  max-width: 100vw;
}

#visual-editor {
  position: relative;
  border: none;
  width: 100%;
  height: 100%;
  min-height: 420px;
}
</style>

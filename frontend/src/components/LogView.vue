<template>
  <div class="log-view">
    <v-progress-linear v-if="loading" indeterminate />
    <div class="lines" ref="lines">
      <span
        v-for="(line, i) in parsedLines"
        :key="i"
        class="line"
      >
        <span class="timestamp">{{ line.timestamp }}&nbsp;</span>
        <span v-if="line.file !== '*'" class="file">{{ line.file }}:&nbsp;</span>
        <span class="log-message">{{ line.message }}</span>
      </span>
    </div>
  </div>
</template>

<script>
// Regexp for splitting log lines in the following format to
// [timestamp] [file] [message].
// 2021/05/01 00:00:00:00 init.go:99: reading config: config.toml
const reFormatLine = /^([0-9\s:/]+\.[0-9]{6}) (.+?\.go:[0-9]+|\*):\s(.+)$/;

export default {
  name: 'LogView',

  props: {
    loading: Boolean,
    lines: {
      type: Array,
      default: () => [],
    },
  },

  computed: {
    // Parse once per lines change instead of filter + regex on every render.
    parsedLines() {
      return this.lines.filter(Boolean).map((l) => this.splitLine(l));
    },
  },

  methods: {
    splitLine: (l) => {
      const parts = l.split(reFormatLine);
      if (parts.length !== 5) {
        return {
          timestamp: '',
          file: '',
          message: l,
        };
      }

      return {
        timestamp: parts[1],
        file: parts[2],
        message: parts[3],
      };
    },

    formatLine: (l) => l.replace(reFormatLine, '<span class="stamp">$1</span> '),
  },

  watch: {
    lines() {
      this.$nextTick(() => {
        this.$refs.lines.scrollTop = this.$refs.lines.scrollHeight;
      });
    },
  },
};
</script>

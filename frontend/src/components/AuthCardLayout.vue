<template>
  <section class="auth-layout">
    <v-container class="auth-container d-flex align-center justify-center">
      <v-card class="auth-card" elevation="0">
        <div class="auth-brand">
          <img :src="logo" alt="listpocket" class="auth-logo" />
          <h1>{{ title }}</h1>
          <p v-if="description" class="auth-description">{{ description }}</p>
        </div>

        <slot />
      </v-card>
    </v-container>
  </section>
</template>

<script setup>
import { computed } from 'vue';
import { useTheme } from 'vuetify';
import logoLight from '@/assets/logo.svg';
import logoDark from '@/assets/logo-dark.svg';

const theme = useTheme();
const logo = computed(() => (theme.current.value.dark ? logoDark : logoLight));

defineProps({
  title: {
    type: String,
    required: true,
  },
  description: {
    type: String,
    default: '',
  },
});
</script>

<style scoped>
.auth-layout {
  position: relative;
  min-height: 100dvh;
  overflow: hidden;
  background: radial-gradient(ellipse at top, rgba(var(--v-theme-primary), .09), transparent 65%),
    rgb(var(--v-theme-background));
}

.auth-container {
  min-height: 100dvh;
  padding-block: 32px;
}

.auth-card {
  position: relative;
  z-index: 1;
  width: min(100%, 460px);
  padding: 32px;
  border-radius: 20px;
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  box-shadow: 0 16px 48px rgba(var(--v-theme-on-surface), 0.08);
}

.auth-brand {
  margin-bottom: 24px;
}

.auth-logo {
  height: 30px;
  margin-bottom: 18px;
}

.auth-brand h1 {
  margin: 0;
  font-size: 1.8rem;
  line-height: 1.1;
}

.auth-description {
  margin: 10px 0 0;
  color: rgba(var(--v-theme-on-surface), 0.7);
  line-height: 1.6;
}

@media (max-width: 600px) {
  .auth-container {
    padding: 24px 16px;
  }

  .auth-card {
    padding: 24px;
    border-radius: 16px;
  }

  .auth-brand h1 {
    font-size: 1.5rem;
    line-height: 1.3;
  }
}
</style>

<template>
  <auth-card-layout :title="$t('users.confirmEmail')" :description="$t('users.confirmEmailHelp')">
    <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
    <v-form @submit.prevent="confirm">
      <password-field v-model="password" :label="$t('users.currentPassword')" field-class="mb-3" />
      <v-btn block color="primary" type="submit" :loading="loading" :disabled="!token || !password">
        {{ $t('users.confirmEmail') }}
      </v-btn>
    </v-form>
    <router-link class="d-block mt-4" :to="{ name: 'login' }">{{ $t('auth.backToSignIn') }}</router-link>
  </auth-card-layout>
</template>

<script setup>
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import AuthCardLayout from '../components/AuthCardLayout.vue';
import PasswordField from '../components/PasswordField.vue';
import { confirmProfileEmail, clearAuthToken } from '../api';

const { t } = useI18n();
const router = useRouter();
const token = useRoute().hash.slice(1);
const password = ref('');
const loading = ref(false);
const error = ref(token ? '' : t('users.invalidEmailChange'));
if (token) router.replace({ hash: '' });

async function confirm() {
  if (loading.value || !token || !password.value) return;
  loading.value = true;
  try {
    await confirmProfileEmail(token, password.value);
    clearAuthToken();
    window.location.replace(router.resolve({ name: 'login' }).href);
  } catch (err) {
    error.value = err?.response?.message || t('users.invalidEmailChange');
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <section class="campaign">
    <header class="campaign-header mb-6">
      <v-row class="align-center" dense>
        <v-col cols="12" md="6">
          <div v-if="isEditing && data.status" class="d-flex flex-wrap align-center ga-2 mb-3">
            <v-chip :class="sendingInBatches ? 'running' : data.status" size="small" data-cy="campaign-status">
              {{ sendingInBatches ? $t('campaigns.status.sendingBatches') : $t(`campaigns.status.${data.status}`) }}
            </v-chip>
            <v-chip v-if="data.type === 'optin'" :class="data.type" size="small">
              {{ $t('lists.optin') }}
            </v-chip>
            <span
              v-if="isEditing"
              class="inline-meta"
              :data-campaign-id="data.id"
            >
              <span>{{ $t('globals.fields.id') }}:</span> <copy-text :text="`${data.id}`" />
              <span>{{ $t('globals.fields.uuid') }}:</span> <copy-text :text="data.uuid" />
            </span>
          </div>
          <h1 class="text-h5 font-weight-semibold mb-0">
            {{ isEditing ? data.name : $t('campaigns.newCampaign') }}
          </h1>
          <div v-if="sendingInBatches" class="batch-progress text-caption text-medium-emphasis mt-2"
            data-cy="campaign-batch-progress">
            <v-progress-linear :model-value="batchProgress.percent" color="success" rounded height="4" class="mb-1"
              :aria-label="$t('campaigns.status.sendingBatches')" />
            {{ $t('campaigns.batchProgress', {
              sent: $utils.formatNumber(batchProgress.sent),
              total: $utils.formatNumber(batchProgress.toSend),
            }) }}
            · {{ $t('campaigns.nextBatchAt', { time: $utils.niceDate(data.sendAt, true) }) }}
          </div>
          <campaign-messages v-if="canManage && form.messenger === 'email' && data.type !== 'optin' && (isNew || data.id)"
            :key="data.id || 'new'" :campaign-id="isNew ? undefined : data.id" :templates="templates"
            :editable="canEdit && (isNew || data.status === 'draft') && !saving" :dirty="saving || isUnsaved()"
            @apply="applyMessage" />
        </v-col>

        <v-col cols="12" md="6">
          <div
            v-if="isEditing && canManage"
            class="campaign-actions d-flex flex-wrap justify-md-end ga-2"
          >
            <span v-if="data.status === 'draft' && canEdit" class="text-caption text-medium-emphasis align-self-center" role="status">
              {{ saving ? 'Saving…' : isUnsaved() ? 'Unsaved changes' : 'Draft saved' }}
            </span>
            <v-btn v-if="canSend && data.id" variant="outlined" data-cy="open-test" @click="testDialog = true">
              {{ $t('campaigns.sendTest') }}
            </v-btn>
            <v-btn
              v-if="canEdit"
              type="button"
              variant="flat"
              color="primary"
              class="action-btn"
              :disabled="loading.campaigns || saving || (!!data.reviewState && !isUnsaved())"
              :loading="loading.campaigns"
              data-cy="btn-save"
              aria-keyshortcuts="ctrl+s"
              @click="onSubmit('update')"
            >
              <v-icon start icon="mdi-content-save-outline" />
              <span class="has-kbd">{{ $t('globals.buttons.saveChanges') }} <span class="kbd">Ctrl+S</span></span>
            </v-btn>
            <v-btn
              v-if="canRecover"
              type="button"
              color="warning"
              class="action-btn"
              :disabled="loading.campaigns || saving"
              :loading="loading.campaigns"
              data-cy="btn-recover"
              @click="recoverCampaign"
            >
              <v-icon start icon="mdi-restore" />
              <span>{{ $t('campaigns.recover') }}</span>
            </v-btn>
            <v-btn
              v-if="canUnSchedule"
              type="button"
              color="primary"
              class="action-btn"
              :disabled="loading.campaigns || saving"
              :loading="loading.campaigns"
              data-cy="btn-unschedule"
              @click="$utils.confirm(null, unscheduleCampaign)"
            >
              <v-icon start icon="mdi-clock-start" />
              <span>{{ $t('campaigns.unSchedule') }}</span>
            </v-btn>
            <template v-if="canStopBatches">
              <v-btn
                type="button"
                color="primary"
                variant="outlined"
                class="action-btn"
                :disabled="loading.campaigns || saving"
                data-cy="btn-pause"
                @click="$utils.confirm(null, () => setStatus('paused'))"
              >
                <v-icon start icon="mdi-pause-circle-outline" />
                <span>{{ $t('campaigns.pause') }}</span>
              </v-btn>
              <v-btn
                type="button"
                color="error"
                variant="outlined"
                class="action-btn"
                :disabled="loading.campaigns || saving"
                data-cy="btn-cancel"
                @click="$utils.confirm(null, () => setStatus('cancelled'))"
              >
                <v-icon start icon="mdi-cancel" />
                <span>{{ $t('globals.buttons.cancel') }}</span>
              </v-btn>
            </template>
          </div>
        </v-col>
      </v-row>
    </header>

    <v-progress-linear
      v-if="loading.campaigns"
      color="primary"
      indeterminate
      class="mb-4"
    />

    <v-tabs
      :model-value="activeTab"
      class="campaign-tabs mb-6"
      color="primary"
      align-tabs="start"
      show-arrows
      @update:model-value="onTab"
    >
      <v-tab v-for="(step, index) in steps" :key="step.id" :value="step.id"
        :data-cy="'step-' + step.id" :disabled="isNew && index > 1">
        <span class="step-number">{{ index + 1 }}</span>{{ step.label }}
      </v-tab>
      <v-spacer />
      <v-tab value="attribs" prepend-icon="mdi-code-tags" :disabled="isNew">
        {{ $t('globals.terms.attribs') }}
      </v-tab>
      <v-tab value="archive" prepend-icon="mdi-newspaper-variant-outline" :disabled="isNew || isSmsChannel">
        {{ $t('campaigns.archive') }}
      </v-tab>
    </v-tabs>

    <v-form v-show="['campaign', 'audience', 'review'].includes(activeTab)" class="campaign-form-panel"
      @submit.prevent="activeTab === 'review' ? onSubmit('update') : advanceStep()">
      <section v-show="activeTab === 'campaign'">
        <h2 class="text-subtitle-1 font-weight-semibold mb-4">Campaign details</h2>
        <v-text-field hide-details="auto"
          ref="focus"
          v-model="form.name"
          :label="$t('globals.fields.name')"
          maxlength="200"
          name="name"
          :disabled="!canEdit"
          :placeholder="$t('globals.fields.name')"
          required
          type="text"
          variant="outlined"
          density="comfortable"
          class="mb-4"
        />

        <v-text-field hide-details="auto"
          v-if="!isSmsChannel"
          v-model="form.subject"
          :label="form.testEnabled ? 'Subject A' : $t('campaigns.subject')"
          maxlength="5000"
          name="subject"
          :disabled="!canEdit"
          :placeholder="$t('campaigns.subject')"
          required
          type="text"
          variant="outlined"
          density="comfortable"
          class="mb-4"
        />

        <div v-if="form.testEnabled || (canEdit && canTrackOpens && form.messenger === 'email' && data.type !== 'optin')" class="mb-5">
          <v-switch v-model="form.testEnabled" color="primary" inset hide-details data-cy="subject-test"
            :disabled="!canEdit || (!isNew && data.status !== 'draft') || (!form.testEnabled && form.batching.enabled)"
            label="A/B test the subject line" />
          <p v-if="form.batching.enabled" class="form-help">Turn off batching in Review to test subjects.</p>
          <template v-if="form.testEnabled">
            <v-text-field v-model="form.subjectB" label="Subject B" name="subject_b" maxlength="5000"
              :disabled="!canEdit || (!isNew && data.status !== 'draft')" variant="outlined" density="comfortable"
              class="mt-3" hide-details="auto" required />
            <v-row dense class="mt-3">
              <v-col cols="12" sm="4">
                <v-select v-model="form.subjectSettings.percent" label="Audience per subject" :items="testShares"
                  :disabled="testLocked" data-cy="test-share" density="comfortable" variant="outlined" hide-details />
              </v-col>
              <v-col cols="12" sm="4">
                <v-select v-model="form.subjectSettings.hours" label="Measure for" :items="testDurations"
                  :disabled="testLocked" data-cy="test-duration" density="comfortable" variant="outlined" hide-details />
              </v-col>
              <v-col cols="12" sm="4">
                <v-select v-model="form.subjectSettings.metric" label="Choose winner by" :items="testMetrics"
                  :disabled="testLocked" data-cy="test-metric" density="comfortable" variant="outlined" hide-details />
              </v-col>
            </v-row>
            <p class="form-help mt-2">{{ testPlan }}</p>
            <p v-if="form.subjectSettings.metric === 'clicks'" class="form-help">Include a tracked link in your message so clicks can count.</p>
            <p v-else-if="form.subjectSettings.metric === 'opens'" class="form-help">Suspected privacy opens are excluded.</p>
          </template>
        </div>

        <div v-if="showChannelPicker" class="mb-4">
          <div class="text-subtitle-2 mb-2">
            {{ $t('campaigns.channel') }}
          </div>
          <v-btn-toggle
            v-model="campaignChannel"
            mandatory
            divided
            variant="outlined"
            density="comfortable"
            :disabled="!canEdit"
          >
            <v-btn value="email">
              {{ $t('campaigns.channelEmail') }}
            </v-btn>
            <v-btn
              value="sms"
              :disabled="!smsChannelSelectable"
              :title="smsChannelDisabledHint"
            >
              {{ $t('campaigns.channelSms') }}
            </v-btn>
            <v-btn
              v-for="channel in pluginChannelOptions"
              :key="channel.id"
              :value="channel.id"
            >
              {{ channel.label }}
            </v-btn>
          </v-btn-toggle>
          <p v-if="!smsChannelSelectable && !isPluginChannel" class="form-help mt-2 text-medium-emphasis">
            {{ $t('campaigns.channelSmsConfigureHint') }}
          </p>
          <p v-else-if="campaignChannel === 'sms'" class="form-help mt-2">
            {{ $t('campaigns.channelSmsHelp') }}
          </p>
        </div>

        <whatsapp-template-picker
          v-if="usesWhatsAppTemplates"
          v-model="form.channelFields"
          :disabled="!canEdit"
        />
        <whatsapp-campaign-stats v-if="isWhatsApp && !isNew" :campaign-id="data.id" />

        <schema-form
          v-if="channelFieldDefs.length > 0"
          v-model="form.channelFields"
          :fields="channelFieldDefs"
          :disabled="!canEdit"
          data-cy="channel-fields"
        />

        <v-text-field hide-details="auto"
          v-if="!isSmsChannel"
          v-model="form.preheader"
          label="Preheader"
          maxlength="200"
          name="preheader"
          :disabled="!canEdit"
          placeholder="Optional inbox preview text"
          type="text"
          variant="outlined"
          density="comfortable"
          class="mb-4"
        />

        <v-combobox hide-details="auto"
          v-if="!isSmsChannel"
          v-model="form.fromEmail"
          :items="availableFromAddresses"
          :label="$t('campaigns.fromAddress')"
          maxlength="200"
          name="from_email"
          :disabled="!canEdit"
          :placeholder="$t('campaigns.fromAddressPlaceholder')"
          required
          menu-icon="mdi-chevron-down"
          :hide-no-data="false"
          :menu-props="{ maxHeight: 280 }"
          variant="outlined"
          density="comfortable"
          class="mb-4"
        />

        <v-alert v-if="senderWarning" type="warning" variant="tonal" density="compact" class="mb-4">
          {{ $t(senderWarning) }}
        </v-alert>

        <v-text-field hide-details="auto"
          v-if="isSmsChannel && !isPluginChannel"
          v-model="form.fromEmail"
          :label="$t('campaigns.fromPhone')"
          :hint="$t('campaigns.fromPhoneHelp')"
          persistent-hint
          maxlength="32"
          name="from_phone"
          :disabled="!canEdit"
          :placeholder="$t('campaigns.fromPhonePlaceholder')"
          type="tel"
          variant="outlined"
          density="comfortable"
          class="mb-4"
        />

        <v-row>
          <v-col cols="12" md="6">
            <v-select hide-details="auto"
              v-model="form.messenger"
              :items="displayedMessengers.map(value => ({ value, title: value === 'email' ? $t('campaigns.channelEmail') : value === 'sms' ? $t('campaigns.channelSms') : value }))"
              item-title="title"
              item-value="value"
              :label="$tc('globals.terms.messenger')"
              name="messenger"
              :disabled="!canEdit || isMessengerFieldLocked"
              required
              variant="outlined"
              class="mb-4"
            />
          </v-col>
          <v-col cols="12" md="6">
            <v-select hide-details="auto"
              v-model="form.content.contentType"
              :items="contentTypeOptions"
              :label="$t('campaigns.format')"
              item-title="title"
              item-value="value"
              :disabled="!canEdit || isEditing || isSmsChannel"
              name="format"
              variant="outlined"
              class="mb-4"
            />
          </v-col>
        </v-row>

        <v-combobox hide-details="auto"
          v-model="form.tags"
          :items="campaignTagOptions"
          :aria-label="$t('globals.terms.tags')"
          :label="$t('globals.terms.tags')"
          :disabled="!canEdit"
          :placeholder="$t('globals.terms.tags')"
          multiple
          chips
          closable-chips
          variant="outlined"
          density="comfortable"
          class="mb-2"
        />
        <p class="form-help mb-4">
          Campaign labels for organization and reporting. These labels won’t change who receives this campaign.
        </p>

        <div v-if="!isSmsChannel" class="d-flex justify-end">
          <v-btn
            variant="text"
            prepend-icon="mdi-plus"
            data-cy="btn-headers"
            @click="onShowHeaders"
          >
            {{ $t('settings.smtp.setCustomHeaders') }}
          </v-btn>
        </div>

        <div v-if="!isSmsChannel && (form.headersStr !== '[]' || isHeadersVisible)">
          <v-textarea hide-details="auto"
            v-model="form.headersStr"
            name="headers"
            variant="outlined"
            auto-grow
            rows="4"
            placeholder="[{&quot;X-Custom&quot;: &quot;value&quot;}, {&quot;X-Custom2&quot;: &quot;value&quot;}]"
            :disabled="!canEdit"
          />
          <p class="form-help">{{ $t('campaigns.customHeadersHelp') }}</p>
        </div>

        <plugin-slot name="campaign.form.after" :context="{ campaign: form, messenger: form.messenger }" />
      </section>
      <section v-show="activeTab === 'audience'">
        <div class="d-flex flex-wrap align-center justify-space-between mb-4 ga-2">
          <h2 class="text-subtitle-1 font-weight-semibold">Choose your audience</h2>
          <audience-segments v-if="canEdit && !sequenceDepth && (isNew || data.status === 'draft') && data.type !== 'optin'"
            :audience="audienceRequest" :lists="availableLists" :activities="activities" :email="form.messenger === 'email'"
            @apply="applySegment" />
        </div>
        <v-select hide-details="auto"
          :model-value="selectedListIds"
          :items="availableLists"
          :label="$t('globals.terms.lists')"
          :disabled="!canEdit"
          multiple
          item-title="name"
          item-value="listValue"
          variant="outlined"
          :chips="selectedListIds.length <= 2"
          closable-chips
          class="mb-4 list-selector"
          @update:model-value="onListsChange"
        >
          <template #selection="{ index }">
            <span v-if="index === 0" :title="form.lists.map((list) => list.name).join(', ')" class="d-inline-flex align-center ga-2">
              <v-icon icon="mdi-format-list-bulleted" size="18" />
              {{ selectedListIds.length }} lists selected
            </span>
          </template>
        </v-select>
        <p v-if="data.type !== 'optin' && !selectedListIds.length" class="form-help mb-4">
          Leave lists empty to match tags across all active lists you can access.
          Saving records those lists. Unsubscribing applies to all of them.
        </p>
        <activity-filters v-if="form.nonOpenerSource || (form.messenger === 'email' && data.type !== 'optin')"
          :form="form" :activities="activities" :campaign-id="data.id" :disabled="!canEdit || !!sequenceDepth || (isEditing && data.status !== 'draft')"
          @change="Object.assign(form, $event)" @sources="sourceOptions = $event" />
        <v-combobox hide-details="auto"
          v-model="form.includeTags"
          :items="subscriberTagOptions"
          aria-label="Include subscriber tags"
          label="Include subscriber tags"
          :disabled="!canEdit"
          placeholder="vip, early-access"
          multiple
          chips
          closable-chips
          variant="outlined"
          density="comfortable"
          class="mb-2"
        />
        <p class="form-help mb-4">Only subscribers with at least one of these tags will receive the campaign.</p>

        <v-combobox hide-details="auto"
          v-model="form.excludeTags"
          :items="subscriberTagOptions"
          aria-label="Exclude subscriber tags"
          label="Exclude subscriber tags"
          :disabled="!canEdit"
          placeholder="internal, do-not-contact"
          multiple
          chips
          closable-chips
          variant="outlined"
          density="comfortable"
          class="mb-2"
        />
        <p class="form-help mb-4">Subscribers with any of these tags will be skipped.</p>

        <div v-if="form.deliveryRules.gap || (form.messenger === 'email' && data.type !== 'optin')" class="mb-4">
          <v-select v-model="form.deliveryRules.gap" :items="frequencyOptions" label="Minimum time between emails"
            :disabled="deliveryLocked" data-cy="frequency-limit" variant="outlined" density="comfortable" hide-details />
          <p class="form-help mt-2">Applies to this campaign and its follow-ups. Skip anyone sent another campaign email
            within this window or currently being emailed. Skipped recipients won’t be queued for later.</p>
        </div>

        <v-sheet v-if="canEdit" rounded="lg" color="surface-light" class="pa-3 mb-4" aria-live="polite">
          <div class="d-flex align-center justify-space-between">
            <span class="text-body-2">Estimated recipients</span>
            <v-progress-circular v-if="estimating" indeterminate size="18" width="2" />
            <strong v-else>{{ audienceCount === null ? 'Unavailable' : $utils.formatNumber(audienceCount) }}</strong>
          </div>
          <div class="text-caption text-medium-emphasis">
            {{ hasAudience ? 'Includes list, tag and activity filters. Rechecked at delivery.' : 'Select a list or include a subscriber tag to see your audience.' }}
          </div>
          <v-btn v-if="canPreviewRecipients" class="mt-2" variant="text" color="primary" data-cy="view-recipients"
            @click="recipientsOpen = true">View recipients</v-btn>
        </v-sheet>

      </section>
      <section v-show="activeTab === 'review'">
        <h2 class="text-h6 mb-4">Review your campaign</h2>
        <campaign-approval v-if="canManage && data.id" :key="data.id" :campaign="data" :active="activeTab === 'review'"
          :dirty="saving || isUnsaved()" @status="data.reviewState = $event.state; data.approvalRequired = $event.required" />
        <subject-results v-if="data.subjectTest" :key="data.id" :campaign="data" />
        <div v-for="row in reviewRows" :key="row.id" class="review-row">
          <div>
            <div class="text-caption text-medium-emphasis">{{ row.label }}</div>
            <strong>{{ row.title }}</strong>
            <v-btn v-if="row.id === 'audience' && canPreviewRecipients" size="small" variant="text" color="primary"
              data-cy="review-recipients" @click="recipientsOpen = true">View recipients</v-btn>
            <p v-for="line in row.lines" :key="line" class="text-body-2 text-medium-emphasis">{{ line }}</p>
          </div>
          <v-btn size="small" variant="text" color="primary" :data-cy="'review-' + row.id" @click="onTab(row.id)">
            {{ canEdit ? $t('globals.buttons.edit') : 'View' }}
          </v-btn>
        </div>
        <v-btn v-if="!hidesContentTab && !isSmsChannel" class="mt-4" variant="outlined" data-cy="review-preview"
          @click="$refs.contentEditor?.onTogglePreview()">{{ $t('campaigns.preview') }}</v-btn>
        <v-sheet v-if="estimateRequest?.review" border rounded="lg" class="mt-5 pa-4" data-cy="campaign-checks">
          <div class="d-flex align-center flex-wrap ga-2" aria-live="polite">
            <h3 class="text-subtitle-1 font-weight-semibold">Pre-send checks</h3>
            <v-progress-circular v-if="estimating" indeterminate size="18" width="2" aria-label="Checking email" />
            <v-chip v-else-if="!checks" size="small" color="warning">Checks incomplete</v-chip>
            <v-chip v-else size="small" :color="warnings.length ? 'warning' : 'success'">
              {{ warnings.length ? warnings.length + ' to review' : 'No issues found' }}
            </v-chip>
            <v-spacer />
            <v-btn size="small" variant="text" color="primary" :disabled="estimating" @click="refreshAudience()">Recheck</v-btn>
          </div>
          <p v-if="!checks && !estimating" class="text-body-2">Email and audience checks unavailable. Retry before sending.</p>
          <div v-for="warning in warnings" :key="warning.message" class="check-warning d-flex align-center ga-3 mt-3">
            <v-icon color="warning" size="18" icon="mdi-alert-circle-outline" />
            <span class="text-body-2 flex-grow-1">{{ warning.message }}</span>
            <v-btn variant="text" color="primary" size="small" :data-cy="'fix-' + warning.step"
              @click="fixWarning(warning.step, warning.index)">{{ steps.find(s => s.id === warning.step)?.label }}</v-btn>
          </div>
          <v-btn v-if="checks?.fatigue && canPreviewRecipients" size="small" color="primary" variant="tonal"
            class="mt-3" data-cy="view-fatigue" @click="fatigueOnly = true; recipientsOpen = true">View frequently emailed recipients</v-btn>
          <p class="text-caption text-medium-emphasis mt-3">
            Checks use a sample email and recent sends from selected lists. External URLs are not opened.
            <template v-if="checks && !checks.fieldsChecked">Subscriber access is required to check personalization data.</template>
          </p>
        </v-sheet>
        <v-alert v-if="senderWarning" class="mt-4" type="warning" variant="tonal">{{ $t(senderWarning) }}</v-alert>
        <v-divider class="my-6" />
        <h2 class="text-subtitle-1 font-weight-semibold">Delivery</h2>
        <p class="form-help">{{ deliverySummary }}</p>
        <smart-schedule v-if="activeTab === 'review' && data.id && data.status === 'draft' && canEdit && canTrackOpens
          && form.messenger === 'email' && data.type !== 'optin' && !form.batching.enabled && $can('campaigns:get_analytics')
          && $can('campaigns:get', 'campaigns:get_all')" :id="data.id" :key="data.updatedAt || data.id"
          @apply="form.sendLater = true; form.sendAtDate = $event" />
        <v-row class="align-start">
          <v-col cols="12" md="4">
            <div data-cy="btn-send-later">
              <v-checkbox
                v-model="form.sendLater"
                :disabled="!canEdit"
                :label="$t('campaigns.sendLater')"
                hide-details
                density="comfortable"
              />
            </div>
          </v-col>
          <v-col cols="12" md="8">
            <div v-if="form.sendLater" data-cy="send_at" class="send-at-field">
              <v-text-field hide-details="auto"
                :model-value="toDateTimeLocal(form.sendAtDate)"
                :disabled="!canEdit"
                required
                type="datetime-local"
                :label="sendingInBatches ? $t('campaigns.nextBatchLabel') : $t('campaigns.dateAndTime')"
                variant="outlined"
                density="comfortable"
                @update:model-value="onSendAtInput"
              />
              <p v-if="form.sendAtDate" class="form-help send-at-help">
                {{ sendingInBatches ? $t('campaigns.nextBatch', { time: $utils.duration(Date(), form.sendAtDate) }) : $utils.duration(Date(), form.sendAtDate) }}
              </p>
            </div>
          </v-col>
        </v-row>

        <v-card v-if="form.resendDays || (canEdit && canTrackOpens && form.messenger === 'email'
          && data.type !== 'optin' && (!form.nonOpenerSource || (sequenceDepth && sequenceDepth < 3)))" variant="outlined" class="mb-4">
          <v-card-text>
            <v-switch data-cy="auto-resend" :model-value="!!form.resendDays" :disabled="deliveryLocked"
              label="Send automatic follow-ups" color="primary" inset hide-details
              @update:model-value="form.resendDays = $event ? Math.max(3, Math.ceil(form.deliveryRules.gap / 24)) : 0" />
            <template v-if="form.resendDays">
              <v-radio-group v-model="form.deliveryRules.mode" :disabled="deliveryLocked || !!sequenceDepth"
                label="Who should receive follow-ups?" hide-details class="mt-2" data-cy="follow-up-mode">
                <v-radio label="Did not open" value="" />
                <v-radio label="Opened the original but did not click" value="opened_no_click" />
              </v-radio-group>
              <p class="form-help my-3">
                {{ form.deliveryRules.mode ? 'A click on any email stops follow-ups.' : 'An open or click on any email stops follow-ups.' }}
                Each email reuses the previous message with a new subject. Only recipients of every earlier step remain eligible.
              </p>
              <v-combobox v-model="form.deliveryRules.stop" :items="subscriberTagOptions" clearable
                :disabled="deliveryLocked" label="Stop follow-ups when this tag is added (optional)"
                placeholder="Purchased or registered" variant="outlined" density="comfortable" hide-details class="mb-4"
                data-cy="stop-tag" />
              <div v-for="(step, i) in followUps" :key="i" class="mb-4">
                <div class="d-flex align-center mb-2">
                  <strong>Follow-up {{ sequenceDepth + i + 1 }}</strong>
                  <v-spacer />
                  <v-btn v-if="i && !deliveryLocked" variant="text" size="small"
                    @click="form.deliveryRules.steps.splice(i - 1, 1)">Remove</v-btn>
                </div>
                <v-select :model-value="step.days" :items="resendDelays" :disabled="deliveryLocked"
                  label="Wait after previous delivery finishes" variant="outlined" density="comfortable"
                  @update:model-value="setFollowUp(i, 'days', $event)" />
                <v-text-field :model-value="step.subject" :name="i ? 'follow_up_' + i : 'resend_subject'"
                  label="Follow-up subject" :disabled="deliveryLocked" maxlength="5000"
                  placeholder="Give readers a fresh reason to open" variant="outlined" hide-details="auto" required
                  @update:model-value="setFollowUp(i, 'subject', $event)" />
              </div>
              <v-btn v-if="!deliveryLocked && sequenceDepth + followUps.length < 3" variant="outlined" prepend-icon="mdi-plus"
                data-cy="add-follow-up" @click="form.deliveryRules.steps.push({ days: Math.max(3, Math.ceil(form.deliveryRules.gap / 24)), subject: '' })">
                Add follow-up
              </v-btn>
              <v-sheet rounded="lg" color="surface-light" class="mt-4 pa-3" data-cy="sequence-preview">
                <strong>Delivery sequence</strong>
                <p v-if="form.deliveryRules.stop" class="mt-1">Skip follow-ups for anyone tagged {{ form.deliveryRules.stop }}.</p>
                <p class="mt-1">{{ form.subject }}</p>
                <p v-for="(step, i) in followUps" :key="i" class="mt-1">
                  +{{ step.days }} {{ step.days === 1 ? 'day' : 'days' }} · {{ step.subject || 'Subject needed' }}
                </p>
              </v-sheet>
              <p class="form-help mt-2">The next follow-up appears in Campaigns when delivery finishes. Unschedule it there to stop the sequence.</p>
            </template>
          </v-card-text>
        </v-card>

        <v-card variant="outlined" class="mb-4">
          <v-card-text>
            <v-switch
              v-model="form.batching.enabled"
              :disabled="!canEdit || form.testEnabled"
              color="primary"
              hide-details
              inset
              :label="$t('campaigns.batchingEnable')"
            />
            <p class="form-help mb-3">{{ $t('campaigns.batchingHelp') }}</p>
            <v-row v-if="form.batching.enabled">
              <v-col cols="12" md="4">
                <v-text-field hide-details="auto"
                  v-model.number="form.batching.batchSize"
                  :disabled="!canEdit"
                  type="number"
                  min="1"
                  :label="$t('campaigns.batchSize')"
                  variant="outlined"
                />
              </v-col>
              <v-col cols="12" md="4">
                <v-text-field hide-details="auto"
                  v-model.number="form.batching.repeatValue"
                  :disabled="!canEdit"
                  type="number"
                  min="1"
                  :label="$t('campaigns.batchRepeatValue')"
                  variant="outlined"
                />
              </v-col>
              <v-col cols="12" md="4">
                <v-select hide-details="auto"
                  v-model="form.batching.repeatUnit"
                  :disabled="!canEdit"
                  :items="batchRepeatUnits"
                  :label="$t('campaigns.batchRepeatUnit')"
                  variant="outlined"
                />
              </v-col>
            </v-row>
            <v-row v-if="form.batching.enabled">
              <v-col cols="12">
                <div class="text-body-2 mb-2">{{ $t('campaigns.batchDays') }}</div>
                <div class="d-flex flex-wrap ga-2">
                  <v-btn
                    v-for="day in batchDayOptions"
                    :key="day.value"
                    :variant="form.batching.days.includes(day.value) ? 'flat' : 'outlined'"
                    :color="form.batching.days.includes(day.value) ? 'primary' : undefined"
                    size="small"
                    @click="toggleBatchDay(day.value)"
                  >
                    {{ day.label }}
                  </v-btn>
                </div>
              </v-col>
            </v-row>
            <v-row v-if="form.batching.enabled" class="mt-2">
              <v-col cols="12" md="6">
                <v-text-field hide-details="auto"
                  v-model="form.batching.startTime"
                  :disabled="!canEdit"
                  type="time"
                  :label="$t('campaigns.batchStartTime')"
                  variant="outlined"
                />
              </v-col>
              <v-col cols="12" md="6">
                <v-text-field hide-details="auto"
                  v-model="form.batching.endTime"
                  :disabled="!canEdit"
                  type="time"
                  :label="$t('campaigns.batchEndTime')"
                  variant="outlined"
                />
              </v-col>
            </v-row>
          </v-card-text>
        </v-card>

        <v-alert v-if="canEdit && reviewIssue" variant="tonal" type="warning" data-cy="review-warning">{{ reviewIssue }}</v-alert>
      </section>
    </v-form>

    <campaign-recipients v-if="recipientsOpen && canPreviewRecipients" :audience="audienceRequest" :fatigue="fatigueOnly"
      @close="recipientsOpen = false; fatigueOnly = false; refreshAudience()" />
    <v-dialog v-model="testDialog" max-width="520">
      <v-card>
        <v-card-title class="text-subtitle-1 d-flex align-center">
          {{ $t('campaigns.sendTest') }}
          <v-spacer />
          <v-btn variant="text" icon="mdi-close" aria-label="Close" @click="testDialog = false" />
        </v-card-title>
        <v-card-text>
          <v-radio-group v-if="form.testEnabled" v-model="testVariant" label="Subject to preview">
            <v-radio :label="'A · ' + form.subject" value="A" />
            <v-radio :label="'B · ' + form.subjectB" value="B" />
          </v-radio-group>
          <v-textarea hide-details="auto"
            v-model="testEmailsInput"
            :aria-label="$t('campaigns.testEmails')"
            :placeholder="testRecipientHelp"
            rows="3"
            auto-grow
            variant="outlined"
          />
          <p class="form-help">
            {{ isSmsChannel ? testRecipientHelp : $t('campaigns.sendTestHelp') }}
          </p>
          <v-btn
            type="button"
            color="primary"
            :disabled="loading.campaigns || saving || !form.testEmails.length"
            :loading="loading.campaigns"
            class="mt-4"
            @click="onSubmit('test')"
          >
            <v-icon start :icon="isSmsChannel ? 'mdi-message-text-outline' : 'mdi-email-outline'" />
            <span>{{ $t('campaigns.sendTest') }}</span>
          </v-btn>
        </v-card-text>
      </v-card>
    </v-dialog>

    <section v-show="activeTab === 'content'">
      <editor
        v-if="data.id"
        ref="contentEditor"
        :key="editorKey"
        v-model="form.content"
        :subject="form.subject"
        :preheader="form.preheader"
        :id="data.id"
        :title="data.name"
        :disabled="!canEdit"
        :templates="templates"
        :messenger="form.messenger"
        :content-types="editorContentTypes"
        @ai-generated="onEditorAIGenerated"
      />

      <v-switch
        v-if="(form.messenger === 'email' || form.messenger?.startsWith('email-')) && form.content.contentType !== 'plain'"
        v-model="form.embedImages"
        :disabled="!canEdit"
        :label="$t('campaigns.embedImages')"
        :hint="$t('campaigns.embedImagesHelp')"
        persistent-hint
        color="primary"
        class="mt-4"
      />

      <v-row v-if="!isSmsChannel" class="mt-4">
        <v-col cols="12" md="6">
          <v-btn
            v-if="!isAttachFieldVisible"
            variant="text"
            prepend-icon="mdi-file-upload-outline"
            data-cy="btn-attach"
            @click="onShowAttachField"
          >
            {{ $t('campaigns.addAttachments') }}
          </v-btn>

          <div v-if="isAttachFieldVisible" data-cy="media">
            <v-card variant="outlined" class="attachment-card">
              <v-card-text>
                <div class="text-subtitle-2 mb-2">{{ $t('campaigns.attachments') }}</div>
                <div class="d-flex flex-wrap ga-2 mb-3">
                  <v-chip
                    v-for="(item, index) in form.media"
                    :key="item.id || index"
                    closable
                    size="small"
                    @click:close="form.media.splice(index, 1)"
                  >
                    {{ item.filename }}
                  </v-chip>
                </div>
                <v-text-field hide-details="auto"
                  ref="media"
                  :label="$t('campaigns.attachments')"
                  :disabled="!canEdit"
                  readonly
                  variant="outlined"
                  @focus="onOpenAttach"
                />
              </v-card-text>
            </v-card>
          </div>
        </v-col>

        <v-col cols="12" md="6" class="text-md-right">
          <a
            :href="$docsUrl('templating/#template-expressions')"
            target="_blank"
            rel="noopener noreferrer"
            class="templating-link"
          >
            <v-icon size="small">mdi-code-tags</v-icon> {{ $t('campaigns.templatingRef') }}
          </a>

          <div v-if="canEdit && form.content.contentType !== 'plain'" class="mt-3">
            <v-btn
              v-if="form.altbody === null"
              variant="text"
              size="small"
              prepend-icon="mdi-text"
              @click="onAddAltBody"
            >
              {{ $t('campaigns.addAltText') }}
            </v-btn>
            <v-btn
              v-else
              variant="text"
              size="small"
              prepend-icon="mdi-trash-can-outline"
              @click="$utils.confirm(null, onRemoveAltBody)"
            >
              {{ $t('campaigns.removeAltText') }}
            </v-btn>
          </div>
        </v-col>
      </v-row>

      <div v-if="canEdit && form.content.contentType !== 'plain' && form.altbody !== null" class="mt-4">
        <v-textarea hide-details="auto"
          v-model="form.altbody"
          :disabled="!canEdit"
          variant="outlined"
          auto-grow
          rows="6"
        />
      </div>
    </section>

    <div v-if="stepIndex >= 0" class="campaign-navigation d-flex flex-wrap align-center ga-3">
      <v-btn v-if="stepIndex > 0" variant="text" @click="onTab(steps[stepIndex - 1].id)">{{ $t('globals.buttons.back') }}</v-btn>
      <v-spacer />
      <v-btn v-if="nextStep" color="primary" variant="flat" data-cy="btn-continue"
        :loading="saving" :disabled="loading.campaigns" @click="advanceStep">{{ nextStep }}</v-btn>
      <template v-else-if="activeTab === 'review'">
        <v-btn v-if="canEdit && !canStart && !canSchedule" color="primary" :disabled="saving || loading.campaigns"
          @click="onSubmit('update')">{{ $t('globals.buttons.saveChanges') }}</v-btn>
        <v-btn
          v-if="canStart"
          variant="flat"
          type="button"
          color="primary"
          class="action-btn"
          :disabled="loading.campaigns || !!reviewIssue || estimating || saving"
          :loading="loading.campaigns"
          data-cy="btn-start"
          @click="startCampaign"
        >
          <v-icon start icon="mdi-rocket-launch-outline" />
          <span>{{ $t('campaigns.start') }}</span>
        </v-btn>
        <v-btn
          v-if="canSchedule"
          variant="flat"
          type="button"
          color="primary"
          class="action-btn"
          :disabled="loading.campaigns || !!reviewIssue || estimating || saving"
          :loading="loading.campaigns"
          data-cy="btn-schedule"
          @click="startCampaign"
        >
          <v-icon start icon="mdi-clock-start" />
          <span>{{ $t('campaigns.schedule') }}</span>
        </v-btn>
      </template>
    </div>

    <section v-show="activeTab === 'attribs'">
      <v-textarea hide-details="auto"
        v-model="form.attribsStr"
        :label="$t('globals.terms.attribs')"
        variant="outlined"
        :disabled="!canEdit"
        rows="8"
        auto-grow
      />
      <p class="form-help">{{ $t('campaigns.attribsHelp') }}</p>
    </section>

    <section v-show="activeTab === 'archive'">
      <v-row>
        <v-col cols="12" md="4">
          <div data-cy="btn-archive">
            <v-switch
              v-model="form.archive"
              :disabled="!canArchive"
              :label="$t('campaigns.archiveEnable')"
              data-cy="btn-archive"
              hide-details
            />

            <v-btn
              :href="`${serverConfig.root_url}/archive/${data.uuid}`"
              target="_blank"
              rel="noopener noreferrer"
              variant="text"
              icon
              :disabled="!form.archive"
              :aria-label="$t('campaigns.archive')"
              class="mb-2"
            >
              <v-icon>mdi-link-variant</v-icon>
            </v-btn>

            <p class="form-help">{{ $t('campaigns.archiveHelp') }}</p>
          </div>
        </v-col>

        <v-col cols="12" md="8" class="text-md-right">
          <v-btn
            v-if="!canEdit && canArchive"
            type="button"
            color="primary"
            :disabled="loading.campaigns || saving"
            :loading="loading.campaigns"
            data-cy="btn-save"
            @click="onUpdateCampaignArchive"
          >
            <v-icon start icon="mdi-content-save-outline" />
            <span>{{ $t('globals.buttons.saveChanges') }}</span>
          </v-btn>
        </v-col>
      </v-row>

      <v-row class="mt-1">
        <v-col cols="12" md="6">
          <v-select hide-details="auto"
            v-model="form.archiveTemplateId"
            :items="archiveTemplates"
            item-title="name"
            item-value="id"
            :label="$tc('globals.terms.template')"
            name="template"
            :disabled="!canArchive || !form.archive || form.content.contentType === 'visual'"
            required
            variant="outlined"
          />
        </v-col>

        <v-col cols="12" md="6" class="text-md-right">
          <v-btn
            v-if="form.archive && (!form.archiveMetaStr || form.archiveMetaStr === '{}')"
            color="primary"
            variant="outlined"
            icon="mdi-code-tags"
            :aria-label="$t('campaigns.archiveMeta')"
            class="mr-2"
            @click="onFillArchiveMeta"
          />
          <v-btn
            v-if="form.archive"
            type="button"
            color="primary"
            data-cy="btn-preview"
            prepend-icon="mdi-file-find-outline"
            @click="onToggleArchivePreview"
          >
            <span>{{ $t('campaigns.preview') }}</span>
          </v-btn>
        </v-col>
      </v-row>

      <v-text-field hide-details="auto"
        ref="archiveSlug"
        v-model="form.archiveSlug"
        :label="$t('campaigns.archiveSlug')"
        maxlength="200"
        name="archive_slug"
        data-cy="archive-slug"
        :disabled="!canArchive || !form.archive"
        type="text"
        variant="outlined"
        class="mt-2"
      />
      <p class="form-help">{{ $t('campaigns.archiveSlugHelp') }}</p>

      <v-textarea hide-details="auto"
        v-model="form.archiveMetaStr"
        :label="$t('campaigns.archiveMeta')"
        name="archive_meta"
        data-cy="archive-meta"
        :disabled="!canArchive || !form.archive"
        rows="8"
        auto-grow
        variant="outlined"
      />
      <p class="form-help">{{ $t('campaigns.archiveMetaHelp') }}</p>
    </section>

    <v-dialog
      v-model="isAttachModalOpen"
      :aria-modal="true"
      max-width="900"
      scrollable
    >
      <v-card>
        <v-card-text>
          <media v-if="isAttachModalOpen" is-modal type="legacy-attachment" @selected="onAttachSelect" />
        </v-card-text>
      </v-card>
    </v-dialog>

    <campaign-preview
      v-if="isPreviewingArchive"
      @close="onToggleArchivePreview"
      type="campaign"
      :id="data.id"
      :archive-meta="form.archiveMetaStr"
      :title="data.title"
      :content-type="data.contentType"
      :template-id="form.archiveTemplateId"
      is-post
      is-archive
    />
  </section>
</template>

<script>
import { getBatching, normalizeTagsArray } from '../api/campaignFields.mjs';
import { isSendingInBatches, sendProgress } from '../utils/campaignBatching.mjs';
import dayjs from 'dayjs';
import htmlToPlainText from 'textversionjs';
import { defineAsyncComponent } from 'vue';
import { mapState } from 'vuex';

import { campaignWarnings } from '../api/campaignChecks.mjs';
import SubjectResults from '../components/SubjectResults.vue';
import ActivityFilters from '../components/ActivityFilters.vue';
import { activitiesFor, conditions, describeActivity, normalizeActivityRules } from '../api/activityRules.mjs';
import SmartSchedule from '../components/SmartSchedule.vue';
import CampaignApproval from '../components/CampaignApproval.vue';
import CampaignMessages from '../components/CampaignMessages.vue';
import AudienceSegments from '../components/AudienceSegments.vue';
import CampaignRecipients from '../components/CampaignRecipients.vue';
import CampaignPreview from '../components/CampaignPreview.vue';
import CopyText from '../components/CopyText.vue';
import Editor from '../components/Editor.vue';
import SchemaForm from '../pluginHost/SchemaForm.vue';
import WhatsappCampaignStats from '../components/WhatsAppCampaignStats.vue';
import WhatsappTemplatePicker from '../components/WhatsAppTemplatePicker.vue';
import { senderWarning } from '../api/senders.mjs';
import {
  channelGroup,
  EMAIL_GROUP,
  findChannel,
  isTextMessenger,
  messengersInGroup,
  pluginChannels,
  SMS_GROUP,
  templateTypeFor,
} from '../utils/channels';

const Media = defineAsyncComponent(() => import('./Media.vue'));

export default {
  components: {
    SchemaForm,
    WhatsappCampaignStats,
    WhatsappTemplatePicker,
    Editor,
    Media,
    CopyText,
    CampaignPreview,
    SubjectResults,
    ActivityFilters,
    SmartSchedule,
    CampaignApproval,
    CampaignMessages,
    AudienceSegments,
    CampaignRecipients,
  },

  data() {
    return {
      contentTypes: Object.freeze({
        richtext: this.$t('campaigns.richText'),
        html: this.$t('campaigns.rawHTML'),
        markdown: this.$t('campaigns.markdown'),
        plain: this.$t('campaigns.plainText'),
        visual: this.$t('campaigns.visual'),
        grapes_mjml: 'GrapesJS (MJML)',
      }),

      messageRevision: 0,
      isNew: false,
      isEditing: false,
      isHeadersVisible: false,
      isAttachFieldVisible: false,
      isAttachModalOpen: false,
      isPreviewingArchive: false,
      activeTab: 'campaign',
      testDialog: false,
      testVariant: 'A',
      fatigueOnly: false,
      recipientsOpen: false,
      saving: false,
      savedState: null,
      createdDraft: false,

      data: {},

      // IDs from ?list_id query param.
      selListIDs: [],
      sourceOptions: [],
      estimating: false,
      audienceCount: 0,
      checks: null,
      estimateTimer: null,
      estimateSeq: 0,
      resendDelays: Array.from({ length: 30 }, (_, i) => ({ value: i + 1, title: i ? `${i + 1} days` : '1 day' })),

      // Binds form input values.
      form: {
        archiveSlug: '',
        name: '',
        subject: '',
        embedImages: false,
        preheader: '',
        fromEmail: '',
        headersStr: '[]',
        headers: [],
        attribsStr: '{}',
        channelFields: {},
        messenger: 'email',
        lists: [],
        tags: [],
        deliveryRules: { gap: 0, stop: '', mode: '', steps: [], prior: [] },
        resendDays: 0,
        testEnabled: false,
        subjectSettings: { percent: 10, hours: 24, metric: 'opens' },
        subjectB: '',
        resendSubject: '',
        nonOpenerSource: '',
        engagement: '',
        activityRules: normalizeActivityRules(),
        includeTags: [],
        excludeTags: [],
        sendAt: null,
        content: {
          contentType: 'richtext',
          body: '',
          bodySource: null,
          templateId: null,
        },
        altbody: null,
        media: [],

        // Parsed Date() version of send_at from the API.
        sendAtDate: null,
        sendLater: false,
        archive: false,
        archiveMetaStr: '{}',
        archiveMeta: {},
        testEmails: [],
        batching: {
          enabled: false,
          batchSize: 500,
          repeatValue: 1,
          repeatUnit: 'hours',
          days: [],
          startTime: '',
          endTime: '',
          timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || '',
        },
      },
      lastAutoFromEmail: '',
      isHydratingCampaignForm: false,
      subscriberTagOptions: [],
      campaignTagOptions: [],

      campaignChannel: 'email',
    };
  },

  methods: {
    normalizeTagsArray,

    loadSubscriberTagsCatalog() {
      this.$api.getSubscriberTagsCatalog().then((tags) => {
        this.subscriberTagOptions = this.normalizeTagsArray(tags);
      });
    },

    loadCampaignTagsCatalog() {
      this.$api.getCampaignTagsCatalog().then((tags) => {
        this.campaignTagOptions = this.normalizeTagsArray(tags);
      });
    },

    persistTagCatalogs() {
      const subscriberTags = this.normalizeTagsArray([
        ...(this.form.includeTags || []),
        ...(this.form.excludeTags || []),
        this.deliveryPayload.stop,
      ]);
      const campaignTags = this.normalizeTagsArray(this.form.tags || []);

      const tasks = [];
      if (subscriberTags.length) {
        tasks.push(
          this.$api.ensureSubscriberTags(subscriberTags, this.subscriberTagOptions).then(() => {
            this.subscriberTagOptions = this.normalizeTagsArray([
              ...this.subscriberTagOptions,
              ...subscriberTags,
            ]);
          }),
        );
      }
      if (campaignTags.length) {
        tasks.push(
          this.$api.ensureCampaignTags(campaignTags, this.campaignTagOptions).then(() => {
            this.campaignTagOptions = this.normalizeTagsArray([
              ...this.campaignTagOptions,
              ...campaignTags,
            ]);
          }),
        );
      }
      if (!tasks.length) {
        return Promise.resolve();
      }
      return Promise.all(tasks);
    },

    syncEditorBeforeSubmit() {
      if (this.form.content.contentType !== 'grapes_mjml') {
        return;
      }
      this.$refs.contentEditor?.syncGrapesHtml?.();
    },
    formatDateTime(s) {
      return dayjs(s).format('YYYY-MM-DD HH:mm');
    },

    toDateTimeLocal(value) {
      if (!value) {
        return '';
      }

      const parsed = dayjs(value);
      return parsed.isValid() ? parsed.format('YYYY-MM-DDTHH:mm') : '';
    },

    onSendAtInput(value) {
      const rawValue = typeof value === 'string'
        ? value
        : value && typeof value === 'object' && 'target' in value
          ? value.target?.value
          : '';

      if (!rawValue) {
        this.form.sendAtDate = null;
        return;
      }

      const parsed = dayjs(rawValue);
      this.form.sendAtDate = parsed.isValid() ? parsed.toDate() : null;
    },

    onListsChange(selectedIDs = []) {
      const normalizedIDs = Array.isArray(selectedIDs)
        ? selectedIDs.map((id) => String(id))
        : [];
      const listMap = new Map(this.availableLists.map((list) => [list.listValue, list]));
      this.form.lists = normalizedIDs
        .map((id) => listMap.get(id))
        .filter(Boolean);
    },

    onToggleArchivePreview() {
      this.isPreviewingArchive = !this.isPreviewingArchive;
    },

    getSMTPMetaForMessenger(messenger) {
      return this.smtpSenders.find((item) => item.messenger === messenger) || null;
    },

    // True for every text pipeline messenger: Quo and plugin channels.
    isSmsMessenger(messenger) {
      return isTextMessenger(this.channels, messenger);
    },

    applyDefaultFromEmailForMessenger(force = false) {
      // SMS reuses from_email as an optional sender-phone override. Blank means
      // "use the Quo default", so never auto-fill with an SMTP email address
      // when switching into the SMS channel.
      let nextDefault = '';
      if (!this.isSmsMessenger(this.form.messenger)) {
        const smtpMeta = this.getSMTPMetaForMessenger(this.form.messenger);
        nextDefault = (smtpMeta && smtpMeta.defaultFromEmail) || this.serverConfig.from_email || '';
      }
      const current = (this.form.fromEmail || '').trim();
      const shouldReplace = force || !current || current === this.lastAutoFromEmail;

      if (shouldReplace) {
        this.form.fromEmail = nextDefault;
        this.lastAutoFromEmail = nextDefault;
      }
    },

    onAddAltBody() {
      this.form.altbody = htmlToPlainText(this.form.content.body);
    },

    onRemoveAltBody() {
      this.form.altbody = null;
    },

    onShowHeaders() {
      this.isHeadersVisible = !this.isHeadersVisible;
    },

    onShowAttachField() {
      this.isAttachFieldVisible = true;
      this.$nextTick(() => {
        if (this.$refs.media && typeof this.$refs.media.focus === 'function') {
          this.$refs.media.focus();
        }
      });
    },

    onOpenAttach() {
      this.isAttachModalOpen = true;
    },

    onAttachSelect(o) {
      if (this.form.media.some((m) => m.id === o.id)) {
        return;
      }

      this.form.media.push(o);
    },

    onEditorAIGenerated(payload) {
      if (!payload || typeof payload !== 'object') {
        return;
      }
      if (payload.subject) {
        this.form.subject = payload.subject;
      }
      if (typeof payload.preheader === 'string') {
        this.form.preheader = payload.preheader;
      }
    },

    getBatching,

    stripSystemAttribs(attribs) {
      if (!attribs || typeof attribs !== 'object') {
        return {};
      }

      const next = { ...attribs };
      delete next.drip_automation;
      delete next.batching;
      delete next.embed_images;
      delete next.channel_fields;
      return next;
    },

    toggleBatchDay(day) {
      if (!this.canEdit) {
        return;
      }
      if (this.form.batching.days.includes(day)) {
        this.form.batching.days = this.form.batching.days.filter((item) => item !== day);
        return;
      }
      this.form.batching.days = [...this.form.batching.days, day];
    },

    isUnsaved() {
      if (this.isNew) {
        return !this.createdDraft && Boolean(this.form.name?.trim() || this.form.subject?.trim() || this.hasAudience);
      }
      return this.canEdit && this.savedState !== null && this.savedState !== this.editState;
    },

    async advanceStep() {
      if (!this.nextStep || this.saving) return;
      const target = this.steps[this.stepIndex + 1].id;
      if (this.isNew && this.activeTab === 'audience') {
        if (this.detailsIssue) {
          this.onTab('campaign');
          this.$utils.toast(this.detailsIssue, 'is-danger');
          return;
        }
        if (!this.hasAudience) {
          this.$utils.toast('Choose a list or include a subscriber tag.', 'is-danger');
          return;
        }
        await this.onSubmit('create');
        return;
      }
      if (this.isNew && this.detailsIssue) {
        this.$utils.toast(this.detailsIssue, 'is-danger');
        return;
      }
      if (this.activeTab === 'content') {
        this.syncEditorBeforeSubmit();
        await this.$nextTick();
      }
      if (this.data.status === 'draft' && this.isUnsaved() && !this.detailsIssue && this.hasAudience) {
        if (!await this.onSubmit('autosave')) return;
      }
      this.onTab(target);
    },

    refreshAudience(request = this.estimateRequest) {
      this.checks = null;
      clearTimeout(this.estimateTimer);
      const seq = ++this.estimateSeq;
      this.estimating = !!request;
      this.audienceCount = request ? null : 0;
      if (!request) return;
      this.estimateTimer = setTimeout(async () => {
        try {
          const result = await this.$api.estimateCampaignAudience(request);
          if (seq === this.estimateSeq) {
            this.audienceCount = result.count;
            this.checks = result.checks || null;
          }
        } catch {
          // The API interceptor displays the error. Never reuse an old count.
        } finally {
          if (seq === this.estimateSeq) this.estimating = false;
        }
      }, 300);
    },

    setFollowUp(i, key, value) {
      if (i) this.form.deliveryRules.steps[i - 1][key] = value;
      else if (key === 'days') this.form.resendDays = value;
      else this.form.resendSubject = value;
    },

    fixWarning(step, index) {
      if (step === 'review') {
        this.$el.querySelector(index ? `input[name=follow_up_${index}]` : 'input[name=resend_subject]')?.focus();
      } else this.onTab(step);
    },

    onTab(tab) {
      if (this.activeTab === 'content') this.syncEditorBeforeSubmit();
      this.activeTab = tab;
      this.$el.querySelector('.campaign-header')?.scrollIntoView({ block: 'start' });

      if (tab === 'content') {
        this.$nextTick(() => {
          this.$refs.contentEditor?.focusRichtext?.();
        });
      }

      window.history.replaceState(window.history.state, '', `#${tab}`);
    },

    syncActiveTabWithRouteHash() {
      const requestedTab = String(this.$route.hash || '').replace('#', '');
      const validTabs = ['campaign', 'audience', 'content', 'review', 'attribs', 'archive'];

      if (!validTabs.includes(requestedTab)) {
        return;
      }

      if (this.isNew && requestedTab !== 'campaign') {
        return;
      }

      this.activeTab = requestedTab === 'content' && this.hidesContentTab ? 'campaign' : requestedTab;
    },

    onFillArchiveMeta() {
      const archiveStr = `{"email": "email@domain.com", "name": "${this.$t('globals.fields.name')}", "attribs": {}}`;
      this.form.archiveMetaStr = this.$utils.getPref('campaign.archiveMetaStr') || JSON.stringify(JSON.parse(archiveStr), null, 4);
    },

    async onSubmit(typ) {
      if (this.saving) return false;
      const delivery = typ === 'running' || typ === 'scheduled';
      const resume = delivery && this.data.approvalRequired && this.data.status === 'paused';
      if (typ !== 'test' && !this.canEdit && !resume) return false;
      if (typ === 'update' && this.data.reviewState && !this.isUnsaved()) return true;
      if (this.form.testEnabled && this.detailsIssue) {
        this.$utils.toast(this.detailsIssue, 'is-danger');
        return false;
      }
      this.saving = true;
      try {
        // Send the saved, reviewed version without creating a new revision.
        if (delivery && this.data.reviewState && !this.isUnsaved()) {
          if (this.reviewIssue || this.estimating || (typ === 'running' ? !this.canStart : !this.canSchedule)) return false;
          await this.$api.changeCampaignStatus(this.data.id, typ);
          return this.$router.push({ name: 'campaigns' });
        }
        return await this.submitForm(typ);
      } finally {
        this.saving = false;
      }
    },

    async submitForm(typ) {
      this.syncEditorBeforeSubmit();
      this.form.tags = this.normalizeTagsArray(this.form.tags);
      this.form.includeTags = this.normalizeTagsArray(this.form.includeTags);
      this.form.excludeTags = this.normalizeTagsArray(this.form.excludeTags);
      await this.persistTagCatalogs();

      // Validate custom JSON headers.
      if (this.form.headersStr && this.form.headersStr !== '[]') {
        try {
          this.form.headers = JSON.parse(this.form.headersStr);
        } catch (e) {
          this.$utils.toast(e.toString(), 'is-danger');
          return;
        }
      } else {
        this.form.headers = [];
      }

      // Validate archive JSON body.
      if (this.form.archive && this.form.archiveMetaStr) {
        try {
          this.form.archiveMeta = JSON.parse(this.form.archiveMetaStr);
        } catch (e) {
          this.$utils.toast(e.toString(), 'is-danger');
          return;
        }
      }

      // Validate custom JSON attribs.
      let attribs = null;
      if (this.form.attribsStr && this.form.attribsStr.trim()) {
        try {
          attribs = JSON.parse(this.form.attribsStr);
        } catch (e) {
          this.$utils.toast(
            `${this.$t('subscribers.invalidJSON')}: ${e.toString()}`,
            'is-danger',

            3000,
          );
          return;
        }
      }
      if (!attribs || typeof attribs !== 'object') {
        attribs = {};
      }
      if (this.isPluginChannel) {
        attribs.channel_fields = { ...this.form.channelFields };
      }
      const preheader = String(this.form.preheader || '').trim();
      if (preheader) {
        attribs.preheader = preheader;
      } else {
        delete attribs.preheader;
      }
      if (this.form.embedImages) {
        attribs.embed_images = true;
      } else {
        delete attribs.embed_images;
      }
      this.form.attribs = attribs;

      switch (typ) {
        case 'scheduled':
        case 'running':
          if (typ === 'scheduled' ? !this.canSchedule : !this.canStart) return;
          if (this.reviewIssue || this.estimating) {
            this.$utils.toast(this.reviewIssue || 'Audience checks restarted. Review the updated count and confirm again.', 'is-warning');
            return false;
          }
          if (!await this.updateCampaign()) return false;
          await this.$api.changeCampaignStatus(this.data.id, typ);
          this.$router.push({ name: 'campaigns' });
          break;
        case 'create':
          return this.createCampaign();
        case 'test':
          if (this.canSend) return this.sendTest();
          return false;
        default:
          return this.updateCampaign(typ === 'autosave');
      }
    },

    applySegment(rules, sources) {
      this.onListsChange(rules.listRecordIds);
      this.form.includeTags = [...(rules.includeTags || [])];
      this.form.excludeTags = [...(rules.excludeTags || [])];
      this.form.nonOpenerSource = rules.nonOpenerSource || '';
      this.form.activityRules = normalizeActivityRules(rules.activityRules);
      this.form.engagement = rules.engagement || '';
      this.sourceOptions = sources || [];
    },

    getCampaign(id) {
      return this.$api.getCampaign(id).then((data) => {
        this.isHydratingCampaignForm = true;
        const batching = this.getBatching(data.attribs);
        const userAttribs = this.stripSystemAttribs(data.attribs);
        const preheader = typeof userAttribs.preheader === 'string' ? userAttribs.preheader : '';
        const nextForm = {
          ...this.form,
          ...data,
          deliveryRules: { gap: data.deliveryRules?.gap || 0, stop: data.deliveryRules?.stop || '', mode: data.deliveryRules?.mode || '',
            steps: (data.deliveryRules?.steps || []).map(step => ({ ...step })), prior: data.deliveryRules?.prior || [] },
          testEnabled: !!data.subjectB,
          subjectSettings: { percent: data.subjectSettings?.percent || 10, hours: data.subjectSettings?.hours || 24,
            metric: data.subjectSettings?.metric || 'opens' },
          activityRules: normalizeActivityRules(data.activityRules),
          fromEmail: data.fromEmail || this.form.fromEmail || this.serverConfig.from_email,
          archiveSlug: data.archiveSlug || '',
          headersStr: JSON.stringify(data.headers, null, 4),
          archiveMetaStr: data.archiveMeta ? JSON.stringify(data.archiveMeta, null, 4) : '{}',
          attribsStr: JSON.stringify(userAttribs, null, 4),
          channelFields: (data.attribs && data.attribs.channel_fields) || {},
          embedImages: data.attribs?.embed_images === true,
          preheader,
          batching,

          // The structure that is populated by editor input event.
          content: {
            contentType: data.contentType,
            body: data.body,
            bodySource: data.bodySource,
            templateId: data.templateId,
          },
        };
        nextForm.media = (nextForm.media || []).map((f) => {
          if (!f.id) {
            return { ...f, filename: `❌ ${f.filename}` };
          }
          return f;
        });

        this.form = nextForm;
        this.lastAutoFromEmail = nextForm.fromEmail || '';
        this.isAttachFieldVisible = this.form.media.length > 0;
        this.data = data;
        this.syncCampaignChannelFromMessenger();
        this.$nextTick(() => {
          this.savedState = this.editState;
          this.isHydratingCampaignForm = false;
        });
      });
    },

    syncCampaignChannelFromMessenger() {
      this.campaignChannel = channelGroup(this.channels, this.form.messenger);
    },

    sendTest() {
      const data = {
        id: this.data.id,
        record_id: this.data.id,
        name: this.form.name,
        subject: this.form.testEnabled && this.testVariant === 'B' ? this.form.subjectB : this.form.subject,
        from_email: this.form.fromEmail,
        messenger: this.form.messenger,
        type: 'regular',
        headers: this.form.headers,
        tags: this.form.tags,
        delivery_rules: this.deliveryPayload,
        resend_days: this.form.resendDays || 0,
        resend_subject: this.form.resendDays ? this.form.resendSubject : '',
        activity_rules: this.form.activityRules,
        engagement: this.form.engagement || '',
        non_opener_source: this.form.nonOpenerSource || '',
        include_tags: this.form.includeTags,
        exclude_tags: this.form.excludeTags,
        template_id: this.form.content.templateId,
        content_type: this.form.content.contentType,
        body: this.form.content.body,
        altbody: this.form.content.contentType !== 'plain' ? this.form.altbody : null,
        attribs: this.form.attribs,
        subscribers: this.form.testEmails,
        media_record_ids: this.form.media.map((m) => m.id).filter((id) => typeof id === 'string' && id.length > 0),
      };

      return this.$api.testCampaign(data).then(() => {
        this.testDialog = false;
        this.$utils.toast(this.$t('campaigns.testSent'));
      });
    },

    applyMessage(message) {
      this.form.subject = message.subject;
      this.form.preheader = message.preheader;
      this.form.altbody = message.altbody || null;
      this.form.content = {
        body: message.body, contentType: message.contentType,
        templateId: message.templateId || null, bodySource: message.bodySource || null,
      };
      this.messageRevision += 1;
      this.checks = null;
      this.$utils.toast('Message loaded. Review your changes before saving.');
    },

    createCampaign() {
      const data = {
        archiveSlug: this.form.subject,
        body: this.form.content.body,
        body_source: this.form.content.bodySource,
        altbody: this.form.content.contentType !== 'plain' ? this.form.altbody : null,
        name: this.form.name,
        subject: this.form.subject,
        subject_b: this.form.testEnabled ? this.form.subjectB.trim() : '',
        subject_settings: this.form.testEnabled ? this.form.subjectSettings : undefined,
        list_record_ids: this.form.lists
          .map((l) => l.id)
          .filter((id) => typeof id === 'string' && id.length > 0),
        from_email: this.form.fromEmail,
        content_type: this.form.content.contentType,
        template_id: this.form.content.templateId,
        messenger: this.form.messenger,
        type: 'regular',
        tags: this.form.tags,
        delivery_rules: this.deliveryPayload,
        resend_days: this.form.resendDays || 0,
        resend_subject: this.form.resendDays ? this.form.resendSubject : '',
        activity_rules: this.form.activityRules,
        engagement: this.form.engagement || '',
        non_opener_source: this.form.nonOpenerSource || '',
        include_tags: this.form.includeTags,
        exclude_tags: this.form.excludeTags,
        send_at: this.form.sendLater ? this.form.sendAtDate : null,
        headers: this.form.headers,
        attribs: this.form.attribs,
        batching: {
          enabled: this.form.batching.enabled,
          batch_size: this.form.batching.batchSize,
          repeat_value: this.form.batching.repeatValue,
          repeat_unit: this.form.batching.repeatUnit,
          days: this.form.batching.days,
          start_time: this.form.batching.startTime,
          end_time: this.form.batching.endTime,
          timezone: this.form.batching.timezone,
        },
        media_record_ids: this.form.media.map((m) => m.id).filter((id) => typeof id === 'string' && id.length > 0),
      };

      return this.$api.createCampaign(data).then((d) => {
        this.createdDraft = true;
        return this.$router.push({ name: 'campaign', hash: this.hidesContentTab ? '#review' : '#content', params: { id: d.id } });
      });
    },

    async updateCampaign(automatic = false) {
      const submitted = this.editState;
      const data = {
        archive_slug: this.form.archiveSlug,
        name: this.form.name,
        subject: this.form.subject,
        subject_b: this.form.testEnabled ? this.form.subjectB.trim() : '',
        subject_settings: this.form.testEnabled ? this.form.subjectSettings : undefined,
        list_record_ids: this.form.lists
          .map((l) => l.id)
          .filter((id) => typeof id === 'string' && id.length > 0),
        from_email: this.form.fromEmail,
        messenger: this.form.messenger,
        type: 'regular',
        tags: this.form.tags,
        delivery_rules: this.deliveryPayload,
        resend_days: this.form.resendDays || 0,
        resend_subject: this.form.resendDays ? this.form.resendSubject : '',
        activity_rules: this.form.activityRules,
        engagement: this.form.engagement || '',
        non_opener_source: this.form.nonOpenerSource || '',
        include_tags: this.form.includeTags,
        exclude_tags: this.form.excludeTags,
        send_at: this.form.sendLater ? this.form.sendAtDate : null,
        headers: this.form.headers,
        attribs: this.form.attribs,
        batching: {
          enabled: this.form.batching.enabled,
          batch_size: this.form.batching.batchSize,
          repeat_value: this.form.batching.repeatValue,
          repeat_unit: this.form.batching.repeatUnit,
          days: this.form.batching.days,
          start_time: this.form.batching.startTime,
          end_time: this.form.batching.endTime,
          timezone: this.form.batching.timezone,
        },
        template_id: this.form.content.templateId,
        content_type: this.form.content.contentType,
        body: this.form.content.body,
        body_source: this.form.content.bodySource,
        altbody: this.form.content.contentType !== 'plain' ? this.form.altbody : null,
        archive: this.form.archive,
        archive_template_id: this.form.archiveTemplateId,
        archive_meta: this.form.archiveMeta,
        media_record_ids: this.form.media.map((m) => m.id).filter((id) => typeof id === 'string' && id.length > 0),
      };

      const d = await this.$api.updateCampaign(this.data.id, data);
      // Keep edits made while the network request was in flight.
      if (this.editState !== submitted) {
        this.savedState = submitted;
        this.$utils.toast('New edits are still unsaved. Review them before continuing.', 'is-warning');
        return false;
      }
      const userAttribs = this.stripSystemAttribs(d.attribs);
      this.data = d;
      if (!this.selectedListIds.length && d.lists?.length) this.form.lists = d.lists;
      this.form.embedImages = d.attribs?.embed_images === true;
      this.form.archiveSlug = d.archiveSlug;
      this.form.attribsStr = JSON.stringify(userAttribs, null, 4);
      this.form.batching = this.getBatching(d.attribs);
      await this.$nextTick();
      this.savedState = this.editState;
      if (!automatic) this.$utils.toast(this.$t('globals.messages.updated', { name: d.name }));
      return true;
    },

    onUpdateCampaignArchive() {
      if (this.isEditing && this.canEdit) {
        return;
      }

      const data = {
        archive: this.form.archive,
        archive_template_id: this.form.archiveTemplateId,
        archive_meta: JSON.parse(this.form.archiveMetaStr),
        archive_slug: this.form.archiveSlug,
      };

      this.$api.updateCampaignArchive(this.data.id, data).then((d) => {
        this.form.archiveSlug = d.archiveSlug;
      });
    },

    // Save the reviewed settings before starting or scheduling delivery.
    startCampaign() {
      if (!this.canStart && !this.canSchedule) {
        return;
      }

      const status = this.canSchedule ? 'scheduled' : 'running';
      this.$utils.confirm(
        [
          this.canSchedule ? 'Schedule this campaign?' : 'Start sending this campaign?',
          this.audienceCount !== null ? `Estimated recipients: ${this.$utils.formatNumber(this.audienceCount)}.` : '',
          ...describeActivity(this.form, this.sourceOptions),
          this.testSummary,
          this.estimateRequest?.review && !this.checks ? 'Pre-send checks are incomplete.' : '',
          this.warnings.length ? `Pre-send warnings still open (${this.warnings.length}).` : '',
          this.followUps.length ? `Up to ${this.followUps.length} follow-up${this.followUps.length === 1 ? '' : 's'} for ${this.form.deliveryRules.mode ? 'readers who opened without clicking' : 'non-openers'}.` : '',
          this.form.deliveryRules.gap ? `Minimum time between emails is ${this.form.deliveryRules.gap} hours.` : '',
        ].filter(Boolean).join(' '),
        () => this.onSubmit(status),
      );
    },

    recoverCampaign() {
      if (!this.canRecover) {
        return;
      }

      this.$api.getCampaignRecover(this.data.id).then((stats) => {
        const message = this.$t('campaigns.confirmRecover', {
          missing: this.$utils.formatNumber(stats.missing),
          sent: this.$utils.formatNumber(stats.sent),
          ledger: this.$utils.formatNumber(stats.ledgerTotal),
          eligible: this.$utils.formatNumber(stats.eligible),
        });

        this.$utils.confirm(message, () => {
          this.$api.recoverCampaign(this.data.id).then(() => {
            this.$router.push({ name: 'campaigns' });
          });
        });
      });
    },

    setStatus(status) {
      return this.$api.changeCampaignStatus(this.data.id, status).then((d) => {
        this.data = d;
      });
    },

    unscheduleCampaign() {
      this.$api.changeCampaignStatus(this.data.id, 'draft').then((d) => {
        this.data = d;
      });
    },
  },

  computed: {
    // Between batches the campaign is stored as scheduled with send_at on
    // the next batch, so "Scheduled" alone hides that it is mid-send.
    sendingInBatches() {
      return isSendingInBatches(this.data);
    },

    batchProgress() {
      return sendProgress(this.data);
    },

    ...mapState(['serverConfig', 'loading', 'lists', 'templates']),

    steps() {
      const steps = [{ id: 'campaign', label: 'Details' }, { id: 'audience', label: 'Audience' }];
      if (!this.hidesContentTab) steps.push({ id: 'content', label: this.$t('campaigns.content') });
      steps.push({ id: 'review', label: this.canSend && this.canEdit ? 'Review & send' : 'Review' });
      return steps;
    },

    stepIndex() {
      return this.steps.findIndex((step) => step.id === this.activeTab);
    },

    nextStep() {
      const next = this.steps[this.stepIndex + 1];
      if (!next || this.stepIndex < 0) return '';
      if (this.isNew && this.activeTab === 'audience') return 'Create draft & continue';
      if (this.data.status === 'draft' && this.isUnsaved()) return 'Save & continue';
      return `Continue to ${next.label.toLowerCase()}`;
    },

    editState() {
      const f = this.form;
      return JSON.stringify([
        f.name, f.subject, f.preheader, f.fromEmail, f.messenger, f.channelFields, f.tags, f.headersStr,
        f.attribsStr, this.selectedListIds, f.includeTags, f.excludeTags, f.nonOpenerSource || '', f.engagement, f.activityRules,
        f.content, f.embedImages, f.altbody, f.media.map((m) => m.id), f.sendLater, f.sendAtDate,
        this.deliveryPayload, f.testEnabled && f.subjectSettings, f.testEnabled, f.testEnabled ? f.subjectB : '', f.resendDays, f.resendDays ? f.resendSubject : '', f.batching, f.archive, f.archiveSlug,
        f.archiveTemplateId, f.archiveMetaStr,
      ]);
    },

    detailsIssue() {
      if (this.form.testEnabled) {
        if (!this.form.subjectB?.trim() || this.form.subjectB.trim() === this.form.subject?.trim()) return 'Enter a different subject B in Details.';
        if (!this.canTrackOpens || this.form.messenger !== 'email' || this.form.batching.enabled) return 'Subject tests need email, individual tracking and batching turned off.';
      }
      if (!this.form.name?.trim()) return 'Enter a campaign name in Details.';
      if (!this.isSmsChannel && !this.form.subject?.trim()) return 'Enter a subject in Details.';
      return '';
    },

    sequenceDepth() {
      return this.form.deliveryRules.prior.length;
    },

    deliveryLocked() {
      return !this.canEdit || (!this.isNew && this.data.status !== 'draft' && !this.canSend);
    },

    frequencyOptions() {
      return [0, 24, 48, 72, 168].map(value => ({ value, title: value ? (value === 168 ? '7 days' : value + ' hours') : 'No limit' }));
    },

    deliveryPayload() {
      const { gap, mode, prior, steps, stop } = this.form.deliveryRules;
      return { gap, stop: this.form.resendDays ? (stop || '').trim() : '', mode: this.form.resendDays || this.sequenceDepth ? mode : '', prior, steps: this.form.resendDays ? steps : [] };
    },

    followUps() {
      const f = this.form;
      return f.resendDays ? [{ days: f.resendDays, subject: f.resendSubject }, ...f.deliveryRules.steps] : [];
    },

    reviewIssue() {
      if (this.data.approvalRequired && (this.data.reviewState !== 'approved' || this.isUnsaved())) {
        return 'A teammate must approve the saved draft before delivery.';
      }
      if (this.detailsIssue) return this.detailsIssue;
      if (!this.hasAudience) return 'Choose a list or include a subscriber tag in Audience.';
      if (!this.hidesContentTab && !this.form.content.body?.trim()) return 'Add a message in Content.';
      if (this.form.sendLater && (!this.form.sendAtDate || this.form.sendAtDate <= new Date())) return 'Choose a future delivery time.';
      if (this.form.deliveryRules.gap && this.form.messenger !== 'email') return 'Remove the frequency limit in Audience or choose email.';
      if (this.followUps.some(step => step.days * 24 < this.form.deliveryRules.gap)) return 'Choose delays at least as long as the minimum time between emails.';
      if (this.followUps.some(step => !step.subject?.trim())) return 'Enter a subject for the automatic resend.';
      if (this.form.resendDays && ((this.form.nonOpenerSource && !this.sequenceDepth) || !this.canTrackOpens || this.form.messenger !== 'email')) {
        return 'Turn off automatic resend or select an original email with individual tracking.';
      }
      if (this.form.nonOpenerSource && this.form.messenger !== 'email') return 'Choose email in Details or remove the activity filter in Audience.';
      if (conditions(this.form).some((r) => !this.activities.some((a) => a.value === r.activity))) return 'Choose an available activity filter in Audience.';
      if (this.canStart && !this.estimating && this.audienceCount === 0) return 'No recipients currently match. Check your audience or schedule for later.';
      return '';
    },

    testLocked() {
      return !this.canEdit || (!this.isNew && this.data.status !== 'draft');
    },
    testShares() {
      return Array.from({ length: 45 }, (_, i) => ({ value: i + 1, title: `${i + 1}% each` }));
    },
    testDurations() {
      return Array.from({ length: 168 }, (_, i) => ({ value: i + 1, title: i === 0 ? '1 hour' : `${i + 1} hours` }));
    },
    testMetrics() {
      return [{ title: 'Unique open rate', value: 'opens' }, { title: 'Unique click rate', value: 'clicks' },
        { title: 'Manual selection', value: 'manual' }];
    },
    testPlan() {
      const { percent, hours, metric } = this.form.subjectSettings;
      const duration = hours === 1 ? '1 hour' : `${hours} hours`;
      const allocation = `Randomly test ${percent}% per subject and hold back about ${100 - 2 * percent}%.`;
      if (metric === 'manual') return `${allocation} After ${duration}, delivery pauses until a sender chooses a winner in Review.`;
      return `${allocation} After ${duration}, the higher unique ${metric === 'clicks' ? 'click' : 'open'} rate wins. A wins ties.`;
    },
    testSummary() {
      if (!this.form.testEnabled) return '';
      const result = this.data.subjectTest;
      if (result?.winner) return `Subject ${result.winner} selected.`;
      if (this.data.status === 'cancelled') return 'Subject test cancelled.';
      if (result?.awaiting) return 'Waiting for a sender to choose a winner.';
      if (result?.decideAt) return `Measurement ends ${new Date(result.decideAt).toLocaleString()}.`;
      if (this.audienceCount === null || this.estimating || !this.canEdit) return this.testPlan;
      if (this.audienceCount < 3) return this.form.subjectSettings.metric === 'manual'
        ? 'Fewer than three recipients. Choose a subject manually before delivery.' : 'Fewer than three recipients. Only subject A will be sent.';
      const size = Math.max(1, Math.floor(this.audienceCount * this.form.subjectSettings.percent / 100));
      return `${this.testPlan} Estimated groups of ${size} each, with ${this.audienceCount - 2 * size} recipients remaining.`;
    },

    reviewRows() {
      const f = this.form;
      const reach = this.estimating ? 'Counting recipients…' : this.audienceCount === null
        ? 'Estimate unavailable' : `${this.$utils.formatNumber(this.audienceCount)} estimated ${this.audienceCount === 1 ? 'recipient' : 'recipients'}`;
      const rows = [
        { id: 'campaign', label: this.isSmsChannel ? 'Campaign' : 'Subject', title: this.isSmsChannel ? f.name : f.subject,
          lines: [f.testEnabled && `Subject B · ${f.subjectB}`, this.testSummary, f.preheader, [f.messenger, f.fromEmail].filter(Boolean).join(' · ')].filter(Boolean) },
        { id: 'audience', label: 'Audience', title: this.canEdit ? reach : `${this.$utils.formatNumber(this.data.sent || 0)} sent`,
          lines: [
            f.lists.length > 2 ? `${f.lists.length} lists` : f.lists.map((list) => list.name).join(', '),
            ...describeActivity(f, this.sourceOptions),
            f.deliveryRules.gap && `Skip recipients emailed within ${f.deliveryRules.gap} hours`,
            f.includeTags?.length && `Include any of: ${f.includeTags.join(', ')}`,
            f.excludeTags?.length && `Exclude: ${f.excludeTags.join(', ')}`,
          ].filter(Boolean) },
      ];
      if (!this.hidesContentTab) rows.push({
        id: 'content', label: 'Content', title: this.contentTypes[f.content.contentType] || f.content.contentType,
        lines: f.media.map((m) => m.filename),
      });
      return rows;
    },

    deliverySummary() {
      if (!this.canEdit && this.data.status) return this.$t(`campaigns.status.${this.data.status}`);
      if (!this.form.sendLater) return this.canSend ? 'Send when you confirm.' : 'No delivery time selected.';
      if (!this.form.sendAtDate) return 'Select a date and time below.';
      return `${this.form.sendAtDate.toLocaleString()} · ${Intl.DateTimeFormat().resolvedOptions().timeZone}`;
    },

    canManage() {
      return this.$can('campaigns:manage_all', 'campaigns:manage');
    },

    canSend() {
      return this.canManage && this.$can('campaigns:send');
    },

    canEdit() {
      if (this.data.approvalRequired && this.data.status !== 'draft') return false;
      return this.canManage && !this.data.subjectTest && (this.isNew || this.data.status === 'draft'
        || this.data.status === 'paused' || (this.canSend && this.data.status === 'scheduled'));
    },

    canSchedule() {
      return this.canSend && !this.data.subjectTest && (this.data.status === 'draft' || this.data.status === 'paused') && (this.form.sendLater && this.form.sendAtDate);
    },

    canUnSchedule() {
      return !this.data.subjectTest && this.data.status === 'scheduled' && !this.sendingInBatches;
    },

    // Between batches the server allows pause and cancel, not unschedule.
    canStopBatches() {
      return this.sendingInBatches && this.$can('campaigns:manage', 'campaigns:manage_all');
    },

    canStart() {
      return this.canSend && !this.data.subjectTest && (this.data.status === 'draft' || this.data.status === 'paused') && !this.form.sendLater;
    },

    canRecover() {
      return this.canSend && !this.data.subjectTest?.awaiting && (this.data.status === 'paused' || this.data.status === 'finished');
    },

    canArchive() {
      return this.data.status !== 'cancelled' && this.data.type !== 'optin';
    },

    selectedLists() {
      if (this.selListIDs.length === 0 || !this.lists.results) {
        return [];
      }

      return this.availableLists.filter((l) => (
        this.selListIDs.indexOf(l.listValue) > -1
      ));
    },

    availableLists() {
      return Array.isArray(this.lists && this.lists.results)
        ? this.lists.results.map((list) => ({
          ...list,
          listValue: list.id,
        }))
        : [];
    },

    hasAudience() {
      return this.selectedListIds.length > 0 || (this.data.type !== 'optin'
        && this.form.includeTags?.some((tag) => typeof tag === 'string' && tag.trim()));
    },

    selectedListIds() {
      return Array.isArray(this.form.lists)
        ? this.form.lists.map((list) => String(list.id))
        : [];
    },

    availableMessengers() {
      const messengers = this.serverConfig && Array.isArray(this.serverConfig.messengers)
        ? this.serverConfig.messengers
        : [];

      return messengers.length > 0 ? messengers : ['email'];
    },

    channels() {
      return this.serverConfig?.channels || [];
    },

    currentChannel() {
      return findChannel(this.channels, this.form.messenger);
    },

    isPluginChannel() {
      return String(this.form.messenger || '').startsWith('ch:');
    },

    isWhatsApp() {
      return this.form.messenger === 'ch:whatsapp';
    },

    usesWhatsAppTemplates() {
      return this.isWhatsApp && Boolean(this.serverConfig?.whatsapp?.capabilities?.templates);
    },

    // Some channels send something else, such as a provider-side template.
    hidesContentTab() {
      return (this.currentChannel && this.currentChannel.campaign_body) === 'none';
    },

    channelFieldDefs() {
      return (this.currentChannel && this.currentChannel.campaign_fields) || [];
    },

    testRecipientHelp() {
      if (this.isPluginChannel) {
        return this.$t('campaigns.testChannelHelp', {
          label: (this.currentChannel && this.currentChannel.address_label) || this.$t('plugins.address'),
        });
      }
      return this.isSmsChannel ? this.$t('campaigns.testPhonesHelp') : this.$t('campaigns.testEmails');
    },

    pluginChannelOptions() {
      return pluginChannels(this.channels);
    },

    emailMessengerOptions() {
      return messengersInGroup(this.channels, this.availableMessengers, EMAIL_GROUP);
    },

    smsMessengerOptions() {
      return messengersInGroup(this.channels, this.availableMessengers, SMS_GROUP);
    },

    displayedMessengers() {
      if (!this.showChannelPicker) {
        return this.availableMessengers;
      }

      const options = messengersInGroup(this.channels, this.availableMessengers, this.campaignChannel);

      return options.length > 0 ? options : this.availableMessengers;
    },

    defaultEmailMessenger() {
      return this.emailMessengerOptions[0] || this.availableMessengers[0] || 'email';
    },

    hasSmsMessengers() {
      return this.smsMessengerOptions.length > 0;
    },

    smsChannelSelectable() {
      return this.hasSmsMessengers;
    },

    smsChannelDisabledHint() {
      return this.smsChannelSelectable ? '' : this.$t('campaigns.channelSmsConfigureHint');
    },

    isSmsChannel() {
      return this.isSmsMessenger(this.form.messenger);
    },

    showChannelPicker() {
      if (this.isNew) {
        return true;
      }
      return this.isEditing && this.data && this.data.status === 'draft';
    },

    isMessengerFieldLocked() {
      return this.isEditing && this.data && this.data.status !== 'draft';
    },

    editorContentTypes() {
      if (this.isSmsChannel) {
        return { plain: this.contentTypes.plain };
      }
      return this.contentTypes;
    },

    batchRepeatUnits() {
      return [
        { title: this.$t('campaigns.batchRepeatQuarterHours'), value: 'quarter_hours' },
        { title: this.$t('campaigns.batchRepeatHours'), value: 'hours' },
        { title: this.$t('campaigns.batchRepeatDays'), value: 'days' },
      ];
    },

    batchDayOptions() {
      return [
        { label: this.$t('globals.days.shortMon'), value: 'mon' },
        { label: this.$t('globals.days.shortTue'), value: 'tue' },
        { label: this.$t('globals.days.shortWed'), value: 'wed' },
        { label: this.$t('globals.days.shortThu'), value: 'thu' },
        { label: this.$t('globals.days.shortFri'), value: 'fri' },
        { label: this.$t('globals.days.shortSat'), value: 'sat' },
        { label: this.$t('globals.days.shortSun'), value: 'sun' },
      ];
    },

    smtpSenders() {
      if (!this.serverConfig || !Array.isArray(this.serverConfig.smtp_senders)) {
        return [];
      }

      return this.serverConfig.smtp_senders.map((sender) => ({
        messenger: sender.messenger,
        name: sender.name,
        fromAddresses: Array.isArray(sender.from_addresses) ? sender.from_addresses : [],
        defaultFromEmail: sender.default_from_email || '',
      }));
    },

    availableFromAddresses() {
      const global = this.serverConfig.from_emails || [this.serverConfig.from_email];
      const addresses = this.smtpSenders.flatMap((server) => server.fromAddresses);
      return [...new Set([...global, ...addresses].filter(Boolean))];
    },

    senderWarning() {
      if (this.form.messenger !== 'email') return '';
      return senderWarning(this.form.fromEmail, this.serverConfig);
    },

    contentTypeOptions() {
      return Object.entries(this.contentTypes).map(([value, title]) => ({ value, title }));
    },

    testEmailsInput: {
      get() {
        return Array.isArray(this.form.testEmails) ? this.form.testEmails.join(', ') : '';
      },
      set(value) {
        this.form.testEmails = value
          .split(/[\n,]/)
          .map((email) => email.trim())
          .filter(Boolean)
          .filter((email, index, all) => all.indexOf(email) === index);
      },
    },

    archiveTemplates() {
      return this.templates.filter((t) => t.type === 'campaign');
    },

    activities() {
      return activitiesFor(this.canTrackOpens);
    },

    canTrackOpens() {
      return this.serverConfig.privacy?.individual_tracking && !this.serverConfig.privacy?.disable_tracking;
    },

    canPreviewRecipients() {
      const messenger = this.form.messenger || '';
      return !!this.audienceRequest && this.$can('subscribers:get', 'subscribers:get_all')
        && (messenger === 'email' || messenger.startsWith('email-') || messenger === 'quo');
    },

    estimateRequest() {
      const req = this.audienceRequest;
      // Pre-send checks don't apply once batches have started going out.
      if (!req || !req.id || this.activeTab !== 'review' || this.hidesContentTab || this.sendingInBatches
        || !(req.messenger === 'email' || req.messenger?.startsWith('email-'))) return req;
      const f = this.form;
      return { ...req, review: {
        subject: f.subject, subject_b: f.testEnabled ? f.subjectB : '',
        resend_subject: f.resendDays ? f.resendSubject : '', steps: f.resendDays ? f.deliveryRules.steps : [],
        body: f.content.body, content_type: f.content.contentType, template_id: f.content.templateId,
      } };
    },

    warnings() {
      return this.estimateRequest?.review ? campaignWarnings(this.form, this.checks) : [];
    },

    audienceRequest() {
      if (!this.canEdit || !this.hasAudience) return null;
      return {
        id: this.data.id || '',
        type: this.data.type || 'regular',
        messenger: this.form.messenger,
        list_record_ids: this.selectedListIds,
        delivery_rules: { gap: this.form.deliveryRules.gap, prior: this.form.deliveryRules.prior,
          mode: this.sequenceDepth ? this.form.deliveryRules.mode : '' },
        include_tags: this.form.includeTags,
        exclude_tags: this.form.excludeTags,
        activity_rules: this.form.activityRules,
        engagement: this.form.engagement || '',
        non_opener_source: this.form.nonOpenerSource || '',
      };
    },

    editorKey() {
      return `${this.messageRevision}-${this.data.id || 'new'}-${this.form.content.contentType}-${this.form.content.templateId || 'none'}`;
    },
  },

  beforeRouteLeave() {
    if (this.isUnsaved()) {
      return new Promise((resolve) => {
        this.$utils.confirm(
          this.$t('globals.messages.confirmDiscard'),
          () => resolve(true),
          () => resolve(false),
        );
      });
    }
    return true;
  },

  watch: {
    estimateRequest: {
      deep: true,
      immediate: true,
      handler: 'refreshAudience',
    },
    selectedLists() {
      this.form.lists = this.selectedLists;
    },

    // eslint-disable-next-line func-names
    'form.messenger': function (nextMessenger, prevMessenger) {
      if (this.isHydratingCampaignForm || nextMessenger === prevMessenger) {
        return;
      }
      this.applyDefaultFromEmailForMessenger(true);
      if (this.showChannelPicker) {
        this.campaignChannel = channelGroup(this.channels, nextMessenger);
      }

      // Swap the template to one matching the new channel so a stale
      // HTML-email template isn't carried over into an SMS campaign (or
      // vice-versa).
      const desiredType = templateTypeFor(this.channels, nextMessenger);
      const templates = Array.isArray(this.templates) ? this.templates : [];
      const current = templates.find((t) => t.id === this.form.content.templateId);
      if (current && current.type !== desiredType) {
        const next = templates.find((t) => t.isDefault === true && t.type === desiredType)
          || templates.find((t) => t.type === desiredType)
          || null;
        this.form.content.templateId = next ? next.id : null;
      } else if (!current && this.isNew) {
        const next = templates.find((t) => t.isDefault === true && t.type === desiredType);
        if (next) {
          this.form.content.templateId = next.id;
        }
      }
    },

    // eslint-disable-next-line func-names
    campaignChannel(val, prev) {
      if (this.isHydratingCampaignForm || val === prev) {
        return;
      }
      if (val !== EMAIL_GROUP) {
        if (channelGroup(this.channels, this.form.messenger) !== val) {
          const [nextMessenger] = messengersInGroup(this.channels, this.availableMessengers, val);
          if (nextMessenger) {
            this.form.messenger = nextMessenger;
          }
        }
        this.form.content.contentType = 'plain';
      } else {
        if (this.isSmsMessenger(this.form.messenger)) {
          this.form.messenger = this.defaultEmailMessenger;
        }
        if (this.form.content.contentType === 'plain' && this.isNew) {
          this.form.content.contentType = 'richtext';
        }
      }
    },

    // eslint-disable-next-line func-names
    'data.sendAt': function () {
      if (this.data.sendAt !== null) {
        this.form.sendLater = true;
        this.form.sendAtDate = dayjs(this.data.sendAt).toDate();
      } else {
        this.form.sendLater = false;
        this.form.sendAtDate = null;
      }
    },
  },

  mounted() {
    window.onbeforeunload = () => this.isUnsaved() || null;

    // New campaign.
    const { id } = this.$route.params;
    if (id === 'new') {
      this.isNew = true;

      if (this.$route.query.list_record_id) {
        let recordIds = [];
        if (typeof this.$route.query.list_record_id === 'object') {
          recordIds = this.$route.query.list_record_id;
        } else {
          recordIds = [this.$route.query.list_record_id];
        }

        this.selListIDs = recordIds.filter((v) => typeof v === 'string' && v.length > 0);
      }
    } else {
      if (typeof id !== 'string' || id.trim() === '') {
        this.$utils.toast(this.$t('campaigns.invalid'));
        return;
      }

      this.isEditing = true;
    }

    // Get templates list and pick the appropriate default per channel.
    this.$api.getTemplates().then((data) => {
      if (!Array.isArray(data) || data.length === 0) {
        return;
      }
      if (this.form.content.templateId) {
        return;
      }
      const desiredType = templateTypeFor(this.channels, this.form.messenger);
      const tpl = data.find((i) => i.isDefault === true && i.type === desiredType);
      if (tpl) {
        this.form.content.templateId = tpl.id;
      }
    });

    // Fetch campaign.
    if (this.isEditing) {
      this.syncActiveTabWithRouteHash();
      this.getCampaign(id).then(() => {
        this.syncActiveTabWithRouteHash();
      });
    } else {
      this.form.messenger = this.defaultEmailMessenger;
      this.applyDefaultFromEmailForMessenger(true);
    }

    this.$nextTick(() => {
      const queryChannel = String(this.$route.query.channel || '');
      const [queryMessenger] = messengersInGroup(this.channels, this.availableMessengers, queryChannel);
      if (this.isNew && queryChannel !== EMAIL_GROUP && queryMessenger) {
        this.isHydratingCampaignForm = true;
        this.campaignChannel = queryChannel;
        this.form.messenger = queryMessenger;
        this.form.content.contentType = 'plain';
        this.$nextTick(() => {
          this.isHydratingCampaignForm = false;
        });
      }
      if (this.$refs.focus && typeof this.$refs.focus.focus === 'function') {
        this.$refs.focus.focus();
      }
    });

    this.$events.$on('campaign.update', () => {
      this.onSubmit('update');
    });
    this.loadSubscriberTagsCatalog();
    this.loadCampaignTagsCatalog();
  },

  beforeUnmount() {
    clearTimeout(this.estimateTimer);
    this.estimateSeq += 1;
    window.onbeforeunload = null;
    this.$events.$off('campaign.update');
  },
};
</script>

<style scoped>
.batch-progress {
  max-width: 24rem;
}


.campaign-form-panel {
  background: rgb(var(--v-theme-surface));
  border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  border-radius: 16px;
  padding: 24px;
}

.campaign-form-panel, .campaign-navigation { max-width: 900px; margin-inline: auto; }
.campaign-navigation { margin-top: 20px; padding-bottom: 24px; }
.step-number {
  display: inline-grid;
  place-items: center;
  border: 1px solid currentColor;
  border-radius: 50%;
  width: 22px;
  height: 22px;
  margin-inline-end: 8px;
  font-size: 12px;
}
.v-tab--selected .step-number { background: rgb(var(--v-theme-primary)); color: rgb(var(--v-theme-on-primary)); }
.review-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 0;
  overflow-wrap: anywhere;
  border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}

@media (max-width: 600px) {
  .campaign-form-panel { padding: 16px; }
  .check-warning { flex-wrap: wrap; }
  .check-warning > span { flex-basis: calc(100% - 32px); overflow-wrap: anywhere; }
  .check-warning > button { margin-inline-start: 30px; }
  .inline-meta { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 4px; }
  .campaign-tabs :deep(.v-tab) { padding-inline: 12px; }
}

.action-btn {
  min-width: 170px;
}

.campaign-tabs {
  border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}

.inline-meta {
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
  font-size: 0.8rem;
  min-width: 0;
  overflow-wrap: anywhere;
}

.send-at-field {
  display: flex;
  flex-direction: column;
}

.send-at-help {
  margin-top: -6px;
  padding-left: 4px;
}

.form-help {
  color: rgba(var(--v-theme-on-surface), 0.68);
  font-size: 0.875rem;
  margin: 6px 0 20px;
  line-height: 1.6;
}

.attachment-card {
  border-style: dashed;
}

.templating-link {
  color: rgb(var(--v-theme-primary));
  text-decoration: none;
}

.templating-link:hover {
  text-decoration: underline;
}

@media (max-width: 959px) {
  .campaign-actions {
    margin-top: 12px;
  }

  .action-btn {
    width: 100%;
  }
}
</style>

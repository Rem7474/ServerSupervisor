<template>
  <div>
    <div class="page-header mb-4">
      <div class="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3">
        <div>
          <div class="page-pretitle">
            <router-link
              to="/"
              class="text-decoration-none"
            >
              {{ t('nav.sections.control.items.dashboard') }}
            </router-link>
            <span class="text-muted mx-1">/</span>
            <span>{{ t('host.addHostTitle') }}</span>
          </div>
          <h1 class="page-title">
            {{ t('host.addHostTitle') }}
          </h1>
          <div class="text-secondary">
            {{ t('host.registerNewHostDesc') }}
          </div>
        </div>
        <router-link
          to="/"
          class="btn"
        >
          {{ t('host.backToDashboard') }}
        </router-link>
      </div>
    </div>

    <div class="row justify-content-center">
      <div class="col-12 col-md-8 col-lg-6">
        <ul
          v-if="!result"
          class="nav nav-pills mb-3"
        >
          <li class="nav-item">
            <button
              type="button"
              class="nav-link"
              :class="{ active: mode === 'manual' }"
              @click="mode = 'manual'"
            >
              {{ t('host.manualAddTab') }}
            </button>
          </li>
          <li class="nav-item">
            <button
              type="button"
              class="nav-link"
              :class="{ active: mode === 'scan' }"
              @click="mode = 'scan'"
            >
              {{ t('host.scanSubnetTab') }}
            </button>
          </li>
        </ul>

        <div
          v-if="mode === 'scan' && !result"
          class="card"
        >
          <div class="card-body">
            <NetworkDiscoveryPanel @done="finishAdd" />
          </div>
        </div>

        <div
          v-else
          class="card"
        >
          <div class="card-body">
            <form
              v-if="!result"
              @submit.prevent="handleSubmit"
            >
              <div class="mb-3">
                <label
                  class="form-label"
                  for="host-name"
                >{{ t('host.nameAliasLabel') }}</label>
                <input
                  id="host-name"
                  v-model="form.name"
                  type="text"
                  :class="['form-control', touched.name && !form.name.trim() ? 'is-invalid' : '']"
                  required
                  :placeholder="t('host.namePlaceholder')"
                  @blur="touched.name = true"
                >
                <div
                  v-if="touched.name && !form.name.trim()"
                  class="invalid-feedback"
                >
                  {{ t('host.fieldRequired') }}
                </div>
              </div>
              <div class="mb-3">
                <label
                  class="form-label"
                  for="host-ip"
                >{{ t('host.ipAddressLabel') }}</label>
                <div class="input-group">
                  <input
                    id="host-ip"
                    v-model="form.ip_address"
                    type="text"
                    :class="['form-control', touched.ip_address && isValidIp === false ? 'is-invalid' : touched.ip_address && isValidIp ? 'is-valid' : '']"
                    required
                    placeholder="192.168.1.100"
                    autocapitalize="none"
                    autocorrect="off"
                    spellcheck="false"
                    inputmode="url"
                    @blur="touched.ip_address = true"
                  >
                  <button
                    type="button"
                    class="btn"
                    :class="{ active: showGuestPicker }"
                    :title="t('host.choosePveHostTooltip')"
                    @click="toggleGuestPicker"
                  >
                    <IconServer2 :size="16" />
                  </button>
                </div>
                <div
                  v-if="ipFeedback"
                  class="invalid-feedback d-block"
                >
                  {{ ipFeedback }}
                </div>

                <div
                  v-if="showGuestPicker"
                  class="card card-sm mt-2"
                  data-test="guest-picker"
                >
                  <div class="card-body">
                    <input
                      v-model="guestSearch"
                      type="text"
                      class="form-control form-control-sm mb-2"
                      :placeholder="t('host.searchPveHostPlaceholder')"
                      :autofocus="!isTouch"
                      autocapitalize="none"
                      autocorrect="off"
                      spellcheck="false"
                      enterkeyhint="search"
                    >
                    <div
                      v-if="guestsLoading"
                      class="text-secondary small py-2"
                    >
                      {{ t('host.loadingPveHosts') }}
                    </div>
                    <div
                      v-else-if="guestsError"
                      class="text-danger small py-2"
                    >
                      {{ guestsError }}
                    </div>
                    <div
                      v-else-if="!filteredGuestIPOptions.length"
                      class="text-secondary small py-2"
                    >
                      {{ t('host.noPveHostsAvailable') }}
                    </div>
                    <div
                      v-else
                      class="list-group list-group-flush dropdown-menu-scrollable overflow-y-auto"
                    >
                      <button
                        v-for="option in filteredGuestIPOptions"
                        :key="`${option.guest.guest_id}-${option.ip}`"
                        type="button"
                        class="list-group-item list-group-item-action d-flex align-items-center gap-2 px-2"
                        data-test="guest-picker-item"
                        @click="pickGuestIP(option)"
                      >
                        <span class="fw-medium">{{ option.guest.name }}</span>
                        <span class="text-secondary small">
                          {{ option.guest.node }} · {{ option.guest.guest_type === 'lxc' ? 'LXC' : 'VM' }}
                        </span>
                        <span class="ms-auto flex-shrink-0 font-monospace small text-secondary">{{ option.ip }}</span>
                      </button>
                    </div>
                  </div>
                </div>
              </div>
              <div class="mb-3">
                <label
                  class="form-label"
                  for="host-tags"
                >{{ t('host.tagsOptionalLabel') }}</label>
                <input
                  id="host-tags"
                  v-model="form.tags"
                  type="text"
                  class="form-control"
                  placeholder="prod, site-lyon"
                  autocapitalize="none"
                  autocorrect="off"
                  spellcheck="false"
                >
                <div class="form-hint">
                  {{ t('host.tagsHintFilter') }}
                </div>
              </div>

              <div
                v-if="error"
                class="alert alert-danger"
                role="alert"
              >
                {{ error }}
              </div>

              <div class="text-secondary small mb-3">
                {{ t('host.osHostnameAutoNote') }}
              </div>

              <button
                type="submit"
                class="btn btn-primary w-100"
                :disabled="loading"
              >
                {{ loading ? t('host.savingLabel') : t('host.registerHostButton') }}
              </button>
            </form>

            <div
              v-else
              role="alert"
            >
              <div class="mb-3">
                <div class="fw-semibold">
                  {{ t('host.hostRegisteredSuccess') }}
                </div>
                <div class="text-secondary small">
                  {{ t('host.keyNotShownAgain') }}
                </div>
              </div>

              <!-- Agent connection status -->
              <div
                class="alert d-flex align-items-center gap-2 mb-3"
                :class="agentConnected ? 'alert-success' : 'alert-info'"
                data-test="agent-status"
              >
                <template v-if="agentConnected">
                  <IconCircleCheck
                    :size="16"
                    :stroke-width="2.5"
                  />
                  {{ t('host.agentConnectedMsg') }}
                </template>
                <template v-else-if="waitExpired">
                  <span class="flex-fill">{{ t('host.noReportYetMsg') }}</span>
                  <button
                    type="button"
                    class="btn flex-shrink-0"
                    @click="checkAgain"
                  >
                    {{ t('host.checkAgainButton') }}
                  </button>
                </template>
                <template v-else>
                  <span class="spinner-border spinner-border-sm" />
                  {{ t('host.waitingFirstReportMsg') }}
                </template>
              </div>

              <div class="card card-sm mb-3">
                <div class="card-body">
                  <div class="d-flex align-items-center justify-content-between mb-2">
                    <div class="text-secondary small">
                      {{ t('host.oneCommandInstallLabel') }}
                      <div
                        v-if="installAutoCopied"
                        class="text-success"
                        role="status"
                      >
                        {{ t('host.installCmdAutoCopied') }}
                      </div>
                    </div>
                    <button
                      type="button"
                      class="btn btn-sm btn-icon"
                      :title="copiedInstall ? t('host.copiedLabel') : t('host.copyLabel')"
                      :aria-label="copiedInstall ? t('host.copiedLabel') : t('host.copyLabel')"
                      @click="copyInstallCmd"
                    >
                      <IconCheck
                        v-if="copiedInstall"
                        :size="16"
                        class="text-success"
                      />
                      <IconCopy
                        v-else
                        :size="16"
                      />
                    </button>
                  </div>
                  <pre class="text-pre-wrap mb-0">{{ installCmd }}</pre>
                </div>
              </div>

              <div class="card card-sm mb-3">
                <div class="card-body">
                  <div class="d-flex align-items-center justify-content-between gap-2 mb-2">
                    <div class="text-secondary small">
                      {{ t('host.agentApiKeyLabel') }}
                    </div>
                    <button
                      type="button"
                      class="btn btn-sm btn-icon"
                      :title="copiedApiKey ? t('host.copiedLabel') : t('host.copyLabel')"
                      :aria-label="copiedApiKey ? t('host.copiedLabel') : t('host.copyLabel')"
                      @click="copyApiKey"
                    >
                      <IconCheck
                        v-if="copiedApiKey"
                        :size="16"
                        class="text-success"
                      />
                      <IconCopy
                        v-else
                        :size="16"
                      />
                    </button>
                  </div>
                  <pre class="text-pre-wrap mb-0">{{ result.api_key }}</pre>
                </div>
              </div>

              <div class="card card-sm">
                <div class="card-body">
                  <div class="d-flex align-items-center justify-content-between gap-2 mb-2">
                    <div class="text-secondary small">
                      {{ t('host.agentConfigYamlLabel') }}
                    </div>
                    <button
                      type="button"
                      class="btn btn-sm btn-icon"
                      :title="copiedConfig ? t('host.copiedLabel') : t('host.copyLabel')"
                      :aria-label="copiedConfig ? t('host.copiedLabel') : t('host.copyLabel')"
                      @click="copyAgentConfig"
                    >
                      <IconCheck
                        v-if="copiedConfig"
                        :size="16"
                        class="text-success"
                      />
                      <IconCopy
                        v-else
                        :size="16"
                      />
                    </button>
                  </div>
                  <pre class="text-pre-wrap mb-0">{{ agentConfig }}</pre>
                </div>
              </div>
              <button
                type="button"
                class="btn btn-success w-100 mt-3"
                @click="finishAdd"
              >
                {{ t('host.doneLabel') }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { IconCheck, IconCircleCheck, IconCopy, IconServer2 } from '@tabler/icons-vue'
import { useAddHost } from '../composables/useAddHost'
import NetworkDiscoveryPanel from '../components/host/NetworkDiscoveryPanel.vue'
import { useMediaQuery } from '../composables/useMediaQuery'

const { t } = useI18n()
// A keyboard that opens by itself hides the list to choose from.
const isTouch = useMediaQuery('(pointer: coarse)')

const mode = ref<'manual' | 'scan'>('manual')

const {
  form,
  error,
  loading,
  touched,
  isValidIp,
  ipFeedback,
  showGuestPicker,
  guestsLoading,
  guestsError,
  guestSearch,
  filteredGuestIPOptions,
  toggleGuestPicker,
  pickGuestIP,
  result,
  copiedApiKey,
  copiedConfig,
  copiedInstall,
  installAutoCopied,
  agentConnected,
  waitExpired,
  checkAgain,
  installCmd,
  agentConfig,
  handleSubmit,
  copyApiKey,
  copyAgentConfig,
  copyInstallCmd,
  finishAdd,
} = useAddHost()
</script>

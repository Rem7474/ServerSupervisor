<template>
  <div>
    <div
      v-if="error"
      class="alert alert-danger"
      role="alert"
    >
      {{ error }}
    </div>
    <div
      v-else-if="!surface || !surface.collected_at"
      class="text-secondary text-center py-4"
      data-test="no-surface"
    >
      {{ t('exposure.noSurface') }}
    </div>
    <template v-else>
      <div class="row row-cards mb-3">
        <div class="col-md-4">
          <div class="card h-100">
            <div class="card-header">
              <h3 class="card-title">
                {{ t('exposure.dockerDaemon') }}
              </h3>
            </div>
            <div
              class="card-body"
              data-test="docker-daemon"
            >
              <div
                v-if="!surface.docker_daemon"
                class="text-secondary"
              >
                {{ t('exposure.notDetected') }}
              </div>
              <template v-else>
                <div v-if="!surface.docker_daemon.tcp_hosts?.length">
                  <span class="badge bg-success-lt text-success">{{ t('exposure.socketOnly') }}</span>
                </div>
                <div v-else>
                  <span
                    class="badge me-1"
                    :class="surface.docker_daemon.tls_verify ? 'bg-warning-lt text-warning' : 'bg-danger-lt text-danger'"
                  >{{ surface.docker_daemon.tls_verify ? t('exposure.tcpWithTls') : t('exposure.tcpNoTls') }}</span>
                  <code>{{ surface.docker_daemon.tcp_hosts.join(', ') }}</code>
                </div>
              </template>
            </div>
          </div>
        </div>
        <div class="col-md-4">
          <div class="card h-100">
            <div class="card-header">
              <h3 class="card-title">
                {{ t('exposure.sshd') }}
              </h3>
            </div>
            <div
              class="card-body"
              data-test="sshd"
            >
              <div
                v-if="!surface.sshd"
                class="text-secondary"
              >
                {{ t('exposure.notDetected') }}
              </div>
              <dl
                v-else
                class="row mb-0"
              >
                <dt class="col-7">
                  {{ t('exposure.sshPasswordAuth') }}
                </dt>
                <dd class="col-5">
                  <span
                    class="badge"
                    :class="surface.sshd.password_auth ? 'bg-warning-lt text-warning' : 'bg-success-lt text-success'"
                  >{{ surface.sshd.password_auth ? t('exposure.yes') : t('exposure.no') }}</span>
                </dd>
                <dt class="col-7">
                  PermitRootLogin
                </dt>
                <dd class="col-5">
                  <code>{{ surface.sshd.permit_root_login }}</code>
                </dd>
                <dt class="col-7">
                  X11Forwarding
                </dt>
                <dd class="col-5">
                  <code>{{ surface.sshd.x11_forwarding ? 'yes' : 'no' }}</code>
                </dd>
                <dt class="col-7">
                  AllowTcpForwarding
                </dt>
                <dd class="col-5 mb-0">
                  <code>{{ surface.sshd.allow_tcp_forwarding }}</code>
                </dd>
              </dl>
            </div>
          </div>
        </div>
        <div class="col-md-4">
          <div class="card h-100">
            <div class="card-header">
              <h3 class="card-title">
                {{ t('exposure.hostFirewall') }}
              </h3>
            </div>
            <div
              class="card-body"
              data-test="host-firewall"
            >
              <div
                v-if="!surface.host_firewall"
                class="text-secondary"
              >
                {{ t('exposure.hostFirewallUnknown') }}
              </div>
              <template v-else>
                <span
                  class="badge me-2"
                  :class="surface.host_firewall.input_policy === 'drop' ? 'bg-success-lt text-success' : 'bg-warning-lt text-warning'"
                >{{ t(surface.host_firewall.input_policy === 'drop' ? 'exposure.inputDrop' : 'exposure.inputAccept') }}</span>
                <span class="text-secondary">{{ t('exposure.inputRules', { count: surface.host_firewall.input_rules }, surface.host_firewall.input_rules) }} ({{ surface.host_firewall.backend }})</span>
                <div class="text-secondary small mt-2">
                  {{ t('exposure.hostFirewallHint') }}
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h3 class="card-title">
            {{ t('exposure.listeners') }}
            <span class="badge bg-secondary-lt text-secondary ms-2">{{ surface.listeners.length }}</span>
          </h3>
          <div class="card-options">
            <label class="form-check form-switch mb-0">
              <input
                v-model="onlyPublic"
                class="form-check-input"
                type="checkbox"
                data-test="only-public"
              >
              <span class="form-check-label">{{ t('exposure.onlyPublic') }}</span>
            </label>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-vcenter card-table">
            <thead>
              <tr>
                <th>{{ t('exposure.colPort') }}</th>
                <th>{{ t('exposure.colBind') }}</th>
                <th>{{ t('exposure.colScope') }}</th>
                <th>{{ t('exposure.colProcess') }}</th>
                <th>{{ t('exposure.colFirstSeen') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="l in visibleListeners"
                :key="`${l.proto}/${l.bind_ip}/${l.port}`"
                data-test="listener-row"
              >
                <td>
                  <code>{{ l.proto }}/{{ l.port }}</code>
                </td>
                <td>{{ l.bind_ip }}</td>
                <td>
                  <span
                    class="badge"
                    :class="scopeClass(l.scope)"
                  >{{ t(`exposure.scope.${l.scope}`) }}</span>
                </td>
                <td>
                  {{ l.process || '—' }}<span
                    v-if="l.pid"
                    class="text-secondary"
                  > ({{ l.pid }})</span>
                </td>
                <td class="text-secondary small">
                  {{ l.first_seen ? new Date(l.first_seen).toLocaleString() : '—' }}
                </td>
              </tr>
              <tr v-if="!visibleListeners.length">
                <td
                  colspan="5"
                  class="text-secondary text-center"
                >
                  {{ t('exposure.noListeners') }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div
          v-if="surface.truncated"
          class="card-footer text-warning small"
          data-test="truncated"
        >
          {{ t('exposure.truncated') }}
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { HostExposureSurface } from '../../types/generated'

const props = defineProps<{ surface: HostExposureSurface | null; error?: string }>()

const { t } = useI18n()
const onlyPublic = ref(false)

const visibleListeners = computed(() =>
  (props.surface?.listeners ?? []).filter((l) => !onlyPublic.value || l.scope === 'any'),
)

function scopeClass(scope: string): string {
  if (scope === 'any') return 'bg-danger-lt text-danger'
  if (scope === 'specific') return 'bg-warning-lt text-warning'
  return 'bg-secondary-lt text-secondary'
}
</script>

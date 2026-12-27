<template>
  <div
    class="card mb-3"
    data-test="apt-repositories"
  >
    <div class="card-header">
      <div>
        <h4 class="card-title mb-1">
          <IconAlertTriangle
            :size="18"
            class="text-warning me-1"
            aria-hidden="true"
          />
          {{ t('apt.repositories.title') }}
        </h4>
        <div class="text-secondary small">
          {{ t('apt.repositories.intro') }}
        </div>
      </div>
    </div>
    <ul class="list-group list-group-flush">
      <li
        v-for="problem in problems"
        :key="problem.id"
        class="list-group-item"
      >
        <div class="d-flex flex-wrap align-items-start gap-2">
          <div class="flex-fill min-w-0">
            <div class="fw-semibold">
              {{ t(`apt.repositories.kind.${problem.kind}`) }}
            </div>
            <div class="small text-break">
              <code>{{ problem.repository }}</code>
              <span class="badge bg-secondary-lt text-secondary ms-1">{{ problem.suite }}</span>
            </div>
            <div class="small mt-1">
              {{ repositoryProblemDetail(problem) }}
            </div>
            <ul
              v-if="problem.changes?.length"
              class="small mb-0 mt-1 ps-3"
            >
              <li
                v-for="change in problem.changes"
                :key="change.field"
                class="text-break"
              >
                {{ repositoryChangeLine(change) }}
              </li>
            </ul>
            <div
              v-else-if="problem.message"
              class="small text-secondary font-monospace text-break mt-1"
            >
              {{ problem.message }}
            </div>
            <div class="small mt-1 text-secondary">
              {{ repositoryProblemAdvice(problem) }}
            </div>
          </div>
          <button
            v-if="problem.fix && canFix"
            type="button"
            class="btn btn-sm"
            :class="problem.fix === 'disable' ? 'btn-outline-danger' : 'btn-primary'"
            :disabled="!!loading"
            @click="$emit('fix', problem)"
          >
            <span
              v-if="loading === `fix:${problem.id}`"
              class="spinner-border spinner-border-sm me-1"
            />
            {{ repositoryFixLabel(problem) }}
          </button>
        </div>
      </li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { IconAlertTriangle } from '@tabler/icons-vue'
import type { AptRepositoryProblem } from '../../types/generated'
import { repositoryChangeLine, repositoryFixLabel, repositoryProblemAdvice, repositoryProblemDetail } from '../../utils/aptRepositories'

defineProps<{
  problems: AptRepositoryProblem[]
  canFix: boolean
  loading?: string
}>()

defineEmits<{ (e: 'fix', problem: AptRepositoryProblem): void }>()

const { t } = useI18n()
</script>

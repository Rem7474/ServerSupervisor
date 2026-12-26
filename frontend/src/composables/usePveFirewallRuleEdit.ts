import { ref } from 'vue'
import api from '../api'
import { getApiErrorMessage } from '../api/client'
import type { PveFirewallRule, PveFirewallRuleInput, PveFirewallTarget } from '../types/pveFirewall'

/** Turns a stored rule into the editable shape, keeping every field so an update never drops one. */
export function ruleToInput(rule: PveFirewallRule): PveFirewallRuleInput {
  const group = rule.type === 'group'
  return {
    type: group ? 'group' : rule.type === 'out' ? 'out' : 'in',
    action: group || rule.action === 'DROP' || rule.action === 'REJECT' ? rule.action : 'ACCEPT',
    enable: !!rule.enable,
    source: rule.source ?? '',
    dest: rule.dest ?? '',
    proto: rule.proto ?? '',
    sport: rule.sport ?? '',
    dport: rule.dport ?? '',
    macro: rule.macro ?? '',
    iface: rule.iface ?? '',
    log: rule.log ?? '',
    comment: rule.comment ?? '',
    icmp_type: rule['icmp-type'] ?? '',
  }
}

/** Create, update, move and delete firewall rules of one scope. Each call resolves to whether it succeeded. */
export function usePveFirewallRuleEdit(fallbackError = 'Error') {
  const saving = ref(false)
  const error = ref('')
  /** The server refused the last write because the firewall changed meanwhile. */
  const conflict = ref(false)

  async function run(op: () => Promise<unknown>): Promise<boolean> {
    saving.value = true
    error.value = ''
    conflict.value = false
    try {
      await op()
      return true
    } catch (err: unknown) {
      conflict.value = (err as { response?: { status?: number } })?.response?.status === 409
      error.value = getApiErrorMessage(err, fallbackError)
      return false
    } finally {
      saving.value = false
    }
  }

  return {
    saving,
    error,
    conflict,
    create: (target: PveFirewallTarget, rule: PveFirewallRuleInput) => run(() => api.createPveFirewallRule(target, rule)),
    update: (target: PveFirewallTarget, pos: number, rule: PveFirewallRuleInput) => run(() => api.updatePveFirewallRule(target, pos, rule)),
    remove: (target: PveFirewallTarget, pos: number, revision: string) => run(() => api.deletePveFirewallRule(target, pos, revision)),
    /** Moves a rule by `delta` positions, keeping its content. */
    move: (target: PveFirewallTarget, rule: PveFirewallRule, delta: number, revision: string) =>
      run(() => api.updatePveFirewallRule(target, rule.pos, { ...ruleToInput(rule), move_to: rule.pos + delta, revision })),
  }
}

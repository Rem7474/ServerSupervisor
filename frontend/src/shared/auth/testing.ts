import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { createPinia, getActivePinia, setActivePinia } from 'pinia'
import { useAuthStore } from '../../stores/auth'
import type { AccountAccess } from '../../types/generated'

const source = readFileSync(resolve(process.cwd(), '../server/internal/authz/actions.go'), 'utf8')

/** The server's list: name of the action and lowest role that holds it. */
export const serverActions = [...source.matchAll(/\{Name: "([^"]+)", Role: models\.Role(\w+)/g)]
  .map((m) => ({ name: m[1]!, role: m[2]!.toLowerCase() }))

const RANK = ['viewer', 'operator', 'admin']

/** What the server sends to an account of `role` that is not limited to some hosts. For tests. */
export function accessFor(role: string): AccountAccess {
  return {
    actions: serverActions.filter((a) => RANK.indexOf(role) >= RANK.indexOf(a.role)).map((a) => a.name),
    restricted: false,
    hosts: {},
  }
}

/** Signs an account of `role` in, with the rights the server gives it. */
export function signIn(role: string): ReturnType<typeof useAuthStore> {
  if (!getActivePinia()) setActivePinia(createPinia())
  const auth = useAuthStore()
  auth.setAuth({ role, username: role }, role)
  auth.setAccess(role, accessFor(role))
  return auth
}

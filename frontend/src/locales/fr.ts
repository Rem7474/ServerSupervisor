import { byNamespace, type Messages } from './namespaces'

/**
 * All of the FR messages in one module: the texts of the modules, and those of
 * the code that is not in one yet. Eager globs keep one chunk per language: the
 * menu and the search need the names of every module from the start.
 */
export default byNamespace({
  ...import.meta.glob<Messages>('./fr/*.json', { eager: true, import: 'default' }),
  ...import.meta.glob<Messages>('../modules/*/locales/fr/*.json', { eager: true, import: 'default' }),
})

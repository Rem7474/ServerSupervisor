import { localeTag } from '../i18n'

/** A country's name in the reader's language, from its two-letter code. */
export function countryName(code?: string, fallback = ''): string {
  if (!code || !/^[A-Z]{2}$/.test(code)) return fallback
  return new Intl.DisplayNames([localeTag()], { type: 'region', fallback: 'none' }).of(code) ?? fallback
}

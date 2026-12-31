export default {
  customSyntax: 'postcss-html',
  rules: {
    // Forces reuse of the --tblr-* design tokens (frontend/CLAUDE.md's
    // "Design system" section) instead of a component quietly reintroducing
    // its own one-off palette. Deliberately just this one rule rather than
    // stylelint-config-standard — that preset's syntax-modernization rules
    // (rgb() over rgba(), % alpha notation, media-feature ranges, ...) are
    // unrelated to design-token drift and would turn this into an unrelated
    // repo-wide CSS-style cleanup.
    'color-no-hex': true,
    // Same drift through the functional notations: rgb()/rgba()/hsl()/hsla()
    // with literal channels. A channel list read from a token —
    // rgba(var(--tblr-primary-rgb), 0.1) — is the sanctioned way to get a
    // translucent token color and stays allowed.
    'declaration-property-value-disallowed-list': {
      '/.*/': ['/(?:rgba?|hsla?)\\(\\s*(?!var\\()/'],
    },
  },
}

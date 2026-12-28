# Releasing

Regular work targets `dev`. `main` moves only through the release PR (`dev` → `main`), and a `vX.Y.Z` tag pushed on `main` triggers [release.yml](../.github/workflows/release.yml).

## The release PR

**The release PR is the changelog for that version** — it is what a user reads to decide whether to upgrade, and the only place the release is described in prose. Write it for that reader, not for the person who merged the branches.

- **Title: `chore(release): vX.Y.Z — <what changed, in a few words>`.** The target version comes first so the open PR says which release it is accumulating; pick it from the last tag and what the batch contains (a new capability → minor, fixes only → patch). Retitle as the scope grows rather than leaving a stale summary. `pr-checks.yml` enforces the Conventional Commits prefix, so the `chore(release):` part is not optional.
- **Body: lead with a `# vX.Y.Z` heading and two or three sentences** covering what a user gets, whether anything breaks, and whether upgrading needs a manual step. Then one section per headline feature — what it does and where it is configured, not which files moved — followed by the routine work (security, CI, dependency bumps) collapsed into `<details>` blocks so it stays readable. Reference every PR by number; a reader who wants the diff can follow it.
- **Say what is *not* done.** A known gap named in the changelog is a limitation; the same gap discovered after upgrading is a bug report. The same goes for the `## Test plan` checklist — leave the manual checks a maintainer still has to run unticked rather than tidying them away.
- **Add `## Upgrade notes` whenever the answer isn't "just pull".** New migrations (they run automatically, but say so), new or renamed environment variables, anything configured from the UI instead, and any major dependency bump whose blast radius a user might wonder about.

# Contributing

This repository is **source-available, non-commercial** software (PolyForm
Noncommercial 1.0.0). The rules below keep contribution ownership clean.

## What accepts external pull requests

- Documentation fixes and translations
- Test additions (new cases, invariant hardening, benchmarks)
- Example and demo improvements
- Clear bug fixes that do not change internal contracts

## What does not accept external pull requests

- The commercial path: anything meant to become part of a paid or
  closed-source edition (enterprise integrations, auth backends, billing,
  multi-tenant logic). Commercial core development happens outside this
  public repository; external PRs for it will not be accepted.

## Terms for accepted contributions

By opening a pull request you confirm that:

1. Your contribution is your own original work (or you have the right to
   submit it).
2. You grant the repository author a non-exclusive, worldwide,
   royalty-free license to use, modify and distribute your contribution
   under this repository's license **and** under any future commercial
   license the author applies to the project (lightweight CLA-in-PR
   statement; no separate signing step today).
3. You may be credited by name in release notes.

This keeps accepted contributions portable to a future closed-source or
dual-licensed edition while your authorship stays in git history.

## Process

- One logical change per pull request, with a short rationale.
- Build and test before submitting: `go test ./cli/... ./internal/...`
  (eBPF kernel probes in `kern/` need a Linux host with root and are out
  of scope for CI; do not attach capture binaries to a PR.)
- Keep code and commit messages English-only; follow Conventional
  Commits semantics in your PR title (`feat:`, `fix:`, `docs:`, `test:`).

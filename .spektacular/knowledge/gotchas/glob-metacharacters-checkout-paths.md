---
tags: [ateam, go]
---

# Checkout paths can carry glob metacharacters — enumerate literally

A repo root passed to ateam comes from a directory path the user chose, and those paths can contain `[`, `*`, or `?` (e.g. a checkout under `client[west]/`). Go's `filepath.Glob` treats those as pattern syntax, so glob-based enumeration under a repo root silently matches nothing — no error, just an empty result — and log readers conclude the repo has no metrics.

Why it surprises: the failure is silent and depends on the machine's directory layout, so it reproduces nowhere in CI or on a clean checkout.

What to do instead: enumerate literally — `state.ReadEvents` anchors at the checkout with `os.OpenRoot`, opens `metrics/` through that root, and lists it with `ReadDir(-1)`, filtering entries by name suffix and regular-file type; each log is then opened by a rooted nonblocking open and its descriptor validated, so no step globs, and a `metrics/` swapped for a symlink out of the checkout is refused rather than followed. Only use `filepath.Glob` where the pattern is deliberately authored by the tool, never over a user-supplied root. A missing directory is not an error (`os.IsNotExist` → empty result); other enumeration errors should surface.
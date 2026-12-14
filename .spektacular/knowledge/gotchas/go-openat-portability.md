---
tags: [go, portability]
---

# Descriptor-relative no-follow opens must use x/sys/unix, not stdlib syscall

Go's stdlib `syscall/Openat` exists only on Linux. Any descriptor-relative
no-follow open (the primitive behind refusing symlink leaves with ELOOP,
including under an `os.Root`-bounded directory fd) must go through
`golang.org/x/sys/unix.Openat`, which exists on every platform this repo is
documented to serve (Linux and both darwin arches). The same wrapper is the
place to add `O_CLOEXEC` once, so no open site forgets it.

Two corollaries:

- Directory opens under the Root stay `O_RDONLY|O_NONBLOCK` plus a
  descriptor `Stat().IsDir()` check: darwin's honoring of `O_DIRECTORY` under
  Root is uncertain, and the nonblocking open plus the IsDir check refuses a
  planted FIFO or non-directory without stalling.
- Green Linux CI does not catch darwin compilation. This repo's CI never
  builds `GOOS=darwin`, so a Linux-only syscall leaks straight through to a
  broken documented host. When touching platform syscall surface, run
  `GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./cmd/ateam` (and amd64)
  locally before trusting the checks.

Origin: PR #13 review round 6 — `syscall.Openat` in the metrics leaf open
broke `GOOS=darwin` builds at a head where the preceding commit built fine;
fixed by routing through `x/sys/unix` (commit `10a171e`, `golang.org/x/sys`
v0.48.0 now a direct dependency).
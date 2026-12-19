#!/bin/sh
# Development builds only (air): prints the -ldflags that stamp the binary as
# <VERSION>-dev+<sha>[.dirty], so a dev build is never mistaken for a release. The repository is
# mounted read-only at /repo (docker-compose.yml); anything missing becomes "unknown".
repo=/repo
# checkStat=minimal: the index's file stats come from the host (Windows), and a read-only mount
# cannot refresh them; comparing only mtime and size keeps `status` at ~3 s instead of ~15 s.
g() { git -c 'safe.directory=*' -c core.checkStat=minimal -c core.trustctime=false -C "$repo" "$@"; }
v=$(tr -d ' \r\n' < "$repo/VERSION" 2>/dev/null)
sha=$(g rev-parse --short HEAD 2>/dev/null) || sha=unknown
dirty=
[ -n "$(g status --porcelain --untracked-files=no 2>/dev/null)" ] && dirty=.dirty
p=cybercompass/internal/platform/buildinfo
printf '%s' "-X $p.Version=${v:-unknown}-dev+$sha$dirty -X $p.Commit=$sha -X $p.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)"

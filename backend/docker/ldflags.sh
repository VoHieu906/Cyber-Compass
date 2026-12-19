#!/bin/sh
# Development builds only (air): prints the -ldflags that stamp the binary as <VERSION>-dev+<sha>,
# so a dev build is never mistaken for a release. The repository is mounted read-only at /repo
# (docker-compose.yml); anything missing becomes "unknown".
repo=/repo
v=$(tr -d ' \r\n' < "$repo/VERSION" 2>/dev/null)
g() { git -c 'safe.directory=*' -C "$repo" "$@"; }
sha=$(g rev-parse --short HEAD 2>/dev/null) || sha=unknown
# The commit's time, not the clock: the same flags for every rebuild of one commit keep Go's build
# cache warm, and air starts a second process when slow rebuilds overlap.
at=$(TZ=UTC0 g log -1 --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd 2>/dev/null) || at=unknown
p=cybercompass/internal/platform/buildinfo
printf '%s' "-X $p.Version=${v:-unknown}-dev+$sha -X $p.Commit=$sha -X $p.BuildTime=${at:-unknown}"

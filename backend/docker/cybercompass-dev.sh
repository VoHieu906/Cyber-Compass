#!/bin/sh
# Development only: run a subcommand from the current source (cached builds make this quick), so
# `docker compose exec api cybercompass content:import` never runs stale code.
cd /src && exec go run ./cmd/cybercompass "$@"

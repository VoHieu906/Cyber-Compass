#!/usr/bin/env bash
# CI only: the environment files a developer copies by hand (README "First run"). The values are
# the local-only defaults from the .env.example files; nothing secret exists in CI.
set -euo pipefail

cp .env.example .env
cp backend/.env.example backend/.env

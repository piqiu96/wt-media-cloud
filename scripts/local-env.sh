#!/usr/bin/env bash
# Local development defaults shared by Cloud scripts.
#
# Local M/CHG acceptance uses one stable database. Do not create a new
# database for every task; apply schema changes to this database through
# migrations or explicit acceptance data updates.

# Script health-probe address only; the server listen address comes from config/app.toml.
export WT_MEDIA_CLOUD_HTTP_ADDR="${WT_MEDIA_CLOUD_HTTP_ADDR:-127.0.0.1:8188}"

# Load repository-local dotenv values without evaluating them as shell code.
# Cookies commonly contain spaces, semicolons, and other shell metacharacters.
LOCAL_ENV_SCRIPT="${BASH_SOURCE[0]:-}"
if [[ -z "$LOCAL_ENV_SCRIPT" && -n "${ZSH_VERSION:-}" ]]; then
  eval 'LOCAL_ENV_SCRIPT="${(%):-%x}"'
fi
LOCAL_ENV_ROOT="$(cd "$(dirname "${LOCAL_ENV_SCRIPT:-$0}")/.." && pwd)"
if [[ -f "$LOCAL_ENV_ROOT/.env.local" ]]; then
  while IFS='=' read -r key value || [[ -n "$key" ]]; do
    [[ -z "$key" || "$key" == \#* ]] && continue
    export "$key=$value"
  done < "$LOCAL_ENV_ROOT/.env.local"
fi
export WT_MEDIA_CLOUD_HOME="${WT_MEDIA_CLOUD_HOME:-$LOCAL_ENV_ROOT}"
unset LOCAL_ENV_SCRIPT LOCAL_ENV_ROOT key value

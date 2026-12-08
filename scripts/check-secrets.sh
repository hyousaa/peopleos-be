#!/usr/bin/env bash
set -euo pipefail

if command -v gitleaks >/dev/null 2>&1; then
  exec gitleaks detect --source . --redact --no-banner
fi

if [ -x bin/gitleaks ]; then
  exec bin/gitleaks detect --source . --redact --no-banner
fi

echo "gitleaks not found: install it or run from CI where gitleaks-action provides it" >&2
exit 1

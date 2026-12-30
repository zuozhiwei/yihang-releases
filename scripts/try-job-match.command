#!/bin/zsh
set -eu
cd "${0:A:h:h}"
export PATH="/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:$PATH"
if [[ ! -s apps/desktop/frontend/student-dist/index.html ]]; then
  npm --prefix apps/desktop/frontend run build:student
fi
if [[ ! -s apps/admin/dist/index.html ]]; then
  npm --prefix apps/admin run build
fi
export ALLSTACK_TRY_JOB_MATCH=1 ALLSTACK_OPEN_DEMO=1
exec go test -count=1 -v -timeout=125m -run '^TestTryJobMatching$' ./apps/server

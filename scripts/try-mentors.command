#!/bin/zsh
set -eu
cd "${0:A:h:h}"
export PATH="/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:$PATH"
frontend=apps/desktop/frontend
if [[ ! -s $frontend/student-dist/index.html ]] || [[ -n "$(find "$frontend/src" -newer "$frontend/student-dist/index.html" -type f -print -quit)" ]]; then
  npm --prefix "$frontend" run build:student
fi
export ALLSTACK_TRY_MENTORS=1 ALLSTACK_OPEN_DEMO="${ALLSTACK_OPEN_DEMO:-1}"
exec go test -count=1 -v -timeout=125m -run '^TestTryMentors$' ./apps/server

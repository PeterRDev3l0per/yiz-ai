#!/usr/bin/env bash
# Close only the prior server-confirmed binding; Go owns validation and deadlines.
yiz-brain hook codex-session-end >/dev/null 2>&1 || true
exit 0

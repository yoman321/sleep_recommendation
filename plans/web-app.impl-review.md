# web-app implementation review

1. **Medium** — `gateway/internal/api/web_app_test.go:221-228` (TestChangePassword, G3). A gate file from the gates commit `778adf4` changed after it: 8 lines added (a login with the new password and a `failed_logins == 0` check before the wrong-password block). The change does not loosen the gate: the 1, then 5-try lock assertions are intact. But the rule is that a gate changed after the gates commit is a finding. `handoff.md:14` records it, but the frozen plan does not. Smallest fix: log it as a gate defect in the PR body, with the reason (the gate's own old-password login counted one failure). Better, keep the fix and say in the PR that it was made after the gates commit.

No other findings. I checked these:
- Plan steps 1 to 5 are built, and no file outside the plan's scope changed.
- No new log line holds a body, id, token or email. `logInternal` logs method, pattern and error only.
- The Oura redirect carries one fixed word. With `WEB_APP_URL` unset, the callback keeps its JSON answers.
- `handleSelf` accepts exactly the 4 patterns.
- Logout revokes one hash.
- Change password revokes all tokens and runs under a hash slot.
- The Vite dev server and preview bind to `localhost`.
- The token stays in `sessionStorage`.
- No paid API call and no model change.
- The new web packages match the plan, and Recharts brings only its own dependencies.

## Decisions

1. **Applied** (the reviewer's "better" fix). The G3 change stays: the gate's own "old password → 401" login counted one failed login, so `failed_logins` read 2 where the plan asks for 1 after one wrong current password. That is a fault in the gate's setup, not in the behavior. The fix logs in once with the new password, which clears the count, and adds a check that the count is 0. No assertion was loosened: exactly 1 after one wrong try, then the lock after 5, as before. G3 still failed before the code was written (`right current password: status 404`). The plan stays frozen and unchanged; the change is logged in the step 1 commit message (`e0a3a38`), in `handoff.md`, and in the PR body, which says it came after the gates commit `778adf4`.

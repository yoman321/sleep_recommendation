package demo

// OuraTypes are the Oura document types the snapshot keeps: the ones the
// page and the worker read (sleep sessions and their heart rate, the three
// daily scores, workouts) and personal_info. Others, such as tag and
// session, can hold free text and are left out (plans/demo-account.md,
// Design 1). test_demo_users.py reads this list.
var OuraTypes = []string{"sleep", "daily_sleep", "daily_readiness", "daily_activity", "workout", "personal_info"}

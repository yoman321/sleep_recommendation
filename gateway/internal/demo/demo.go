// Package demo makes the demo's fixed snapshot of one person's data, read
// only from their database, and shifts it to today (plans/demo-account.md).
package demo

// DefaultPath is where `make demo-snapshot` writes, from gateway/: the repo's
// /demo/ folder, which git ignores. The snapshot is health data and the repo
// is public.
const DefaultPath = "../demo/snapshot.jsonl"

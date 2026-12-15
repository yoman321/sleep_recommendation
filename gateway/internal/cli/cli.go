// Package cli runs the gateway's user and token commands (plans/api-auth.md).
package cli

import (
	"context"
	"errors"
	"io"

	"sleepplanner/gateway/internal/store"
)

// Run runs one command. Stub: not built yet.
func Run(ctx context.Context, st *store.Store, args []string, stdout, stderr io.Writer) error {
	return errors.New("cli: not built")
}

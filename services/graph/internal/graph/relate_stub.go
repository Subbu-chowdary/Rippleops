//go:build !relate

package graph

import (
	"context"
	"fmt"
	"log/slog"
)

// OpenRelate is a stub when built without -tags relate (requires FFI + CGO).
func OpenRelate(ctx context.Context, storePath string, log *slog.Logger) (Store, error) {
	return nil, fmt.Errorf("the Relate backend is not compiled in; rebuild with -tags relate after ./scripts/fetch-relate-ffi.sh")
}

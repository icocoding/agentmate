//go:build !darwin

package codex

import "context"

func writerSnapshot(context.Context, map[string]WriterHost) map[string]string { return nil }

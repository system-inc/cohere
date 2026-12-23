package reader

import (
	"log/slog"

	"example.com/recordedtypes/alias_slog/platform"
)

func G() { slog.Info("m", platform.Get(), 1) }

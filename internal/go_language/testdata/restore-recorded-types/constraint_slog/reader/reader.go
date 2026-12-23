package reader

import (
	"log/slog"

	"example.com/recordedtypes/constraint_slog/platform"
)

type K platform.K

func L[T K](k T) { slog.Info("m", k, 1) }

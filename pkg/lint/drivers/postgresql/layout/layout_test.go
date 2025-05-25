package layout_test

import (
	"log/slog"
	"os"
	"strconv"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	level, _ := strconv.Atoi(os.Getenv("MIGRAINE_LOG_LEVEL"))

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: false,
		Level:     slog.Level(level),
	})))

	goleak.VerifyTestMain(m)
}

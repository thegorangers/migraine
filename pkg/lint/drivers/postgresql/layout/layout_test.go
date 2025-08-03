package layout_test

import (
	"log/slog"
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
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

func ErrorWrap(e error) assert.ErrorAssertionFunc {
	return func(t assert.TestingT, err error, i ...interface{}) bool {
		return assert.ErrorContains(t, err, e.Error(), i...)
	}
}

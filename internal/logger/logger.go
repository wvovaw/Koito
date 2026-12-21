package logger

import (
	"context"
	"net/http"
	"os"

	"github.com/rs/zerolog"
)

type contextKey string

const loggerKey contextKey = "logger"

func New(level int) *zerolog.Logger {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnixMs

	l := zerolog.New(os.Stdout).
		Level(zerolog.Level(level)).
		With().
		Timestamp().
		Logger()
	return &l
}

func Inject(r *http.Request, l *zerolog.Logger) *http.Request {
	ctx := context.WithValue(r.Context(), loggerKey, l)
	r = r.WithContext(ctx)
	return r
}

func NewContext(l *zerolog.Logger) context.Context {
	ctx := context.WithValue(context.Background(), loggerKey, l)
	return ctx
}

func FromContext(ctx context.Context) *zerolog.Logger {
	logger, ok := ctx.Value(loggerKey).(*zerolog.Logger)
	if !ok || logger == nil {
		defaultLogger := zerolog.New(os.Stdout)
		return &defaultLogger
	}
	return logger
}

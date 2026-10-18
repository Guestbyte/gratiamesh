// Package logging provides structured, leveled logging for GratiaMesh.
// It is a thin wrapper around stdlib log with JSON/text formatting.
// Sentry integration lives in sentry.go and is enabled when SENTRY_DSN is set.
//
// Usage:
//
//	logging.Infof("server started on %s", addr)
//	logging.WithField("user_id", uid).Errorf("login failed: %v", err)
package logging

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// Level represents the severity of a log entry.
type Level int

const (
	DebugLevel Level = iota
	InfoLevel
	WarnLevel
	ErrorLevel
	FatalLevel
)

func (l Level) String() string {
	switch l {
	case DebugLevel:
		return "debug"
	case InfoLevel:
		return "info"
	case WarnLevel:
		return "warn"
	case ErrorLevel:
		return "error"
	case FatalLevel:
		return "fatal"
	default:
		return "unknown"
	}
}

// ParseLevel converts a string to a Level. Falls back to InfoLevel on unknown.
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return DebugLevel
	case "info":
		return InfoLevel
	case "warn", "warning":
		return WarnLevel
	case "error":
		return ErrorLevel
	case "fatal":
		return FatalLevel
	default:
		return InfoLevel
	}
}

// Logger is the structured logger type.
type Logger struct {
	level    Level
	fields   map[string]string
	reqID    string
	jsonOut  bool
	mu       sync.Mutex
}

var (
	defaultLogger *Logger
	once          sync.Once
)

// Default returns the package-level logger. It is initialised lazily from
// APP_LOG_LEVEL (default "info") and APP_LOG_FORMAT ("json" | "text").
func Default() *Logger {
	once.Do(func() {
		lvl := ParseLevel(os.Getenv("APP_LOG_LEVEL"))
		jsonOut := strings.ToLower(os.Getenv("APP_LOG_FORMAT")) == "json"
		defaultLogger = &Logger{
			level:   lvl,
			fields:  make(map[string]string),
			jsonOut: jsonOut,
		}
	})
	return defaultLogger
}

// NewLogger creates a custom logger.
func NewLogger(level string, jsonFormat bool) *Logger {
	return &Logger{
		level:   ParseLevel(level),
		fields:  make(map[string]string),
		jsonOut: jsonFormat,
	}
}

// WithField returns a child logger with an additional field.
func (l *Logger) WithField(key, value string) *Logger {
	child := l.clone()
	child.fields[key] = value
	return child
}

// WithRequestID returns a child logger tagged with a request ID.
func (l *Logger) WithRequestID(id string) *Logger {
	child := l.clone()
	child.reqID = id
	return child
}

// clone creates a shallow copy (fields map is copied).
func (l *Logger) clone() *Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	fields := make(map[string]string, len(l.fields)+1)
	for k, v := range l.fields {
		fields[k] = v
	}
	return &Logger{
		level:   l.level,
		fields:  fields,
		reqID:   l.reqID,
		jsonOut: l.jsonOut,
	}
}

// log outputs a single entry if the level is >= logger.level.
func (l *Logger) log(level Level, msg string) {
	if level < l.level {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if l.jsonOut {
		entry := map[string]interface{}{
			"timestamp": now,
			"level":     level.String(),
			"message":   msg,
		}
		if l.reqID != "" {
			entry["request_id"] = l.reqID
		}
		for k, v := range l.fields {
			entry[k] = v
		}
		b, _ := json.Marshal(entry)
		log.Println(string(b))
	} else {
		var sb strings.Builder
		sb.WriteString(now)
		sb.WriteString(" [")
		sb.WriteString(strings.ToUpper(level.String()))
		sb.WriteString("] ")
		if l.reqID != "" {
			sb.WriteString("req=")
			sb.WriteString(l.reqID)
			sb.WriteString(" ")
		}
		for k, v := range l.fields {
			sb.WriteString(k)
			sb.WriteString("=")
			sb.WriteString(v)
			sb.WriteString(" ")
		}
		sb.WriteString(msg)
		log.Println(sb.String())
	}
}

// Debugf logs at debug level.
func (l *Logger) Debugf(format string, args ...interface{}) {
	l.log(DebugLevel, fmt.Sprintf(format, args...))
}

// Infof logs at info level.
func (l *Logger) Infof(format string, args ...interface{}) {
	l.log(InfoLevel, fmt.Sprintf(format, args...))
}

// Warnf logs at warn level.
func (l *Logger) Warnf(format string, args ...interface{}) {
	l.log(WarnLevel, fmt.Sprintf(format, args...))
}

// Errorf logs at error level and forwards the first error arg to Sentry if configured.
func (l *Logger) Errorf(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	l.log(ErrorLevel, msg)
	// Forward first error argument to Sentry if DSN is configured.
	for _, a := range args {
		if err, ok := a.(error); ok {
			captureError(err, l.reqID, l.fields)
			break
		}
	}
}

// Fatalf logs at fatal level and exits the process.
func (l *Logger) Fatalf(format string, args ...interface{}) {
	l.log(FatalLevel, fmt.Sprintf(format, args...))
	os.Exit(1)
}

// ------------------------------------------------------------------
// Package-level helpers (delegate to Default).
// ------------------------------------------------------------------

func Debugf(format string, args ...interface{}) { Default().Debugf(format, args...) }
func Infof(format string, args ...interface{})  { Default().Infof(format, args...) }
func Warnf(format string, args ...interface{})  { Default().Warnf(format, args...) }
func Errorf(format string, args ...interface{})  { Default().Errorf(format, args...) }
func Fatalf(format string, args ...interface{})  { Default().Fatalf(format, args...) }

// WithField returns a child logger of Default.
func WithField(key, value string) *Logger { return Default().WithField(key, value) }

// WithRequestID returns a child logger of Default.
func WithRequestID(id string) *Logger { return Default().WithRequestID(id) }

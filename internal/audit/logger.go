package audit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	maxMemoryEvents = 250
	maxFileBytes    = 2 * 1024 * 1024
)

type Event struct {
	Time     time.Time `json:"time"`
	Level    string    `json:"level"`
	Category string    `json:"category"`
	Message  string    `json:"message"`
}

type Logger struct {
	mu       sync.RWMutex
	filePath string
	events   []Event
}

func NewLogger(logsDir string) *Logger {
	l := &Logger{
		events: make([]Event, 0, maxMemoryEvents),
	}
	if logsDir != "" {
		l.filePath = filepath.Join(logsDir, "events.jsonl")
		l.loadExisting()
	}
	return l
}

func (l *Logger) Info(category, message string)  { l.append("info", category, message) }
func (l *Logger) Warn(category, message string)  { l.append("warn", category, message) }
func (l *Logger) Error(category, message string) { l.append("error", category, message) }

func (l *Logger) List(limit int) []Event {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if limit <= 0 || limit > len(l.events) {
		limit = len(l.events)
	}
	start := len(l.events) - limit
	out := make([]Event, limit)
	// Return newest first for convenient UI display.
	for i := 0; i < limit; i++ {
		out[i] = l.events[len(l.events)-1-i]
	}
	_ = start
	return out
}

func (l *Logger) append(level, category, message string) {
	evt := Event{
		Time:     time.Now().UTC(),
		Level:    level,
		Category: category,
		Message:  message,
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.events) >= maxMemoryEvents {
		copy(l.events, l.events[1:])
		l.events[len(l.events)-1] = evt
	} else {
		l.events = append(l.events, evt)
	}

	if l.filePath == "" {
		return
	}
	l.writeLineLocked(evt)
}

func (l *Logger) writeLineLocked(evt Event) {
	if info, err := os.Stat(l.filePath); err == nil && info.Size() > maxFileBytes {
		_ = os.Rename(l.filePath, l.filePath+".1")
	}
	f, err := os.OpenFile(l.filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if data, err := json.Marshal(evt); err == nil {
		_, _ = f.Write(append(data, '\n'))
	}
}

func (l *Logger) loadExisting() {
	f, err := os.Open(l.filePath)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		var evt Event
		if err := json.Unmarshal(scanner.Bytes(), &evt); err == nil && evt.Message != "" {
			if len(l.events) >= maxMemoryEvents {
				copy(l.events, l.events[1:])
				l.events[len(l.events)-1] = evt
			} else {
				l.events = append(l.events, evt)
			}
		}
	}
}

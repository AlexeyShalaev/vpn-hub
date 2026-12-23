package desktop

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/AlexeyShalaev/vpn-hub/app/core"
)

const (
	logName  = "service.log"
	logLimit = 1 << 20
	logLine  = 1 << 10
)

type logFile struct {
	path string
	mu   sync.Mutex
	file *os.File
	size int64
}

// LogTo writes the log of the service and of the core into dir. The file is for the errors of the runtime.
func LogTo(dir string) (*os.File, error) {
	path := filepath.Join(dir, logName)
	if info, err := os.Stat(path); err == nil && info.Size() > logLimit/2 {
		_ = os.Rename(path, path+".old")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	out := &logFile{path: path, file: file}
	if info, err := file.Stat(); err == nil {
		out.size = info.Size()
	}
	log.SetOutput(out)
	core.LogTo(out)
	return file, nil
}

// Write gets one line at a time. A full file starts again from the beginning: the disk belongs to the person.
func (l *logFile) Write(line []byte) (int, error) {
	length := len(line)
	if length > logLine {
		line = append(append([]byte{}, line[:logLine]...), "...\n"...)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size > logLimit {
		if err := os.Truncate(l.path, 0); err != nil {
			return 0, err
		}
		l.size = 0
	}
	n, err := l.file.Write(line)
	l.size += int64(n)
	return length, err
}

func lastLines(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > 16<<10 {
		_, _ = file.Seek(-16<<10, io.SeekEnd)
	}
	text, _ := io.ReadAll(io.LimitReader(file, 16<<10))
	return string(text)
}

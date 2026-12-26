package logfile

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
)

// Reader reads recent lines from the uspdesk text log file.
type Reader struct {
	path string
}

// New returns a log reader for path.
func New(path string) *Reader {
	return &Reader{path: path}
}

// Path returns the backing log file path.
func (r *Reader) Path() string {
	return r.path
}

// Tail returns the newest lines from the log file so the UI can show the same
// text log that is written to disk.
func (r *Reader) Tail(limit int) (string, []string, error) {
	lines, err := tailLines(r.path, limit)
	return r.path, lines, err
}

// tailLines reads the last limit lines of path. It reads backwards in chunks
// and caps the inspected tail at 1 MiB so large log files stay cheap.
func tailLines(path string, limit int) ([]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	const chunkSize = 32 * 1024
	const maxRead = 1 << 20
	var data []byte
	pos := st.Size()
	for pos > 0 && len(data) < maxRead {
		n := int64(chunkSize)
		if n > pos {
			n = pos
		}
		if int64(len(data))+n > maxRead {
			n = maxRead - int64(len(data))
		}
		start := pos - n
		buf := make([]byte, n)
		if _, err := f.ReadAt(buf, start); err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		data = append(buf, data...)
		pos = start
		if bytes.Count(data, []byte{'\n'}) > limit {
			break
		}
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	// When reading stopped mid-file, the first line is likely a partial line.
	if pos > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	if lines == nil {
		lines = []string{}
	}
	return lines, nil
}

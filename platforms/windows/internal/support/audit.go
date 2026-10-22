package support

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"
)

// Valid JSON is displayed as JSON, never as base64. Invalid UTF-8 cannot be a
// protocol command: preserve such rejected input as decimal bytes, not an
// opaque encoded blob. No malformed bytes can become terminal control codes.
func plaintextAuditValue(data []byte) any {
	if utf8.Valid(data) && json.Valid(data) {
		return json.RawMessage(data)
	}
	if utf8.Valid(data) {
		return struct {
			Text string `json:"text"`
		}{string(data)}
	}
	values := make([]uint16, len(data))
	for i, value := range data {
		values[i] = uint16(value)
	}
	return struct {
		Bytes []uint16 `json:"invalid_utf8_bytes"`
	}{values}
}

type FileAudit struct {
	mu       sync.Mutex
	file     *os.File
	outputs  []io.Writer
	sequence uint64
	previous string
	failed   bool
	Path     string
}

// Optional local outputs receive the complete record after the protected file
// has been synced. Failure of any required output stops further execution.
func NewAudit(dir string, outputs ...io.Writer) (*FileAudit, error) {
	for _, output := range outputs {
		if output == nil {
			return nil, errors.New("local audit output unavailable")
		}
	}
	if err := secureDirectory(dir); err != nil {
		return nil, err
	}
	name := filepath.Join(dir, "support-"+time.Now().UTC().Format("20060102T150405")+"-"+hex.EncodeToString(random(4))+".jsonl")
	f, e := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, e
	}
	return &FileAudit{file: f, outputs: append([]io.Writer(nil), outputs...), Path: name}, nil
}
func (a *FileAudit) Append(kind string, value any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failed {
		return errors.New("local audit unavailable")
	}
	a.sequence++
	body, e := json.Marshal(struct {
		Sequence uint64 `json:"sequence"`
		Time     string `json:"time"`
		Kind     string `json:"kind"`
		Previous string `json:"previous"`
		Data     any    `json:"data"`
	}{a.sequence, time.Now().UTC().Format(time.RFC3339Nano), kind, a.previous, value})
	if e != nil {
		a.failed = true
		return e
	}
	sum := sha256.Sum256(body)
	record, _ := json.Marshal(struct {
		Record json.RawMessage `json:"record"`
		SHA256 string          `json:"sha256"`
	}{body, hex.EncodeToString(sum[:])})
	record = append(record, '\n')
	n, e := a.file.Write(record)
	if e == nil && n == len(record) {
		e = a.file.Sync()
	}
	if e != nil || n != len(record) {
		a.failed = true
		return errors.New("local audit unavailable")
	}
	a.previous = hex.EncodeToString(sum[:])
	for _, output := range a.outputs {
		n, e := output.Write(record)
		if e != nil || n != len(record) {
			a.failed = true
			return errors.New("local audit output unavailable")
		}
	}
	return nil
}
func (a *FileAudit) Close() error { return a.file.Close() }

// VerifyAudit validates every serialized record, sequence and hash link locally.
// The file is never uploaded by the diagnostic protocol.
func VerifyAudit(reader io.Reader) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 2*MaxPacket)
	var previous string
	var sequence uint64
	for scanner.Scan() {
		var row struct {
			Record json.RawMessage `json:"record"`
			SHA256 string          `json:"sha256"`
		}
		if strict(scanner.Bytes(), &row) != nil {
			return ErrProtocol
		}
		sum := sha256.Sum256(row.Record)
		if hex.EncodeToString(sum[:]) != row.SHA256 {
			return ErrProtocol
		}
		var metadata struct {
			Sequence uint64 `json:"sequence"`
			Previous string `json:"previous"`
		}
		if json.Unmarshal(row.Record, &metadata) != nil || metadata.Sequence != sequence+1 || metadata.Previous != previous {
			return ErrProtocol
		}
		previous = row.SHA256
		sequence++
	}
	if scanner.Err() != nil || sequence == 0 {
		return ErrProtocol
	}
	return nil
}

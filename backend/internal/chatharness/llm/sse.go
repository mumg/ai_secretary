package llm

import (
	"bufio"
	"bytes"
	"io"
)

// readSSEFrame reads one SSE frame from r and returns its accumulated data
// payload. Comments, ids and event-name fields are ignored; multiple data
// lines are joined with \n per the SSE spec. io.EOF is returned only when the
// stream ends between frames.
func readSSEFrame(r *bufio.Reader) ([]byte, error) {
	var data []byte
	for {
		line, err := readLine(r)
		if err != nil {
			if err == io.EOF && data != nil {
				// Tolerate a stream that ends right after the last data line
				// without a trailing blank line.
				return data, nil
			}
			return nil, err
		}
		if len(line) == 0 {
			if data == nil {
				continue // stray blank line between frames
			}
			return data, nil
		}
		if line[0] == ':' {
			continue // comment / keep-alive
		}
		field, value, ok := bytes.Cut(line, []byte{':'})
		if !ok || !bytes.Equal(field, []byte("data")) {
			continue
		}
		value = bytes.TrimPrefix(value, []byte{' '})
		if data != nil {
			data = append(data, '\n')
		}
		data = append(data, value...)
	}
}

func readLine(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadBytes('\n')
	if len(line) > 0 && err == io.EOF {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	line = bytes.TrimSuffix(line, []byte{'\n'})
	line = bytes.TrimSuffix(line, []byte{'\r'})
	return line, nil
}

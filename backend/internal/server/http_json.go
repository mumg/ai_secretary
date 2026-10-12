package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

func requestJSON(ctx context.Context, method, endpoint string, body any, headers map[string]string) (M, int, error) {
	value, status, err := requestJSONValue(ctx, method, endpoint, body, headers)
	if err != nil {
		return nil, status, err
	}
	result, ok := value.(map[string]any)
	if !ok {
		return nil, status, errors.New("upstream JSON must be an object")
	}
	return M(result), status, nil
}

func requestJSONValue(ctx context.Context, method, endpoint string, body any, headers map[string]string) (any, int, error) {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, 0, errors.New("invalid endpoint")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	client := http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, response.StatusCode, fmt.Errorf("upstream HTTP %d", response.StatusCode)
	}
	var result any
	decoder := json.NewDecoder(io.LimitReader(response.Body, 32<<20))
	decoder.UseNumber()
	if err = decoder.Decode(&result); err != nil {
		return nil, response.StatusCode, fmt.Errorf("invalid upstream JSON: %w", err)
	}
	return result, response.StatusCode, nil
}

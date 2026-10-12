package server

import (
	"encoding/json"
	"strings"
)

const tokenPrefix = "mts-link-tokens:v1:"

func (q *request) sourceTokens(row M) (string, string) {
	encrypted := str(row, "credential_encrypted")
	if encrypted == "" {
		return q.fileSourceCredential(row), ""
	}
	plain := must(q.server.Config.Decrypt(encrypted))
	if row["source_type"] == "mts_link" && strings.HasPrefix(plain, tokenPrefix) {
		var value M
		check(json.Unmarshal([]byte(strings.TrimPrefix(plain, tokenPrefix)), &value))
		return str(value, "access_token"), str(value, "refresh_token")
	}
	return plain, ""
}

package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

func EmbeddingDefaults() Object {
	source := "external"
	endpoint := os.Getenv("RAG_EMBEDDING_URL")
	if os.Getenv("RAG_EMBEDDING_MANAGED_URL") != "" {
		source = "builtin"
		endpoint = ""
	}
	return Object{"source": source, "url": endpoint,
		"model":    Env("RAG_EMBEDDING_MODEL", "google/embeddinggemma-2"),
		"revision": Env("RAG_EMBEDDING_REVISION", "914f7f89142e33e77833254d9c9b90c3cef7303b")}
}

func ValidateEmbedding(settings Object) error {
	for field := range settings {
		if field != "source" && field != "url" && field != "model" && field != "revision" {
			return fmt.Errorf("invalid embedding setting %s", field)
		}
	}
	source := Text(settings, "source")
	if source != "builtin" && source != "external" {
		return fmt.Errorf("invalid embedding source")
	}
	for _, field := range []string{"url", "model", "revision"} {
		value, ok := settings[field].(string)
		if !ok || len(value) > 2048 || strings.ContainsAny(value, "\x00\r\n") {
			return fmt.Errorf("invalid embedding %s", field)
		}
	}
	if source == "external" && Text(settings, "url") != "" {
		u, err := url.Parse(Text(settings, "url"))
		if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("invalid embedding URL")
		}
		if strings.TrimSpace(Text(settings, "model")) == "" {
			return fmt.Errorf("embedding model is required")
		}
	}
	return nil
}

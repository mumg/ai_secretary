// Package llmlabprofile handles explicit, private model profiles for the local
// lab. Installed data is read in a read-only transaction, never used for tests.
package llmlabprofile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mumg/ai_secretary/backend/internal/config"
)

type Profile struct {
	Provider string         `json:"provider"`
	BaseURL  string         `json:"base_url"`
	Model    string         `json:"model"`
	APIKey   string         `json:"api_key,omitempty"`
	Settings map[string]any `json:"settings"`
	Defaults map[string]any `json:"defaults"`
}

func (p Profile) Validate() error {
	if p.Provider == "" || p.BaseURL == "" || p.Model == "" {
		return errors.New("model profile requires provider, base_url and model")
	}
	return nil
}

func Read(path string) (Profile, error) {
	var p Profile
	info, err := os.Stat(path)
	if err != nil {
		return p, errors.New("cannot read private model profile")
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 1<<20 {
		return p, errors.New("model profile must be a private regular file (chmod 600), at most 1 MiB")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return p, errors.New("cannot read private model profile")
	}
	if json.Unmarshal(b, &p) != nil {
		return p, errors.New("invalid model profile JSON")
	}
	return p, p.Validate()
}

func Write(path string, p Profile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	// Do not overwrite an existing profile or follow a symlink.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("profile already exists or cannot be created")
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

func FromInstalled(ctx context.Context, root string) (Profile, error) {
	var p Profile
	var ports struct {
		DatabasePort int `json:"databasePort"`
	}
	b, err := os.ReadFile(filepath.Join(root, "connection.json"))
	if err != nil || json.Unmarshal(b, &ports) != nil || ports.DatabasePort < 1 {
		return p, errors.New("cannot read installed database endpoint")
	}
	password, err := os.ReadFile(filepath.Join(root, "secrets/database-password"))
	if err != nil {
		return p, errors.New("cannot read installed database credential")
	}
	cfg, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://improver@127.0.0.1:%d/improver?sslmode=disable", ports.DatabasePort))
	if err != nil {
		return p, errors.New("invalid installed database endpoint")
	}
	cfg.ConnConfig.Password = strings.TrimSpace(string(password))
	source, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return p, errors.New("cannot connect to installed database")
	}
	defer source.Close()
	tx, err := source.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return p, errors.New("cannot open read-only installed database transaction")
	}
	defer tx.Rollback(context.Background())
	var encrypted string
	var settings, defaults []byte
	err = tx.QueryRow(ctx, `SELECT c.provider,c.base_url,c.model,COALESCE(c.api_key_encrypted,''),c.settings,COALESCE(s.payload->'llm','{}'::json)
		FROM llm_connections c CROSS JOIN system_settings s
		WHERE s.id=1 AND c.enabled AND c.id::text=(s.payload->>'llm_default_connection_id')`).Scan(&p.Provider, &p.BaseURL, &p.Model, &encrypted, &settings, &defaults)
	if err != nil {
		return p, errors.New("cannot read selected installed model connection")
	}
	if json.Unmarshal(settings, &p.Settings) != nil || json.Unmarshal(defaults, &p.Defaults) != nil {
		return p, errors.New("invalid installed model settings")
	}
	delete(p.Defaults, "api_key")
	delete(p.Defaults, "prompt_correction")
	if encrypted != "" {
		p.APIKey, err = (config.Config{MasterKeyFile: filepath.Join(root, "secrets/master-key")}).Decrypt(encrypted)
		if err != nil {
			return Profile{}, errors.New("cannot decrypt selected model credential")
		}
	}
	return p, p.Validate()
}

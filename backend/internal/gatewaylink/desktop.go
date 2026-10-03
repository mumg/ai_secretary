package gatewaylink

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// DesktopIdentity is the secret connection file imported by the light client.
// The outer gateway credential remains installation-scoped; the inner identity
// is unique so the personal server can revoke one desktop independently.
type DesktopIdentity struct {
	Version        int    `json:"version"`
	ID             string `json:"id"`
	Gateway        string `json:"gateway"`
	Installation   string `json:"installation_id"`
	OuterCert      string `json:"outer_cert_pem"`
	OuterKey       string `json:"outer_key_pem"`
	InnerServerPin string `json:"inner_server_sha256"`
	InnerCert      string `json:"inner_client_cert_pem"`
	InnerKey       string `json:"inner_client_key_pem"`
}

type desktopRecord struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
	IssuedAt    string `json:"issued_at"`
	Revoked     bool   `json:"revoked"`
}

func desktopRecords(dir string) ([]desktopRecord, error) {
	data, err := os.ReadFile(filepath.Join(dir, "desktop-clients.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []desktopRecord
	if err = json.Unmarshal(data, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func writeDesktopRecords(dir string, records []desktopRecord) error {
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "desktop-clients.json")
	tmp := path + ".tmp"
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func certFingerprint(pemText []byte) (string, error) {
	block, _ := pem.Decode(pemText)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", errors.New("invalid certificate")
	}
	digest := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(digest[:]), nil
}

func IssueDesktopIdentity(dir, id string) (DesktopIdentity, error) {
	var out DesktopIdentity
	if !validID(id) {
		return out, errors.New("invalid desktop identity")
	}
	cfg, err := Load(dir)
	if err != nil {
		return out, err
	}
	files := map[string][]byte{}
	for _, name := range []string{"client.crt", "client.key", "inner-server.crt"} {
		files[name], err = os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return out, err
		}
	}
	cert, key, err := leaf("desktop.internal", x509.ExtKeyUsageClientAuth)
	if err != nil {
		return out, err
	}
	fingerprint, err := certFingerprint(cert)
	if err != nil {
		return out, err
	}
	records, err := desktopRecords(dir)
	if err != nil {
		return out, err
	}
	for _, record := range records {
		if record.ID == id {
			return out, errors.New("duplicate desktop identity")
		}
	}
	serverBlock, _ := pem.Decode(files["inner-server.crt"])
	if serverBlock == nil {
		return out, errors.New("invalid inner server certificate")
	}
	serverPin := sha256.Sum256(serverBlock.Bytes)
	out = DesktopIdentity{Version: 1, ID: id, Gateway: cfg.Gateway,
		Installation: cfg.Installation, OuterCert: string(files["client.crt"]), OuterKey: string(files["client.key"]),
		InnerServerPin: hex.EncodeToString(serverPin[:]), InnerCert: string(cert), InnerKey: string(key)}
	records = append(records, desktopRecord{ID: id, Fingerprint: fingerprint, IssuedAt: time.Now().UTC().Format(time.RFC3339)})
	if err = writeDesktopRecords(dir, records); err != nil {
		return DesktopIdentity{}, err
	}
	return out, nil
}

func ListDesktopIdentities(dir string) ([]desktopRecord, error) { return desktopRecords(dir) }

func RevokeDesktopIdentity(dir, id string) error {
	records, err := desktopRecords(dir)
	if err != nil {
		return err
	}
	for i := range records {
		if records[i].ID == id {
			records[i].Revoked = true
			return writeDesktopRecords(dir, records)
		}
	}
	return os.ErrNotExist
}

// VerifyInnerClient preserves existing mobile credentials and additionally
// accepts only explicitly issued, non-revoked desktop certificates.
func VerifyInnerClient(dir string, rawCerts [][]byte) error {
	if len(rawCerts) != 1 {
		return errors.New("invalid inner client chain")
	}
	cert, err := x509.ParseCertificate(rawCerts[0])
	if err != nil {
		return err
	}
	if _, err = cert.Verify(x509.VerifyOptions{Roots: certPoolForInnerClient(dir), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err == nil {
		return nil
	}
	if time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) || !hasClientUsage(cert) {
		return errors.New("invalid desktop certificate")
	}
	digest := sha256.Sum256(rawCerts[0])
	fingerprint := hex.EncodeToString(digest[:])
	records, err := desktopRecords(dir)
	if err != nil {
		return err
	}
	for _, record := range records {
		if record.Fingerprint == fingerprint && !record.Revoked {
			return nil
		}
	}
	return errors.New("desktop identity not authorized")
}

func certPoolForInnerClient(dir string) *x509.CertPool {
	pool := x509.NewCertPool()
	if data, err := os.ReadFile(filepath.Join(dir, "inner-client.crt")); err == nil {
		pool.AppendCertsFromPEM(data)
	}
	return pool
}

func hasClientUsage(cert *x509.Certificate) bool {
	for _, usage := range cert.ExtKeyUsage {
		if usage == x509.ExtKeyUsageClientAuth {
			return true
		}
	}
	return false
}

func DesktopTLSConfig(dir string, inner tls.Certificate) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{inner},
		ClientAuth:            tls.RequireAnyClientCert,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error { return VerifyInnerClient(dir, raw) }}
}

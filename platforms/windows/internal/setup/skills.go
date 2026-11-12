package setup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

var skillChecksumPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

var bundledSkillIDs = []string{"merge-request-review", "mts-presentation", "mts-arch-c4", "mts-arch-adr", "mts-arch-ops", "skill-creator"}

// Skills have content digests rather than release numbers. Replace only known
// curated predecessors. Local edits are preserved; the API retains the disabled
// state when replacing the content of a known predecessor.
func installBundledSkillPackages(baseURL, directory string, client *http.Client) error {
	raw, err := os.ReadFile(filepath.Join(directory, "skills.json"))
	if os.IsNotExist(err) {
		return nil
	} // Existing installers may have no skills.
	if err != nil {
		return err
	}
	var packages []struct {
		ID       string   `json:"id"`
		File     string   `json:"file"`
		SHA256   string   `json:"sha256"`
		Replaces []string `json:"replaces"`
	}
	if len(raw) > 16<<10 || json.Unmarshal(raw, &packages) != nil || len(packages) < 1 || len(packages) > len(bundledSkillIDs) {
		return fmt.Errorf("invalid bundled skill manifest")
	}
	seen := map[string]bool{}
	for _, item := range packages {
		if !slices.Contains(bundledSkillIDs, item.ID) || item.File != item.ID+".zip" || !skillChecksumPattern.MatchString(item.SHA256) || seen[item.ID] {
			return fmt.Errorf("invalid bundled skill identity")
		}
		seen[item.ID] = true
		for _, digest := range item.Replaces {
			if !skillChecksumPattern.MatchString(digest) {
				return fmt.Errorf("invalid bundled skill predecessor")
			}
		}
	}
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		defer transport.CloseIdleConnections()
		client = &http.Client{Timeout: 60 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	response, err := client.Get(baseURL + "/api/v1/admin/skills")
	if err != nil {
		return err
	}
	var listing struct {
		Items []struct {
			ID     string `json:"id"`
			Digest string `json:"digest"`
		} `json:"items"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&listing)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK {
		return fmt.Errorf("cannot list installed skills: HTTP %d", response.StatusCode)
	}
	installed := map[string]string{}
	for _, item := range listing.Items {
		installed[item.ID] = item.Digest
	}
	for _, item := range packages {
		previous, exists := installed[item.ID]
		if exists && !slices.Contains(item.Replaces, previous) {
			continue
		}
		name := filepath.Join(directory, item.File)
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 32<<20 {
			return fmt.Errorf("invalid bundled skill file: %s", item.ID)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != item.SHA256 {
			return fmt.Errorf("invalid bundled skill checksum: %s", item.ID)
		}
		endpoint := baseURL + "/api/v1/admin/skills/packages"
		if exists {
			endpoint += "?replace_digest=" + previous
		}
		request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/zip")
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
			return fmt.Errorf("cannot install bundled skill %s: HTTP %d", item.ID, response.StatusCode)
		}
	}
	return nil
}

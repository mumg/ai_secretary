package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
)

// signatureImageCandidates finds reusable inline images from the user's sent mail.
// Outlook for macOS can put the image in a WebArchive while exposing only cid: HTML to browsers.
func (q *request) signatureImageCandidates() []M {
	q.w.Header().Set("Cache-Control", "no-store")
	_, addresses := q.identity()
	out := []M{}
	if len(addresses) == 0 {
		return out
	}
	rows := q.rows(`SELECT a.sha256, max(a.media_type) AS media_type, min(a.storage_path) AS storage_path,
      count(*) AS uses FROM attachments a JOIN communication_events e ON e.id=a.event_id
      WHERE e.direction='OUTGOING' AND a.media_type IN ('image/png','image/jpeg','image/gif')
        AND a.size_bytes BETWEEN 1 AND 262144
        AND EXISTS (SELECT 1 FROM json_array_elements(e.participants) p
          WHERE p->>'role'='from' AND lower(p->>'address')=ANY($1::text[]))
      GROUP BY a.sha256 ORDER BY count(*) DESC, a.sha256 LIMIT 8`, addresses)
	for _, row := range rows {
		file, err := os.Open(str(row, "storage_path"))
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(file, 256*1024+1))
		file.Close()
		if err != nil || len(data) == 0 || len(data) > 256*1024 || fmt.Sprintf("%x", sha256.Sum256(data)) != str(row, "sha256") || http.DetectContentType(data) != str(row, "media_type") {
			continue
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			continue
		}
		out = append(out, M{"content_type": row["media_type"], "data": base64.StdEncoding.EncodeToString(data), "uses": row["uses"], "width": config.Width, "height": config.Height})
	}
	return out
}

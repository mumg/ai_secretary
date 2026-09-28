package config

import (
	"encoding/base64"
	"net/http"
	"regexp"
)

var signatureImageID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validSignatureImage(id, media, data string) bool {
	if !signatureImageID.MatchString(id) || len(data) > 350000 {
		return false
	}
	if media != "image/png" && media != "image/jpeg" && media != "image/gif" {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	return err == nil && len(decoded) > 0 && len(decoded) <= 256*1024 && http.DetectContentType(decoded) == media
}

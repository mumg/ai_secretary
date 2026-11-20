package server

import (
	"strings"
	"testing"
)

// A table asked for in chat stays in the answer: planning, the goal review
// and the completion review all treat an unrequested file as a changed result.
// A request to analyze indexed documents again is an application change the
// user can grant explicitly; the review sees it in the permission catalog.
func TestChatPermissionCatalogNamesKnowledgeReanalysis(t *testing.T) {
	for _, permission := range chatPermissionCatalog() {
		if permission["flag"] == "app_admin" && strings.Contains(str(permission, "grants"), "повторно проанализировать документы или папки базы знаний") {
			return
		}
	}
	t.Fatal("app_admin does not name knowledge reanalysis")
}

// A reanalysis chat promised "documents analyzed" and polled the list until the
// repetition guard paused it; queued background work completes after the answer.

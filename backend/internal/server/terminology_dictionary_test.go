package server

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func dictionaryTestImport(terms ...M) M {
	if terms == nil {
		terms = []M{}
	}
	return M{"format": "ai-secretary-dictionary", "version": 1, "terms": terms}
}

func TestDictionaryPronunciationsCalculatedOnlyOnAddition(t *testing.T) {
	s := testServer(t)
	term := call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "EP"}, 201).(map[string]any)
	id := term["id"].(string)
	generated := term["generated_pronunciations"]
	if len(generated.([]any)) == 0 || term["status"] != "CONFIRMED" {
		t.Fatal("explicit addition did not prepare vocabulary")
	}
	// A sentinel distinguishes persisted hypotheses from a new calculation.
	ragJob(t, s, func(q *request) {
		q.exec(`UPDATE terminology_terms SET generated_pronunciations='["сохранённое чтение"]' WHERE id=$1`, id)
	})
	duplicate := call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "ep"}, 200).(map[string]any)
	if duplicate["id"] != id {
		t.Fatal("case variant created duplicate")
	}
	updated := call(t, s, "PUT", "/api/v1/terminology/terms/"+id, M{"canonical": "Cobalt", "user_pronunciations": []string{"кобальт", "Кобальт", "другое чтение"}}, 200).(map[string]any)
	if !reflect.DeepEqual(updated["generated_pronunciations"], []any{"сохранённое чтение"}) || len(updated["user_pronunciations"].([]any)) != 2 {
		t.Fatal("editing recalculated hypotheses or duplicated user values")
	}
	call(t, s, "POST", "/api/v1/terminology/import", dictionaryTestImport(M{"canonical": "COBALT", "user_pronunciations": []string{"новое чтение"}}), 200)
	items := call(t, s, "GET", "/api/v1/terminology/terms", nil, 200).(map[string]any)["items"].([]any)
	final := items[0].(map[string]any)
	if !reflect.DeepEqual(final["generated_pronunciations"], []any{"сохранённое чтение"}) || len(final["user_pronunciations"].([]any)) != 3 {
		t.Fatal("import recalculated existing entry or replaced user values")
	}
	call(t, s, "PUT", "/api/v1/terminology/terms/"+id, M{"user_pronunciations": []string{}}, 200)
	items = call(t, s, "GET", "/api/v1/terminology/terms", nil, 200).(map[string]any)["items"].([]any)
	if len(items[0].(map[string]any)["user_pronunciations"].([]any)) != 0 {
		t.Fatal("explicit edit did not remove user variants")
	}
}

func TestDictionaryImportMergesWithoutDeletingMissingWords(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "KeepDB", "user_pronunciations": []string{"оставить"}}, 201)
	call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "ZephyrDB", "user_pronunciations": []string{"зефир"}}, 201)
	input := dictionaryTestImport(
		M{"canonical": "  zephyrdb  ", "generated_pronunciations": []string{"новая гипотеза", "НОВАЯ ГИПОТЕЗА"}, "user_pronunciations": []string{"ЗЕФИР", "зефир ди би"}},
		M{"canonical": "ZephyrDB", "generated_pronunciations": []string{"НОВАЯ ГИПОТЕЗА"}, "user_pronunciations": []string{"третье чтение"}},
		M{"canonical": "NewDB", "user_pronunciations": []string{"новая база"}})
	result := call(t, s, "POST", "/api/v1/terminology/import", input, 200).(map[string]any)
	if result["added"] != float64(1) || result["merged"] != float64(2) {
		t.Fatal("incorrect merge counts", result)
	}
	before := call(t, s, "GET", "/api/v1/terminology/export", nil, 200)
	call(t, s, "POST", "/api/v1/terminology/import", input, 200)
	after := call(t, s, "GET", "/api/v1/terminology/export", nil, 200)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("repeated import changed dictionary")
	}
	items := after.(map[string]any)["terms"].([]any)
	if len(items) != 3 {
		t.Fatal("missing word deleted or duplicate entry created")
	}
	for _, raw := range items {
		term := raw.(map[string]any)
		if term["canonical"] == "ZephyrDB" && len(term["user_pronunciations"].([]any)) != 3 {
			t.Fatal("user values were not merged")
		}
	}
	// Validation is atomic even when an earlier entry was valid.
	for _, invalid := range []string{"x", "bad\x00phrase"} {
		call(t, s, "POST", "/api/v1/terminology/import", dictionaryTestImport(M{"canonical": "ValidDB"}, M{"canonical": invalid}), 422)
	}
	if !reflect.DeepEqual(after, call(t, s, "GET", "/api/v1/terminology/export", nil, 200)) {
		t.Fatal("invalid import partially applied")
	}
	call(t, s, "POST", "/api/v1/terminology/import", dictionaryTestImport(), 200)
	if !reflect.DeepEqual(after, call(t, s, "GET", "/api/v1/terminology/export", nil, 200)) {
		t.Fatal("empty import deleted dictionary")
	}
}

func TestDictionaryClearRequiresConfirmationAndExportRestoresIt(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "ZephyrDB", "user_pronunciations": []string{"зефир"}}, 201)
	exported := call(t, s, "GET", "/api/v1/terminology/export", nil, 200)
	for _, body := range []M{nil, {"confirm": false}, {"confirm": "true"}} {
		call(t, s, "DELETE", "/api/v1/terminology/terms", body, 422)
	}
	if !reflect.DeepEqual(exported, call(t, s, "GET", "/api/v1/terminology/export", nil, 200)) {
		t.Fatal("unconfirmed clear changed dictionary")
	}
	result := call(t, s, "DELETE", "/api/v1/terminology/terms", M{"confirm": true}, 200).(map[string]any)
	if result["deleted"] != float64(1) || s.processTerminologyMessages(context.Background()) || s.processTerminologyDocuments(context.Background()) {
		t.Fatal("clear failed or automatic population restarted")
	}
	items := call(t, s, "GET", "/api/v1/terminology/terms", nil, 200).(map[string]any)["items"].([]any)
	if len(items) != 0 {
		t.Fatal("dictionary not empty")
	}
	// Encode/decode through the portable JSON format, without database identifiers.
	data, _ := json.Marshal(exported)
	var file M
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/terminology/import", file, 200)
	if !reflect.DeepEqual(exported, call(t, s, "GET", "/api/v1/terminology/export", nil, 200)) {
		t.Fatal("export/import did not restore dictionary")
	}
}

func TestDictionaryCalculatedReadingsAreEditableWithoutRecalculation(t *testing.T) {
	s := testServer(t)
	term := call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "EP", "user_pronunciations": []string{"ручное чтение"}}, 201).(map[string]any)
	id := term["id"].(string)
	original := term["generated_pronunciations"].([]any)
	unchanged := original[0].(string)
	edited := call(t, s, "PUT", "/api/v1/terminology/terms/"+id, M{"generated_pronunciations": []string{unchanged, "исправленное чтение", "ИСПРАВЛЕННОЕ ЧТЕНИЕ"}}, 200).(map[string]any)
	if !reflect.DeepEqual(edited["generated_pronunciations"], []any{unchanged, "исправленное чтение"}) || !reflect.DeepEqual(edited["user_pronunciations"], []any{"ручное чтение"}) {
		t.Fatal("calculated list edit lost user variants or duplicated readings")
	}
	ragJob(t, s, func(q *request) {
		variant := q.one("SELECT * FROM terminology_variants WHERE term_id=$1 AND value='исправленное чтение'", id)
		if variant["status"] != "CONFIRMED" || variant["policy"] != "AUTO" {
			t.Fatal("explicit edit was not confirmed")
		}
		variant = q.one("SELECT * FROM terminology_variants WHERE term_id=$1 AND value=$2", id, unchanged)
		if variant["status"] != "HYPOTHESIS" || variant["policy"] != "SUGGEST" {
			t.Fatal("unchanged hypothesis was auto-confirmed")
		}
	})
	renamed := call(t, s, "PUT", "/api/v1/terminology/terms/"+id, M{"canonical": "RenamedDB"}, 200).(map[string]any)
	if !reflect.DeepEqual(renamed["generated_pronunciations"], edited["generated_pronunciations"]) {
		t.Fatal("rename recomputed edited readings")
	}
	call(t, s, "POST", "/api/v1/terminology/import", dictionaryTestImport(M{"canonical": "RenamedDB"}), 200)
	items := call(t, s, "GET", "/api/v1/terminology/export", nil, 200).(map[string]any)["terms"].([]any)
	if !reflect.DeepEqual(items[0].(map[string]any)["generated_pronunciations"], edited["generated_pronunciations"]) {
		t.Fatal("import recomputed edited readings")
	}
	call(t, s, "PUT", "/api/v1/terminology/terms/"+id, M{"generated_pronunciations": []string{}}, 200)
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM terminology_variants WHERE term_id=$1 AND origin='generated'", id), "n") != 0 {
			t.Fatal("removed calculated variants still active")
		}
	})
	items = call(t, s, "GET", "/api/v1/terminology/export", nil, 200).(map[string]any)["terms"].([]any)
	if !reflect.DeepEqual(items[0].(map[string]any)["user_pronunciations"], []any{"ручное чтение"}) {
		t.Fatal("clearing calculated readings deleted user readings")
	}
}

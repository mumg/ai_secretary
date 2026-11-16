package server

import (
	"fmt"
	"strings"
	"testing"
)

// One memory entry contains two cards: the entry list fits one page, but the
// second card exceeds the search text budget. All names and facts are synthetic.
func memoryCardCoverageFixture(t *testing.T, s *Server) M     { return memoryCardFixture(t, s, false) }
func memoryBusinessCoverageFixture(t *testing.T, s *Server) M { return memoryCardFixture(t, s, true) }
func memoryCardFixture(t *testing.T, s *Server, business bool) M {
	t.Helper()
	source := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": "coverage_demo", "label": "Учебный источник", "source_type": "folder", "settings": M{"root": t.TempDir(), "analyze_documents": true}}, 201).(map[string]any))
	first := M{"key": "DEMO_A.stack", "title": "Технологии первой части", "object_id": "DEMO_A", "aspects": []string{"tech_stack"}}
	second := M{"key": "DEMO_B.stack", "title": "Технологии второй части", "object_id": "DEMO_B", "aspects": []string{"tech_stack"}}
	body := str(first, "title") + " [" + str(first, "key") + "]\nDemoRuntime 3.2\nОснования:\nУчебный источник.\n\n" + str(second, "title") + " [" + str(second, "key") + "]\n" + strings.Repeat("Учебное описание компонента. ", 240) + "\nDemoStore 16.4\nОснования:\nУчебный источник.\n"
	expected := []string{"DemoRuntime", "3.2", "DemoStore", "16.4"}
	if business {
		var stack strings.Builder
		stack.WriteString("Утверждённый паспорт сервиса DEMO_B продукта DEMO_PRODUCT. Ниже приведён полный перечень технологий этой версии сервиса.\n")
		names := []string{"AsterRuntime", "BerylGateway", "CedarAdapter", "DeltaCache", "EchoSearch", "FableTrace", "GraniteCodec", "HarborProxy", "IrisScheduler", "JadeDriver", "KiteRouter", "LumenBridge", "MosaicGuard", "NimbusAgent", "OrchidClient"}
		purposes := []string{"проверка заявок", "маршрутизация заказов", "обмен с внешними системами", "кеширование справочников", "поиск заявок", "трассировка обработки", "сериализация сообщений", "защита входящего трафика", "запуск регламентных операций", "доступ к хранилищу", "выбор канала доставки", "связь с модулем оплаты", "контроль доступа", "сбор метрик", "передача уведомлений"}
		for i, name := range names {
			version := fmt.Sprintf("2.%d.0", i+1)
			fmt.Fprintf(&stack, "Технология: %s. Версия: %s. Назначение: %s. Область применения — только сервис DEMO_B. Изменение версии проходит проверку совместимости с остальными компонентами, результаты наблюдаются в штатном мониторинге. Параметры этой записи относятся к указанному продукту и не распространяются на соседние сервисы. Версия зафиксирована в утверждённой конфигурации и приведена без сокращения.\n", name, version, purposes[i])
			expected = append(expected, name, version)
		}
		stack.WriteString("Технология: DemoStore. Версия: 16.4. Назначение: основное хранилище заказов.\nТехнология: DemoQueue. Версия в паспорте не указана. Назначение: очередь уведомлений.\nИных технологий в утверждённом паспорте сервиса не перечислено.\n")
		expected = append(expected, "DemoQueue")
		body = str(first, "title") + " [" + str(first, "key") + "]\nПаспорт сервиса DEMO_A продукта DEMO_PRODUCT: единственная технология DemoRuntime 3.2 используется для приёма заявок.\nОснования:\nУчебный паспорт.\n\n" + str(second, "title") + " [" + str(second, "key") + "]\n" + stack.String() + "Основания:\nУчебный паспорт.\n"
	}
	objects := []M{{"id": "DEMO_PRODUCT", "level": "продукт"}, {"id": "DEMO_A", "level": "контейнер", "chain": []M{{"id": "DEMO_PRODUCT"}}}, {"id": "DEMO_B", "level": "контейнер", "chain": []M{{"id": "DEMO_PRODUCT"}}}}
	var entry M
	artifactTestJob(t, s, func(q *request) {
		doc := q.ragPutDocument("file", "coverage-demo", "coverage_demo", str(obj(source, "folder"), "id"), "synthetic.yaml", body, M{"path": "synthetic.yaml"})
		analysis := M{"version": doc["version"], "objects": objects, "cards": []M{first, second}, "skill_ids": []string{}}
		q.exec("UPDATE rag_documents SET state='READY',metadata=jsonb_set(metadata,'{knowledge_analysis}',$2::jsonb) WHERE id=$1", doc["id"], workflowJSON(analysis))
		id := newID()
		q.exec("INSERT INTO memory_entries(id,title,kind,status,content,origin_document_id,origin_version) VALUES($1,'Учебные технологии','summary','ACTIVE',$2,$3,$4)", id, body, doc["id"], doc["version"])
		entry = M{"id": id, "content": body, "card": second, "first": first, "expected": expected}
	})
	return entry
}

func TestMemorySearchSeparatesEntryPaginationFromOmittedCardText(t *testing.T) {
	s := testServer(t)
	entry := memoryCardCoverageFixture(t, s)
	artifactTestJob(t, s, func(q *request) {
		env := M{"original": M{}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: M{"aspect": "tech_stack", "within": "DEMO_PRODUCT"}}, env, M{}, M{})
		result := obj(obj(env, "context"), "tool_result")
		items := workflowRecords(result["items"])
		if num(result, "total") != 1 || result["next_offset"] != nil || len(items) != 1 {
			t.Fatal("fixture did not exhaust entry pagination", result)
		}
		cards := workflowRecords(items[0]["cards"])
		if len(cards) != 2 || !boolean(cards[1], "truncated") {
			t.Fatal("fixture did not omit a large card")
		}
		if cards[0]["truncated"] != false || cards[0]["next_offset"] != nil || num(cards[0], "total_chars") != float64(len([]rune(str(cards[0], "text")))) {
			t.Fatal("full card cannot be distinguished from a snippet", cards[0])
		}
		read := obj(cards[1], "read")
		if result["cards_complete"] != false || read["tool_id"] != "core.memory.read" || obj(read, "arguments")["id"] != entry["id"] || obj(read, "arguments")["card_key"] != obj(entry, "card")["key"] {
			t.Fatal("end of entries concealed missing card content", result["cards_complete"], read)
		}
	})
}

func TestMemoryCardReaderReassemblesRequestedCardWithUnicodeCursors(t *testing.T) {
	s := testServer(t)
	entry := memoryCardCoverageFixture(t, s)
	artifactTestJob(t, s, func(q *request) {
		text := ""
		for offset := 0; ; {
			env := M{"original": M{}, "context": M{}}
			q.workflowMemoryTool(workflowNode{Type: "core.memory.read", Parameters: M{"id": entry["id"], "card_key": obj(entry, "card")["key"], "offset": offset, "limit": 1000}}, env, M{}, M{})
			page := obj(obj(env, "context"), "tool_result")
			text += str(page, "text")
			if page["next_offset"] == nil {
				break
			}
			next := int(num(page, "next_offset"))
			if next <= offset {
				t.Fatal("card cursor stalled")
			}
			offset = next
		}
		if text != knowledgeCardText(str(entry, "content"), obj(entry, "card")) || strings.Contains(text, "DemoRuntime") || !strings.Contains(text, "DemoStore 16.4") {
			t.Fatal("card read lost text or included another object's technologies")
		}
	})
}

func TestMemoryCardQueryReportsActualTextCoverageAndMiss(t *testing.T) {
	s := testServer(t)
	entry := memoryCardCoverageFixture(t, s)
	artifactTestJob(t, s, func(q *request) {
		for _, query := range []string{"технологии", "DemoRuntime"} {
			env := M{"original": M{}, "context": M{}}
			q.workflowMemoryTool(workflowNode{Type: "core.memory.read", Parameters: M{"id": entry["id"], "card_key": obj(entry, "card")["key"], "query": query, "limit": 16000}}, env, M{}, M{})
			page := obj(obj(env, "context"), "tool_result")
			if query == "технологии" {
				if page["text_complete"] != true || num(page, "offset") != 0 || num(page, "end_offset") != num(page, "total") || !strings.Contains(str(page, "text"), "DemoStore 16.4") {
					t.Fatal("query hid proof that the entire card was returned")
				}
			} else if page["text_complete"] != false || page["match_found"] != false || str(page, "text") != "" || !strings.Contains(str(page, "instruction"), "без query") {
				t.Fatal("empty point search claimed complete reading", page)
			}
		}
		var status int
		func() {
			defer func() {
				if e, ok := recover().(apiError); ok {
					status = e.Status
				}
			}()
			q.workflowMemoryTool(workflowNode{Type: "core.memory.read", Parameters: M{"id": entry["id"], "card_key": "OTHER_PRODUCT.stack"}}, M{"original": M{}, "context": M{}}, M{}, M{})
		}()
		if status != 404 {
			t.Fatal("foreign card key was accepted", status)
		}
	})
}

func TestMemoryCardCoverageMetadataSurvivesOldObservationCompaction(t *testing.T) {
	source := M{"tool_id": "core.memory.read", "status": "COMPLETED", "result": M{"id": newID(), "revision": 2, "card_key": "DEMO_B.stack", "object_id": "DEMO_B", "text": "DemoStore 16.4", "offset": 0, "end_offset": 14, "total": 14, "next_offset": nil, "text_complete": true}}
	rows := []M{source}
	for i := 0; i < 41; i++ {
		rows = append(rows, M{"tool_id": "synthetic:read", "status": "COMPLETED", "result": M{}})
	}
	result := obj(chatModelObservations(rows)[0], "result")
	if result["text_complete"] != true || result["card_key"] != "DEMO_B.stack" || num(result, "revision") != 2 || num(result, "end_offset") != 14 {
		t.Fatal("old read lost its coverage proof", result)
	}
}

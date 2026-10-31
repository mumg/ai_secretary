package server

import (
	"net/url"
	"regexp"
)

func (s *Server) ryzenAIRoutes() {
	s.route("GET /api/v1/admin/llm/ryzen-ai", false, func(q *request) any {
		base, err := localLLMURL()
		if err != nil {
			return M{"managed": false, "state": "unsupported_platform", "models": []M{}}
		}
		state, err := managedModelRequest(q.Context, base, "GET", "/npu/status")
		if err != nil {
			fail(503, "Движок Ryzen AI NPU недоступен")
		}
		return state
	})
	s.route("POST /api/v1/admin/llm/ryzen-ai/check", false, func(q *request) any {
		base, err := localLLMURL()
		if err != nil {
			fail(503, err.Error())
		}
		state, err := managedModelRequest(q.Context, base, "POST", "/npu/check")
		if err != nil {
			fail(503, "Не удалось проверить Ryzen AI NPU")
		}
		return state
	})
	for _, action := range []string{"download", "activate", "deactivate", "delete"} {
		s.route("POST /api/v1/admin/llm/ryzen-ai/{model}/"+action, false, func(q *request) any {
			id := q.r.PathValue("model")
			if ok, _ := regexp.MatchString(`^[a-z0-9][a-z0-9.:-]+$`, id); len(id) > 100 || !ok {
				fail(422, "Некорректная модель NPU")
			}
			if action == "deactivate" || action == "delete" {
				selected := q.llmConfig()
				if str(selected, "provider") == "fastflowlm" && str(selected, "model") == id {
					fail(409, "Сначала выберите другую модель по умолчанию")
				}
			}
			base, err := localLLMURL()
			if err != nil {
				fail(503, err.Error())
			}
			state, err := managedModelRequest(q.Context, base, "POST", "/npu/"+action+"/"+url.PathEscape(id))
			if err != nil {
				fail(503, "Операция с моделью NPU не выполнена")
			}
			if action == "activate" {
				rows := q.rows("SELECT id FROM llm_connections WHERE provider='fastflowlm' AND model=$1 ORDER BY created_at LIMIT 1", id)
				if len(rows) == 0 {
					q.exec(`INSERT INTO llm_connections(id,label,provider,base_url,model,api_key_encrypted,settings,enabled) VALUES($1,$2,'fastflowlm',$3,$4,'',$5,true)`, newID(), id+" · Ryzen AI NPU", base+"/npu", id, workflowJSON(M{"max_parallel_requests": 1, "request_timeout_seconds": 180}))
				} else {
					q.exec("UPDATE llm_connections SET enabled=true,updated_at=now() WHERE id=$1", rows[0]["id"])
				}
			}
			if action == "deactivate" || action == "delete" {
				q.exec("UPDATE llm_connections SET enabled=false,updated_at=now() WHERE provider='fastflowlm' AND model=$1", id)
			}
			if action == "download" {
				q.status = 202
			}
			return state
		})
	}
}

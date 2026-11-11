package store

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLatestRevisionMatchesEmbeddedMigrations(t *testing.T) {
	files, err := fs.Glob(assets, "migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("list embedded migrations: %v", err)
	}
	latest := files[len(files)-1]
	if want := fmt.Sprintf("migrations/%04d.sql", LatestRevision); latest != want {
		t.Fatalf("latest embedded migration is %s, declared revision is %s", latest, want)
	}
}

func TestUpgradeExistingRevisionPreservesData(t *testing.T) {
	for _, start := range []int{21, 58, 67, 76, 106, 109, 121, 125, 127, 128} {
		t.Run(fmt.Sprint(start), func(t *testing.T) { testUpgradeExistingRevision(t, start) })
	}
}
func testUpgradeExistingRevision(t *testing.T, start int) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := "go_test_" + strings.ReplaceAll(UUID(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+Quote(name)); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+Quote(name)+" CASCADE"); admin.Close() })
	for revision := 1; revision <= start; revision++ {
		sql, err := assets.ReadFile(fmt.Sprintf("migrations/%04d.sql", revision))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(revision, err)
		}
	}
	if _, err = pool.Exec(ctx, fmt.Sprintf("CREATE TABLE alembic_version(version_num varchar(32) PRIMARY KEY); INSERT INTO alembic_version VALUES ('%04d')", start)); err != nil {
		t.Fatal(err)
	}
	task, err := Insert(ctx, pool, "tasks", Record{"title": "Существующая задача", "manually_created": true})
	if err != nil {
		t.Fatal(err)
	}
	if start == 125 {
		other, insertErr := Insert(ctx, pool, "tasks", Record{"title": "Связанная синтетическая задача", "manually_created": true})
		if insertErr != nil {
			t.Fatal(insertErr)
		}
		_, err = pool.Exec(ctx, `INSERT INTO context_links(left_kind,left_id,right_kind,right_id,relation,state,origin,reason)
 SELECT 'task',$1,'task',$2,relation,state,origin,'Synthetic decision'
 FROM (VALUES ('related','suggested','automatic'),('supports','confirmed','manual'),
 ('depends_on','confirmed','ai'),('result_of','confirmed','automatic'),('contradicts','rejected','manual')) AS v(relation,state,origin)`, task["id"], other["id"])
		if err != nil {
			t.Fatal("prepare context links", err)
		}
	}
	if start == 121 {
		_, err = pool.Exec(ctx, `INSERT INTO communication_sources(id,label,source_type,settings)
 VALUES('synthetic-folder','Synthetic folder','folder','{"root":"/sample/documents"}');
 INSERT INTO rag_folders(label,root,source_id) VALUES('Synthetic folder','/sample/documents','synthetic-folder')`)
		if err != nil {
			t.Fatal("prepare existing folder", err)
		}
	}
	if start == 76 {
		if _, err = pool.Exec(ctx, `INSERT INTO llm_recent_requests(request_type,outcome,input_bytes,output_bytes) VALUES('legacy-token-test','success',1200,300)`); err != nil {
			t.Fatal(err)
		}
	}
	if start == 106 {
		_, err = pool.Exec(ctx, `INSERT INTO chat_sessions(id,title) VALUES('00000000-0000-4000-8000-000000000004','Synthetic history');
INSERT INTO chat_requests(id,session_id,query,status,answer) VALUES('00000000-0000-4000-8000-000000000005','00000000-0000-4000-8000-000000000004','Historical question','COMPLETED','Historical answer')`)
		if err != nil {
			t.Fatal(err)
		}
	}
	if start == 58 {
		_, err = pool.Exec(ctx, `INSERT INTO tags(id,name,normalized_name) VALUES('00000000-0000-4000-8000-000000000001','Example project','example project');
  INSERT INTO rag_folders(id,label,root,project_id) VALUES('00000000-0000-4000-8000-000000000002','Example folder','/sample/documents','00000000-0000-4000-8000-000000000001');
  INSERT INTO rag_documents(kind,origin_id,folder_id,title,content,version) VALUES('file','sample-file','00000000-0000-4000-8000-000000000002','Guide','sample content','sample-version')`)
		if err != nil {
			t.Fatal(err)
		}
	}
	if start == 67 {
		_, err = pool.Exec(ctx, `
INSERT INTO communication_sources(id,label,source_type,enabled,settings)
 VALUES('legacy_source','Synthetic source','plugin',true,'{"cursor":"saved-position"}');
INSERT INTO plugin_installations(id,source_id,secret_encrypted,package_id,capability_id,enabled)
 VALUES('legacy_plugin','legacy_source','synthetic-encrypted-secret','gitlab_resources','merge_requests',true);
INSERT INTO llm_analysis_routes(id,steps,settings)
 VALUES('plugin:gitlab_resources:gitlab_mr_review','[{"connection_id":"synthetic-model"}]','{"temperature":0.2}');
INSERT INTO llm_recent_requests(request_type,running_at,wait_ms) VALUES('chat',now(),125);
INSERT INTO chat_requests(id,query) VALUES('00000000-0000-4000-8000-000000000003','Synthetic question');
INSERT INTO chat_request_live(request_id,partial_answer) VALUES('00000000-0000-4000-8000-000000000003','Saved draft');`)
		if err != nil {
			t.Fatal("prepare existing desktop schema", err)
		}
	}
	if start == 109 {
		_, err = pool.Exec(ctx, `INSERT INTO llm_connections(id,label,provider,base_url,model,api_key_encrypted,settings) VALUES('primary','Synthetic primary','ollama','http://localhost:11434','primary-model','synthetic-cipher','{"prompt_correction":"obsolete connection"}');
INSERT INTO llm_analysis_routes(id,steps,settings) VALUES('archive_answer','[{"connection_id":"primary","settings":{"temperature":0.2,"prompt_correction":"obsolete step"}},{"connection_id":"other"}]','{"temperature":0.5}');
INSERT INTO system_settings(id,payload) VALUES(1,'{"llm_prompt_corrections":{"archive_answer":"obsolete manual"},"llm":{"prompt_correction":"obsolete default"}}');
INSERT INTO llm_system_issues(issue_id,title) VALUES('synthetic-issue','Synthetic systemic issue');
INSERT INTO llm_temporary_corrections(correction_id,scope,request_type,rule_text,template_revision,status) VALUES('00000000-0000-4000-8000-000000000011','individual','archive_answer','obsolete individual','synthetic','needs_review');
INSERT INTO llm_temporary_corrections(correction_id,scope,issue_id,request_type,rule_text,template_revision,status) VALUES('00000000-0000-4000-8000-000000000012','systemic','synthetic-issue','task_extraction','approved systemic','synthetic','active');`)
		if err != nil {
			t.Fatal("prepare old model assignments", err)
		}
	}
	if err = Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, pool); err != nil {
		t.Fatal("repeat", err)
	}
	if start == 125 {
		var preserved bool
		err = pool.QueryRow(ctx, `SELECT
 (SELECT count(*)=4 FROM context_links WHERE reason='Synthetic decision')
 AND (SELECT count(*)=3 FROM context_links WHERE state='confirmed')
 AND (SELECT count(*)=1 FROM context_links WHERE state='rejected')
 AND NOT EXISTS(SELECT 1 FROM context_links WHERE state='suggested')
 AND to_regclass('context_match_queue') IS NULL
 AND to_regclass('context_task_embeddings') IS NULL
 AND to_regclass('context_match_materials') IS NULL`).Scan(&preserved)
		if err != nil || !preserved {
			t.Fatal("context cleanup lost explicit decisions or kept automatic matching", preserved, err)
		}
		// Node registration and cascading cleanup must continue after queue removal.
		if _, err = pool.Exec(ctx, "UPDATE tasks SET description='Changed synthetic context' WHERE id=$1", task["id"]); err != nil {
			t.Fatal(err)
		}
		created, insertErr := Insert(ctx, pool, "tasks", Record{"title": "Новая синтетическая задача", "manually_created": true})
		if insertErr != nil {
			t.Fatal(insertErr)
		}
		if _, err = pool.Exec(ctx, "DELETE FROM tasks WHERE id=$1", created["id"]); err != nil {
			t.Fatal(err)
		}
	}
	if start == 121 {
		var analyze bool
		if err = pool.QueryRow(ctx, "SELECT analyze_documents FROM rag_folders WHERE source_id='synthetic-folder'").Scan(&analyze); err != nil || analyze {
			t.Fatal("existing folder must retain opt-out after upgrade", analyze, err)
		}
		if err = pool.QueryRow(ctx, "UPDATE rag_folders SET analyze_documents=true WHERE source_id='synthetic-folder' RETURNING analyze_documents").Scan(&analyze); err != nil || !analyze {
			t.Fatal("folder analysis cannot be enabled after upgrade", analyze, err)
		}
	}
	if start == 109 {
		var preserved bool
		err = pool.QueryRow(ctx, `SELECT
   (SELECT connection_id='primary' AND settings='{"temperature":0.2}'::jsonb FROM llm_analysis_routes WHERE id='archive_answer')
   AND (SELECT api_key_encrypted='synthetic-cipher' AND settings='{}'::jsonb FROM llm_connections WHERE id='primary')
   AND (SELECT NOT (payload::jsonb ? 'llm_prompt_corrections') AND NOT ((payload::jsonb->'llm') ? 'prompt_correction') FROM system_settings WHERE id=1)
   AND (SELECT status='manual_disabled' FROM llm_temporary_corrections WHERE correction_id='00000000-0000-4000-8000-000000000011')
   AND (SELECT count(*)=1 FROM llm_temporary_correction_history WHERE correction_id='00000000-0000-4000-8000-000000000011' AND old_status='needs_review' AND new_status='manual_disabled')
   AND (SELECT status='active' AND rule_text='approved systemic' FROM llm_temporary_corrections WHERE correction_id='00000000-0000-4000-8000-000000000012')
   AND to_regclass('llm_cascade_waits') IS NULL`).Scan(&preserved)
		if err != nil || !preserved {
			t.Fatal("single-model upgrade lost configuration or retained personal rules", preserved, err)
		}
	}
	if start == 106 {
		var unread int
		err = pool.QueryRow(ctx, `SELECT count(*) FROM chat_requests WHERE result_revision>read_revision`).Scan(&unread)
		if err != nil || unread != 0 {
			t.Fatal("upgrade marked historical results unread", unread, err)
		}
	}
	if start == 76 {
		var count int
		err = pool.QueryRow(ctx, `SELECT count(*) FROM llm_recent_requests WHERE request_type='legacy-token-test' AND input_bytes=1200 AND output_bytes=300 AND input_tokens IS NULL AND output_tokens IS NULL`).Scan(&count)
		if err != nil || count != 1 {
			t.Fatal("historical token counters were fabricated", err, count)
		}
	}
	persisted, err := Get(ctx, pool, "tasks", task["id"])
	if err != nil || persisted["title"] != task["title"] || persisted["created_at"] != task["created_at"] {
		t.Fatal(persisted, err)
	}
	if start == 58 {
		var count int
		err = pool.QueryRow(ctx, `SELECT count(*) FROM rag_documents d JOIN rag_folders f ON f.id=d.folder_id
  JOIN communication_sources s ON s.id=f.source_id JOIN communication_source_tags st ON st.source_id=s.id
  JOIN tags t ON t.id=st.tag_id WHERE d.source_id=s.id AND d.version='sample-version' AND d.content='sample content'
  AND s.source_type='folder' AND t.parent_id IS NULL AND st.tag_id=f.project_id`).Scan(&count)
		if err != nil || count != 1 {
			t.Fatal("folder migration lost data", count, err)
		}
	}
	var revision string
	if start == 67 {
		var preserved bool
		err = pool.QueryRow(ctx, `SELECT
 (SELECT count(*)=1 FROM plugin_installations p JOIN plugin_installations a ON a.id=p.adapter_id
  JOIN communication_sources s ON s.id=p.source_id
  WHERE p.id='legacy_plugin' AND NOT p.is_adapter AND a.is_adapter AND p.enabled AND a.enabled
   AND p.source_id='legacy_source' AND s.settings->>'cursor'='saved-position'
   AND a.secret_encrypted=p.secret_encrypted AND NOT p.adapter_settings_migrated)
 AND (SELECT count(*)=1 FROM llm_analysis_routes old JOIN llm_analysis_routes new
  ON new.connection_id=old.connection_id AND new.settings=old.settings
  WHERE old.id='plugin:gitlab_resources:gitlab_mr_review' AND new.id='plugin:mr_review_workflow:code_review')
 AND (SELECT count(*)=1 FROM llm_recent_requests WHERE running_at IS NOT NULL AND wait_ms=125)
 AND (SELECT count(*)=1 FROM chat_request_live WHERE partial_answer='Saved draft')
 AND (SELECT count(*)=0 FROM workflow_runs)
 AND (SELECT count(*)=0 FROM workflow_data_requests)`).Scan(&preserved)
		if err != nil || !preserved {
			t.Fatal("desktop upgrade lost data or skipped workflow/adapter migrations", preserved, err)
		}
	}
	if err = pool.QueryRow(ctx, "SELECT version_num FROM alembic_version").Scan(&revision); err != nil || revision != fmt.Sprintf("%04d", LatestRevision) {
		t.Fatal(revision, err)
	}
	pool.Exec(ctx, "UPDATE alembic_version SET version_num='9999'")
	if err = Migrate(ctx, pool); err == nil {
		t.Fatal("future database revision accepted")
	}
}

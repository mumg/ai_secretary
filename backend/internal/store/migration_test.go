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
	for _, start := range []int{21, 58} {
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
	if start == 58 {
		_, err = pool.Exec(ctx, `INSERT INTO tags(id,name,normalized_name) VALUES('00000000-0000-4000-8000-000000000001','Example project','example project');
  INSERT INTO rag_folders(id,label,root,project_id) VALUES('00000000-0000-4000-8000-000000000002','Example folder','/sample/documents','00000000-0000-4000-8000-000000000001');
  INSERT INTO rag_documents(kind,origin_id,folder_id,title,content,version) VALUES('file','sample-file','00000000-0000-4000-8000-000000000002','Guide','sample content','sample-version')`)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, pool); err != nil {
		t.Fatal("repeat", err)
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
	if err = pool.QueryRow(ctx, "SELECT version_num FROM alembic_version").Scan(&revision); err != nil || revision != fmt.Sprintf("%04d", LatestRevision) {
		t.Fatal(revision, err)
	}
	pool.Exec(ctx, "UPDATE alembic_version SET version_num='9999'")
	if err = Migrate(ctx, pool); err == nil {
		t.Fatal("future database revision accepted")
	}
}

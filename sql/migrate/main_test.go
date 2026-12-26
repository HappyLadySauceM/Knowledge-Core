// Package main tests filesystem validation without connecting to a database.
// Package main 在不连接数据库的情况下测试迁移文件校验。
package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestLoadMigrationsSortsNumbersAndKeepsChecksums verifies numeric ordering and stable metadata.
// TestLoadMigrationsSortsNumbersAndKeepsChecksums 验证数字排序和稳定迁移信息。
func TestLoadMigrationsSortsNumbersAndKeepsChecksums(t *testing.T) {
	root := t.TempDir()
	writeMigration(t, root, "knowledge/010_index.sql", "CREATE INDEX sample_idx ON samples (id);")
	writeMigration(t, root, "identity/002_accounts.sql", "CREATE TABLE accounts (id bigint PRIMARY KEY);")
	writeMigration(t, root, "README.md", "ignored documentation")

	files, err := loadMigrations(root)
	if err != nil {
		t.Fatalf("load migrations: %v", err)
	}
	got := []string{files[0].version, files[1].version}
	want := []string{"identity/002_accounts", "knowledge/010_index"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("versions = %v, want %v", got, want)
	}
	if len(files[0].checksum) != 64 || files[0].sql == "" {
		t.Fatalf("migration metadata was incomplete: %#v", files[0])
	}
}

// TestRepositoryMigrationCatalogIsUnique ensures the checked-in domain migrations load in one global order.
// TestRepositoryMigrationCatalogIsUnique 确保仓库迁移文件可加载且全局编号唯一。
func TestRepositoryMigrationCatalogIsUnique(t *testing.T) {
	files, err := loadMigrations("../migrations")
	if err != nil {
		t.Fatalf("load repository migrations: %v", err)
	}
	if len(files) != 56 || files[55].version != "content/057_home_animations" || files[54].version != "content/056_sidebar" || files[53].version != "content/055_public_version" || files[52].version != "identity/054_call_metrics" || files[51].version != "agent/053_call_metrics" || files[50].version != "content/052_page_links" || files[49].version != "notification/051_mail_settings" || files[48].version != "identity/050_access" || files[47].version != "identity/049_mcp_details" || files[46].version != "agent/048_ai_calls" || files[45].version != "content/047_discovery" || files[44].version != "identity/046_profiles" || files[43].version != "content/045_readers" || files[42].version != "content/044_layout" || files[41].version != "content/043_pages" || files[40].version != "content/042_friend_links" || files[39].version != "content/041_site_pages" || files[38].version != "media/040_media_formats" || files[37].version != "media/039_media_documents" || files[36].version != "agent/038_ai" || files[35].version != "identity/037_mcp" || files[34].version != "content/036_autosave" || files[33].version != "content/035_note" || files[32].version != "content/034_cover_position" || files[31].version != "content/033_appearance" || files[30].version != "content/032_blog" || files[0].version != "identity/001_identity" || files[1].version != "organizations/002_organizations" || files[2].version != "notification/003_notification_outbox" || files[3].version != "organizations/005_ddd_boundaries" || files[4].version != "platform/006_observability" || files[5].version != "content/007_content" || files[6].version != "content/008_content_review" || files[7].version != "content/009_content_workspace" || files[8].version != "media/010_media" || files[9].version != "agent/011_agent" || files[10].version != "media/012_staged_upload" || files[11].version != "execution/013_execution" || files[12].version != "content/014_execution_attribution" || files[13].version != "execution/015_execution_imports" || files[14].version != "collaboration/016_collaboration" || files[15].version != "media/017_media_sources" || files[16].version != "content/018_content_sources" || files[17].version != "execution/019_reply_execution" || files[18].version != "collaboration/020_reply_messages" || files[19].version != "collaboration/021_reply_links" || files[20].version != "collaboration/022_group_references" || files[21].version != "knowledge/023_knowledge_review" || files[22].version != "knowledge/024_knowledge_feedback" || files[23].version != "agent/025_agent_skills" || files[24].version != "collaboration/026_human_message_window" || files[25].version != "knowledge/027_extraction_state" || files[26].version != "collaboration/028_message_idempotency" || files[27].version != "identity/029_must_change_password" || files[28].version != "identity/030_username" || files[29].version != "media/031_media_folder" {
		t.Fatalf("repository migration order = %#v", files)
	}
	if strings.Contains(files[0].sql, "email_outbox") || !strings.Contains(files[2].sql, "CREATE TABLE email_outbox") || !strings.Contains(files[2].sql, "email_outbox_failed_idx") {
		t.Fatal("email outbox schema must be owned by the notification migration")
	}
}

// TestLoadMigrationsRejectsDuplicateNumericVersions prevents unstable application order.
// TestLoadMigrationsRejectsDuplicateNumericVersions 阻止重复数字版本造成应用顺序不确定。
func TestLoadMigrationsRejectsDuplicateNumericVersions(t *testing.T) {
	root := t.TempDir()
	writeMigration(t, root, "identity/001_accounts.sql", "SELECT 1;")
	writeMigration(t, root, "knowledge/001_items.sql", "SELECT 2;")
	_, err := loadMigrations(root)
	if err == nil || !strings.Contains(err.Error(), "duplicate migration number") {
		t.Fatalf("error = %v, want duplicate migration number", err)
	}
}

// TestLoadMigrationsRejectsMalformedAndEmptySQL rejects migration files that cannot be safely tracked.
// TestLoadMigrationsRejectsMalformedAndEmptySQL 拒绝无法安全追踪的格式错误或空 SQL 文件。
func TestLoadMigrationsRejectsMalformedAndEmptySQL(t *testing.T) {
	for name, body := range map[string]string{
		"invalid.sql":       "SELECT 1;",
		"003_empty.sql":     "  \n\t",
		"004_Uppercase.sql": "SELECT 2;",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeMigration(t, root, name, body)
			if _, err := loadMigrations(root); err == nil {
				t.Fatal("expected invalid migration to be rejected")
			}
		})
	}
}

// writeMigration writes one numbered SQL file for isolated filesystem tests.
// writeMigration 为隔离的文件系统测试写入一份带编号的 SQL 文件。
func writeMigration(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create migration directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write migration: %v", err)
	}
}

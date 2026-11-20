package server

import (
	"bytes"
	"encoding/base64"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *Server) mcpAgentFileRoutes() {
	s.route("POST "+mcpAgentPath+"/workspaces/{workspace}/files", true, func(q *request) any {
		client := q.mcpAgentFileClient()
		workspace := q.mcpAgentWorkspace(client, q.id("workspace"), true)
		if q.r.Header.Get("Content-Type") != "application/octet-stream" {
			fail(415, "Expected application/octet-stream")
		}
		out := q.mcpAgentSaveFile(workspace, q.r.URL.Query().Get("filename"), q.r.Body, q.r.ContentLength)
		q.status = 201
		return out
	})
	s.route("GET "+mcpAgentPath+"/workspaces/{workspace}/files/{file}", true, func(q *request) any {
		client := q.mcpAgentFileClient()
		workspace := q.mcpAgentWorkspace(client, q.id("workspace"), false)
		fileID := q.id("file")
		file := q.mcpAgentFile(workspace, fileID)
		var offset int64
		if raw := q.r.URL.Query().Get("offset"); raw != "" {
			var err error
			offset, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || offset < 0 || offset > int64(num(file, "size_bytes")) {
				fail(422, "Некорректное смещение файла")
			}
		}
		if file["skill_id"] != nil {
			var data []byte
			check(q.db.QueryRow(q.Context, `SELECT substring(f.content from $2::integer)
FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id WHERE f.id=$1 AND s.enabled`, fileID, int(offset)+1).Scan(&data))
			return pluginFileDownload{data: data, filename: str(file, "filename"), mediaType: str(file, "media_type")}
		}
		return streamedPluginFile{file: q.pluginFileOpen(file), metadata: file, offset: offset}
	})
}

func (q *request) mcpAgentFileClient() string {
	q.w.Header().Set("Cache-Control", "no-store")
	if key := mcpAgentToken(q.r); key != "" {
		rows := q.rows(`SELECT id FROM mcp_agent_clients WHERE token_hash=$1 AND revoked_at IS NULL FOR SHARE`, key)
		if len(rows) > 0 {
			return str(rows[0], "id")
		}
	}
	q.w.Header().Set("WWW-Authenticate", `Bearer realm="ai-secretary"`)
	fail(401, "Invalid MCP token")
	return ""
}

func (q *request) mcpAgentSaveFile(workspace M, filename string, content io.Reader, size int64) M {
	media := q.editorFileMedia(M{}, filename)
	if media == "" {
		media = chatInputTypes[strings.ToLower(filepath.Ext(filename))]
	}
	file := q.saveToolFileStream(M{}, M{"filename": filename, "destination": "temporary"}, content, size, nil, true, media)
	q.exec("INSERT INTO chat_session_files(session_id,file_id) VALUES($1,$2)", workspace["id"], file["id"])
	out := q.chatFileMetadata(file)
	out["download_url"] = mcpAgentPath + "/workspaces/" + str(workspace, "id") + "/files/" + str(file, "id")
	delete(out, "editor")
	return out
}

func (q *request) mcpAgentPutFile(client string, args M) M {
	w := q.mcpAgentWorkspace(client, str(args, "workspace_id"), true)
	data, err := base64.StdEncoding.DecodeString(str(args, "base64"))
	if err != nil || len(data) == 0 {
		fail(422, "Ожидается файл в base64")
	}
	return q.mcpAgentSaveFile(w, str(args, "filename"), bytes.NewReader(data), int64(len(data)))
}

func (q *request) mcpAgentFile(workspace M, id string) M {
	assets := q.rows(`SELECT f.id,f.skill_id,f.path,f.media_type,f.sha256,octet_length(f.content) AS size_bytes
FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id WHERE f.id=$1 AND s.enabled`, id)
	if len(assets) > 0 {
		asset := assets[0]
		asset["filename"] = filepath.Base(str(asset, "path"))
		return asset
	}
	original := q.get("chat_requests", workspace["request_id"])
	projects := q.projectSubtree(stringsArray(original["tag_ids"]))
	rows := q.rows(`SELECT f.* FROM plugin_files f WHERE f.id=$1 AND f.deleted_at IS NULL AND (
 EXISTS(SELECT 1 FROM chat_session_files sf WHERE sf.session_id=$2 AND sf.file_id=f.id)
 OR EXISTS(SELECT 1 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE s.id=f.operation_id AND r.object_type='chat' AND r.object_id=$3)
 OR EXISTS(SELECT 1 FROM chat_previews p JOIN chat_preview_pages g ON g.preview_id=p.id WHERE p.session_id=$2 AND g.image_file_id=f.id)
 OR EXISTS(SELECT 1 FROM chat_artifacts a JOIN chat_artifact_revisions r ON r.artifact_id=a.id WHERE a.session_id=$2 AND r.file_id=f.id)
 OR (f.storage_kind='project' AND (f.project_id IS NULL OR $4 OR f.project_id::text=ANY($5::text[])))
 )`, id, workspace["id"], workspace["request_id"], chatReadsAllProjects(original), projects)
	if len(rows) == 0 {
		fail(404, "Файл MCP недоступен в рабочей области")
	}
	return rows[0]
}

func (q *request) mcpAgentReadFile(client string, args M) M {
	w := q.mcpAgentWorkspace(client, str(args, "workspace_id"), false)
	file := q.mcpAgentFile(w, str(args, "file_id"))
	requestedOffset := num(args, "offset")
	if requestedOffset > num(file, "size_bytes") {
		fail(422, "Смещение превышает размер файла")
	}
	offset := int64(requestedOffset)
	result := pick(file, "filename", "media_type", "size_bytes", "sha256")
	result["file_id"], result["download_url"], result["offset"] = file["id"], mcpAgentDownloadURL(str(w, "id"), str(file, "id"), offset), offset
	return result
}

func mcpAgentDownloadURL(workspace, fileID string, offset int64) string {
	url := mcpAgentPath + "/workspaces/" + workspace + "/files/" + fileID
	if offset > 0 {
		url += "?offset=" + strconv.FormatInt(offset, 10)
	}
	return url
}

func (q *request) mcpAgentReadSkill(client string, envelope, contract M) M {
	q.mcpAgentWorkspace(client, str(envelope, "workspace_id"), false)
	args := obj(envelope, "arguments")
	if issue := workflowSchemaProblem(contract, args); issue != "" {
		fail(422, issue)
	}
	skill := q.skillRead(str(args, "skill_id"))
	skill["text"] = skill["instructions"]
	delete(skill, "instructions")
	return skill
}

func (q *request) mcpAgentReadSkillFile(client string, envelope, contract M) M {
	w := q.mcpAgentWorkspace(client, str(envelope, "workspace_id"), false)
	args := obj(envelope, "arguments")
	id := str(args, "file_id")
	if !validUUID(id) {
		fail(422, skillFileIDRequired)
	}
	if issue := workflowSchemaProblem(contract, args); issue != "" {
		fail(422, issue)
	}
	result := q.skillReadFile(id, num(args, "offset"), num(args, "limit"))
	if !boolean(result, "text_available") {
		result["download_url"] = mcpAgentDownloadURL(str(w, "id"), id, 0)
	}
	return result
}

func mcpAgentSkillTextReply(result M, failed bool) *mcp.CallToolResult {
	if failed {
		return mcpAgentReply(result, true)
	}
	text := str(result, "text")
	if result["download_url"] != nil {
		text = "Бинарный ресурс. Скачайте его по download_url из structuredContent."
	}
	delete(result, "text")
	delete(result, "usage")
	return &mcp.CallToolResult{StructuredContent: result, Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

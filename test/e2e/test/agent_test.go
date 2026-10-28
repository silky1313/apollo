//go:build dev

package devtest

import (
	"bufio"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const recommendationPrompt = `请严格按顺序完成：
1. 调用 get_watch_history 查看我的观影记录；
2. 调用 search_videos 搜索“银翼杀手2049”；
3. 调用 search_videos 搜索“敦刻尔克”；
4. 调用 search_videos 搜索“西部世界”；
5. 调用 search_videos 搜索“幽灵公主”；
6. 只根据工具返回的数据，推荐我现在最适合继续或开始看的一部，并说明理由；
7. 最终回复必须使用 Markdown，包含以“## 推荐”开头的二级标题和至少一个以“- ”开头的无序列表项。`

type streamedTool struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type visibleAgentMessage struct {
	ID           string         `json:"id"`
	ParentID     *string        `json:"parentId"`
	Role         string         `json:"role"`
	Content      string         `json:"content"`
	Tools        []streamedTool `json:"tools"`
	StopReason   string         `json:"stopReason"`
	ErrorMessage string         `json:"errorMessage"`
}

type agentStream struct {
	Content            string
	Tools              []streamedTool
	Messages           []visibleAgentMessage
	AssistantMessageID string
	Done               bool
}

func TestAgentRecommendation(t *testing.T) {
	if !devConfig.agentEnabled {
		t.Skip("E2E_AGENT=0")
	}
	if !devConfig.aiConfigured {
		t.Skip("AI_API_KEY 未配置")
	}

	client, _ := loginTestUser(t, devConfig)

	response := client.post("/api/agent/chats", nil)
	expectStatus(t, response, http.StatusOK)
	var created struct {
		ID string `json:"id"`
	}
	response.decode(t, &created)
	if created.ID == "" {
		t.Fatal("empty chat id")
	}

	response = client.post("/api/agent/chats/"+created.ID+"/messages", map[string]any{
		"content":  recommendationPrompt,
		"parentId": nil,
	})
	expectStatus(t, response, http.StatusOK)
	stream := parseSSE(t, response.body)
	if !stream.Done {
		t.Fatalf("agent stream ended without done: %s", response.body)
	}
	var recommendation string
	for _, message := range stream.Messages {
		if message.ID == stream.AssistantMessageID {
			if message.Role != "assistant" || message.StopReason != "stop" {
				t.Fatalf("final message is not a completed assistant: %+v", message)
			}
			recommendation = message.Content
		}
	}
	if strings.TrimSpace(recommendation) == "" {
		t.Fatalf("agent returned no recommendation: %s", response.body)
	}
	if !strings.Contains(recommendation, "## 推荐") || !strings.Contains(recommendation, "\n- ") {
		t.Fatalf("agent did not return required Markdown: %s", recommendation)
	}
	assertStreamedTools(t, stream.Tools)

	results := loadToolResults(t, created.ID)
	historyText, historyCalled := results["get_watch_history"]
	searchTexts, searchCalled := results["search_videos"]
	if !historyCalled || len(historyText) == 0 {
		t.Fatalf("get_watch_history was not called; tools=%v", toolNames(results))
	}
	if !searchCalled || len(searchTexts) < 4 {
		t.Fatalf("search_videos was not called; tools=%v", toolNames(results))
	}

	var history struct {
		Watching      []map[string]any `json:"watching"`
		Finished      []map[string]any `json:"finished"`
		BarelyWatched []map[string]any `json:"barelyWatched"`
	}
	decodeJSONText(t, historyText[0], &history)
	if len(history.Watching)+len(history.Finished)+len(history.BarelyWatched) == 0 {
		t.Fatalf("history tool returned no data: %s", historyText[0])
	}

	var searchHitCount int
	for _, text := range searchTexts {
		var hits []map[string]any
		decodeJSONText(t, text, &hits)
		if len(hits) == 0 {
			t.Fatalf("search_videos returned empty data: %s", text)
		}
		searchHitCount += len(hits)
	}
	if searchHitCount == 0 {
		t.Fatalf("search_videos returned no data: %v", searchTexts)
	}

	response = client.get("/api/agent/chats/" + created.ID)
	expectStatus(t, response, http.StatusOK)
	var messages []visibleAgentMessage
	response.decode(t, &messages)
	if !reflect.DeepEqual(stream.Messages, messages) {
		t.Fatalf("stream and refreshed history differ:\nstream=%+v\nhistory=%+v", stream.Messages, messages)
	}
	var persistedTools []streamedTool
	for _, message := range messages {
		persistedTools = append(persistedTools, message.Tools...)
	}
	assertPersistedTools(t, persistedTools)

	t.Logf("Agent 推荐结果：\n%s", recommendation)
	t.Logf("保留对话 chatId=%s，可用账号 %s 登录后手动查看", created.ID, devConfig.username)
}

func parseSSE(t *testing.T, body []byte) agentStream {
	t.Helper()
	var content strings.Builder
	var result agentStream
	messageIndexes := make(map[string]int)
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			result.Done = true
			continue
		}
		var event struct {
			Type               string               `json:"type"`
			StreamID           string               `json:"streamId"`
			Content            string               `json:"content"`
			Error              string               `json:"error"`
			Done               bool                 `json:"done"`
			Tool               *streamedTool        `json:"tool"`
			Message            *visibleAgentMessage `json:"message"`
			AssistantMessageID string               `json:"assistantMessageId"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			t.Fatalf("decode SSE %q: %v", line, err)
		}
		if event.Error != "" {
			t.Fatalf("agent error: %s", event.Error)
		}
		content.WriteString(event.Content)
		if event.Type == "message_end" && event.Message != nil {
			if event.StreamID == "" || event.Message.ID == "" {
				t.Fatalf("message end has no identity: %s", line)
			}
			if index, ok := messageIndexes[event.StreamID]; ok {
				result.Messages[index] = *event.Message
			} else {
				messageIndexes[event.StreamID] = len(result.Messages)
				result.Messages = append(result.Messages, *event.Message)
			}
		}
		if event.Tool != nil {
			result.Tools = append(result.Tools, *event.Tool)
			index, ok := messageIndexes[event.StreamID]
			if !ok {
				t.Fatalf("tool has no owning assistant message: %s", line)
			}
			message := &result.Messages[index]
			if message.Role != "assistant" {
				t.Fatalf("tool owner is not assistant: %+v", message)
			}
			found := false
			for i := range message.Tools {
				if message.Tools[i].ID == event.Tool.ID {
					message.Tools[i] = *event.Tool
					found = true
					break
				}
			}
			if !found {
				message.Tools = append(message.Tools, *event.Tool)
			}
		}
		if event.Done {
			result.Done = true
			result.AssistantMessageID = event.AssistantMessageID
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	result.Content = content.String()
	return result
}

func assertStreamedTools(t *testing.T, tools []streamedTool) {
	t.Helper()
	started := make(map[string]streamedTool)
	completed := make(map[string]streamedTool)
	for _, tool := range tools {
		switch tool.Status {
		case "running":
			started[tool.ID] = tool
		case "success", "error":
			completed[tool.ID] = tool
		default:
			t.Fatalf("unexpected tool status: %+v", tool)
		}
	}
	for id, tool := range completed {
		if _, ok := started[id]; !ok {
			t.Fatalf("tool completed without start event: %+v", tool)
		}
		if tool.Status != "success" {
			t.Fatalf("tool failed: %+v", tool)
		}
	}
	assertToolCounts(t, completed)
}

func assertPersistedTools(t *testing.T, tools []streamedTool) {
	t.Helper()
	byID := make(map[string]streamedTool)
	for _, tool := range tools {
		if _, exists := byID[tool.ID]; exists {
			t.Fatalf("tool is displayed under multiple messages: %+v", tool)
		}
		byID[tool.ID] = tool
		if tool.Status != "success" {
			t.Fatalf("persisted tool is not successful: %+v", tool)
		}
	}
	assertToolCounts(t, byID)
}

func assertToolCounts(t *testing.T, tools map[string]streamedTool) {
	t.Helper()
	counts := make(map[string]int)
	for _, tool := range tools {
		counts[tool.Name]++
	}
	if counts["get_watch_history"] < 1 || counts["search_videos"] < 4 {
		t.Fatalf("missing expected tools: counts=%v tools=%v", counts, tools)
	}
}

func loadToolResults(t *testing.T, chatID string) map[string][]string {
	t.Helper()
	rows, err := database.Query(`
		SELECT payload
		FROM chat_messages
		WHERE chat_id = ? AND deleted_at IS NULL
		ORDER BY id
	`, chatID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	results := make(map[string][]string)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var message struct {
			Role     string `json:"role"`
			ToolName string `json:"toolName"`
			Content  []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatalf("decode chat payload %s: %v", raw, err)
		}
		if message.Role != "toolResult" {
			continue
		}
		for _, content := range message.Content {
			if content.Type == "text" {
				results[message.ToolName] = append(results[message.ToolName], content.Text)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return results
}

func TestAgentStreamProjection(t *testing.T) {
	userID, processID := "1", "2"
	user := visibleAgentMessage{ID: userID, Role: "user", Content: "推荐电影"}
	process := visibleAgentMessage{
		ID: processID, ParentID: &userID, Role: "assistant", Content: "查询观影记录", StopReason: "toolUse",
		Tools: []streamedTool{{ID: "call-1", Name: "get_watch_history", Status: "running"}},
	}
	final := visibleAgentMessage{ID: "4", ParentID: &processID, Role: "assistant", Content: "## 推荐\n- 银翼杀手2049", StopReason: "stop"}
	events := []map[string]any{
		{"type": "message_end", "streamId": "user", "message": user},
		{"type": "message_start", "streamId": "process", "parentId": userID},
		{"content": process.Content, "streamId": "process"},
		{"type": "message_end", "streamId": "process", "message": process},
		{"tool": streamedTool{ID: "call-1", Name: "get_watch_history", Status: "running"}, "streamId": "process"},
		{"tool": streamedTool{ID: "call-1", Name: "get_watch_history", Status: "success"}, "streamId": "process"},
		{"type": "message_start", "streamId": "final", "parentId": processID},
		{"content": final.Content, "streamId": "final"},
		{"type": "message_end", "streamId": "final", "message": final},
		{"done": true, "userMessageId": userID, "assistantMessageId": final.ID},
	}
	var body strings.Builder
	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		body.WriteString("data: " + string(data) + "\n\n")
	}
	stream := parseSSE(t, []byte(body.String()))
	process.Tools[0].Status = "success"
	want := []visibleAgentMessage{user, process, final}
	if !stream.Done || stream.AssistantMessageID != final.ID || !reflect.DeepEqual(stream.Messages, want) {
		t.Fatalf("stream projection=%+v, want messages=%+v", stream, want)
	}
}

func toolNames(results map[string][]string) []string {
	names := make([]string, 0, len(results))
	for name := range results {
		names = append(names, name)
	}
	return names
}

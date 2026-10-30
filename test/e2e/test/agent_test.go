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
	ID           string  `json:"id"`
	ParentID     *string `json:"parentId"`
	Role         string  `json:"role"`
	Content      string  `json:"content"`
	ToolCallID   string  `json:"toolCallId"`
	ToolName     string  `json:"toolName"`
	IsError      bool    `json:"isError"`
	StopReason   string  `json:"stopReason"`
	ErrorMessage string  `json:"errorMessage"`
}

type agentStream struct {
	Content  string
	Tools    []streamedTool
	Messages []visibleAgentMessage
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
	var recommendation string
	for _, message := range stream.Messages {
		if message.Role == "assistant" && message.StopReason == "stop" {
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

	response = client.get("/api/agent/chats/" + created.ID)
	expectStatus(t, response, http.StatusOK)
	var messages []visibleAgentMessage
	response.decode(t, &messages)
	if !reflect.DeepEqual(stream.Messages, messages) {
		t.Fatalf("stream and refreshed history differ:\nstream=%+v\nhistory=%+v", stream.Messages, messages)
	}
	var persistedTools []streamedTool
	for _, message := range messages {
		if message.Role != "toolResult" {
			continue
		}
		status := "success"
		if message.IsError {
			status = "error"
		}
		persistedTools = append(persistedTools, streamedTool{ID: message.ToolCallID, Name: message.ToolName, Status: status})
	}
	assertPersistedTools(t, persistedTools)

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

	t.Logf("Agent 推荐结果：\n%s", recommendation)
	t.Logf("保留对话 chatId=%s，可用账号 %s 登录后手动查看", created.ID, devConfig.username)
}

func parseSSE(t *testing.T, body []byte) agentStream {
	t.Helper()
	var content strings.Builder
	var result agentStream
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		var event struct {
			Type       string               `json:"type"`
			Error      string               `json:"error"`
			ToolCallID string               `json:"toolCallId"`
			ToolName   string               `json:"toolName"`
			IsError    bool                 `json:"isError"`
			Message    *visibleAgentMessage `json:"message"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			t.Fatalf("decode SSE %q: %v", line, err)
		}
		if event.Type == "error" || (event.Type == "" && event.Error != "") {
			t.Fatalf("agent error: %s", event.Error)
		}
		if event.Message != nil && event.Message.Role == "assistant" {
			content.WriteString(event.Message.Content)
		}
		if event.Type == "message_end" && event.Message != nil {
			if event.Message.ID == "" {
				t.Fatalf("message end has no identity: %s", line)
			}
			result.Messages = append(result.Messages, *event.Message)
		}
		if event.Type == "tool_execution_start" || event.Type == "tool_execution_end" {
			status := "running"
			if event.Type == "tool_execution_end" {
				status = "success"
				if event.IsError {
					status = "error"
				}
			}
			result.Tools = append(result.Tools, streamedTool{ID: event.ToolCallID, Name: event.ToolName, Status: status})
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
	userID, processID, toolID := "1", "2", "3"
	user := visibleAgentMessage{ID: userID, Role: "user", Content: "推荐电影"}
	process := visibleAgentMessage{ID: processID, ParentID: &userID, Role: "assistant", Content: "查询观影记录", StopReason: "toolUse"}
	toolMessage := visibleAgentMessage{ID: toolID, ParentID: &processID, Role: "toolResult", ToolCallID: "call-1", ToolName: "get_watch_history"}
	final := visibleAgentMessage{ID: "4", ParentID: &toolID, Role: "assistant", Content: "## 推荐\n- 银翼杀手2049", StopReason: "stop"}
	events := []map[string]any{
		{"type": "message_end", "message": user},
		{"type": "message_start", "message": process},
		{"type": "message_update", "message": process},
		{"type": "message_end", "message": process},
		{"type": "tool_execution_start", "toolCallId": "call-1", "toolName": "get_watch_history"},
		{"type": "tool_execution_end", "toolCallId": "call-1", "toolName": "get_watch_history", "isError": false},
		{"type": "message_end", "message": toolMessage},
		{"type": "message_end", "message": final},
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
	want := []visibleAgentMessage{user, process, toolMessage, final}
	if !reflect.DeepEqual(stream.Messages, want) || len(stream.Tools) != 2 {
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

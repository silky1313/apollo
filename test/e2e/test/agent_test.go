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

type agentMessage struct {
	Role         string          `json:"role"`
	Content      json.RawMessage `json:"content"`
	ToolCallID   string          `json:"toolCallId"`
	ToolName     string          `json:"toolName"`
	IsError      bool            `json:"isError"`
	StopReason   string          `json:"stopReason"`
	ErrorMessage string          `json:"errorMessage"`
}

type storedAgentMessage struct {
	ID        string       `json:"id"`
	ParentID  *string      `json:"parentId"`
	CreatedAt string       `json:"createdAt"`
	Message   agentMessage `json:"message"`
}

type agentStream struct {
	Tools      []streamedTool
	Messages   []storedAgentMessage
	AgentEnded bool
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
		if message.Message.Role == "system" {
			t.Fatal("system message must not enter persisted stream")
		}
		if message.Message.Role == "assistant" && message.Message.StopReason == "stop" {
			recommendation = agentMessageText(t, message.Message)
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
	var messages []storedAgentMessage
	response.decode(t, &messages)
	if !sameJSON(t, stream.Messages, messages) {
		t.Fatalf("stream and refreshed history differ:\nstream=%+v\nhistory=%+v", stream.Messages, messages)
	}
	var persistedTools []streamedTool
	for _, message := range messages {
		if message.Message.Role != "toolResult" {
			continue
		}
		status := "success"
		if message.Message.IsError {
			status = "error"
		}
		persistedTools = append(persistedTools, streamedTool{
			ID:     message.Message.ToolCallID,
			Name:   message.Message.ToolName,
			Status: status,
		})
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
			Type       string        `json:"type"`
			ID         string        `json:"id"`
			ParentID   *string       `json:"parentId"`
			CreatedAt  string        `json:"createdAt"`
			ToolCallID string        `json:"toolCallId"`
			ToolName   string        `json:"toolName"`
			IsError    bool          `json:"isError"`
			Message    *agentMessage `json:"message"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			t.Fatalf("decode SSE %q: %v", line, err)
		}
		if event.Type == "message_end" && event.Message != nil {
			if event.ID == "" {
				t.Fatalf("message end has no identity: %s", line)
			}
			result.Messages = append(result.Messages, storedAgentMessage{
				ID:        event.ID,
				ParentID:  event.ParentID,
				CreatedAt: event.CreatedAt,
				Message:   *event.Message,
			})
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
		if event.Type == "agent_end" {
			result.AgentEnded = true
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if !result.AgentEnded {
		t.Fatal("agent stream ended without agent_end")
	}
	return result
}

func agentMessageText(t *testing.T, message agentMessage) string {
	t.Helper()
	var text string
	if json.Unmarshal(message.Content, &text) == nil {
		return text
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(message.Content, &parts); err != nil {
		t.Fatalf("decode message content %s: %v", message.Content, err)
	}
	var content strings.Builder
	for _, part := range parts {
		if part.Type == "text" {
			content.WriteString(part.Text)
		}
	}
	return content.String()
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
		var entry struct {
			Type    string `json:"type"`
			Message struct {
				Role     string          `json:"role"`
				ToolName string          `json:"toolName"`
				Content  json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			t.Fatalf("decode chat payload %s: %v", raw, err)
		}
		if entry.Type != "message" {
			continue
		}
		message := entry.Message
		if message.Role != "toolResult" {
			continue
		}
		var contents []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(message.Content, &contents); err != nil {
			t.Fatalf("decode tool result content %s: %v", message.Content, err)
		}
		for _, content := range contents {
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
	user := storedAgentMessage{
		ID:        userID,
		CreatedAt: "2026-01-01T00:00:00.000Z",
		Message:   agentMessage{Role: "user", Content: json.RawMessage(`"推荐电影"`)},
	}
	process := storedAgentMessage{
		ID:        processID,
		ParentID:  &userID,
		CreatedAt: "2026-01-01T00:00:01.000Z",
		Message: agentMessage{
			Role:       "assistant",
			Content:    json.RawMessage(`[{"type":"text","text":"查询观影记录"}]`),
			StopReason: "toolUse",
		},
	}
	toolMessage := storedAgentMessage{
		ID:        toolID,
		ParentID:  &processID,
		CreatedAt: "2026-01-01T00:00:02.000Z",
		Message: agentMessage{
			Role:       "toolResult",
			Content:    json.RawMessage(`[]`),
			ToolCallID: "call-1",
			ToolName:   "get_watch_history",
		},
	}
	final := storedAgentMessage{
		ID:        "4",
		ParentID:  &toolID,
		CreatedAt: "2026-01-01T00:00:03.000Z",
		Message: agentMessage{
			Role:       "assistant",
			Content:    json.RawMessage(`[{"type":"text","text":"## 推荐\n- 银翼杀手2049"}]`),
			StopReason: "stop",
		},
	}
	events := []map[string]any{
		{"type": "message_end", "id": user.ID, "parentId": user.ParentID, "createdAt": user.CreatedAt, "message": user.Message},
		{"type": "message_start", "message": process.Message},
		{"type": "message_update", "message": process.Message},
		{"type": "message_end", "id": process.ID, "parentId": process.ParentID, "createdAt": process.CreatedAt, "message": process.Message},
		{"type": "tool_execution_start", "toolCallId": "call-1", "toolName": "get_watch_history", "args": map[string]any{}},
		{"type": "tool_execution_end", "toolCallId": "call-1", "toolName": "get_watch_history", "result": map[string]any{}, "isError": false},
		{"type": "message_end", "id": toolMessage.ID, "parentId": toolMessage.ParentID, "createdAt": toolMessage.CreatedAt, "message": toolMessage.Message},
		{"type": "message_end", "id": final.ID, "parentId": final.ParentID, "createdAt": final.CreatedAt, "message": final.Message},
		{"type": "agent_end", "messages": []agentMessage{user.Message, process.Message, toolMessage.Message, final.Message}},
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
	want := []storedAgentMessage{user, process, toolMessage, final}
	if !sameJSON(t, stream.Messages, want) || len(stream.Tools) != 2 {
		t.Fatalf("stream projection=%+v, want messages=%+v", stream, want)
	}
}

func sameJSON(t *testing.T, left, right any) bool {
	t.Helper()
	normalize := func(value any) any {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var normalized any
		if err := json.Unmarshal(data, &normalized); err != nil {
			t.Fatal(err)
		}
		return normalized
	}
	return reflect.DeepEqual(normalize(left), normalize(right))
}

func toolNames(results map[string][]string) []string {
	names := make([]string, 0, len(results))
	for name := range results {
		names = append(names, name)
	}
	return names
}

func TestAgentMemory(t *testing.T) {
	if !devConfig.agentEnabled {
		t.Skip("E2E_AGENT=0")
	}
	if !devConfig.aiConfigured {
		t.Skip("AI_API_KEY 未配置")
	}

	client, user := loginTestUser(t, devConfig)
	if _, err := database.Exec(`DELETE FROM user_memories WHERE user_id = ?`, user.ID); err != nil {
		t.Fatal(err)
	}
	before := listUserMemories(t, user.ID)

	chatID := createAgentChat(t, client)
	stream := sendAgentMessage(t, client, chatID, "我以后都不看恐怖片", nil)
	requireToolSuccess(t, stream.Tools, "save_memory")
	settings := listSettingsMemories(t, client)
	if !settingsContain(settings, avoidsHorror) {
		t.Fatalf("settings memories do not show that the user avoids horror: %+v", settings)
	}
	after := listUserMemories(t, user.ID)
	topic, firstContent, matches := newHorrorMemory(before, after)
	if matches != 1 || !avoidsHorror(firstContent) {
		t.Fatalf("want one new memory that the user does not watch horror, got %d; before=%v after=%v", matches, before, after)
	}
	if !settingsHave(settings, topic, firstContent) {
		t.Fatalf("settings missing topic %s content %q: %+v", topic, firstContent, settings)
	}

	if len(stream.Messages) == 0 {
		t.Fatal("first turn has no messages")
	}
	parentID := stream.Messages[len(stream.Messages)-1].ID
	stream = sendAgentMessage(t, client, chatID, "其实恐怖片也可以", &parentID)
	requireToolSuccess(t, stream.Tools, "save_memory")

	count := countUserMemory(t, user.ID, topic)
	if count != 1 {
		t.Fatalf("user_memories topic %s count=%d, want 1", topic, count)
	}
	updated := listUserMemories(t, user.ID)
	content, ok := updated[topic]
	if !ok || content == firstContent || !acceptsHorror(content) {
		t.Fatalf("topic %s content=%q, want one updated preference that horror is acceptable", topic, content)
	}
	if horrorTopics := topicsWhere(updated, containsHorror); len(horrorTopics) != 1 || horrorTopics[0] != topic {
		t.Fatalf("horror memories=%v, want only %s", horrorTopics, topic)
	}
	settings = listSettingsMemories(t, client)
	if !settingsHave(settings, topic, content) {
		t.Fatalf("settings missing updated topic %s content %q: %+v", topic, content, settings)
	}

	nextChatID := createAgentChat(t, client)
	stream = sendAgentMessage(t, client, nextChatID, "推荐一部现在可以看的", nil)
	requireToolSuccess(t, stream.Tools, "get_memories")
	requireToolSuccess(t, stream.Tools, "get_watch_history")
	results := loadToolResults(t, nextChatID)
	memoryTexts, memoryCalled := results["get_memories"]
	if _, historyCalled := results["get_watch_history"]; !memoryCalled || !historyCalled || len(memoryTexts) == 0 {
		t.Fatalf("recommendation did not read memories and history; tools=%v", toolNames(results))
	}
	for _, text := range memoryTexts {
		if !memoryResultHasContent(text, content) {
			t.Fatalf("get_memories result missing updated content %q: %s", content, text)
		}
	}
	t.Logf("memory topic=%s content=%s chats=%s,%s", topic, content, chatID, nextChatID)
}

func TestAgentMemoryMerge(t *testing.T) {
	if !devConfig.agentEnabled {
		t.Skip("E2E_AGENT=0")
	}
	if !devConfig.aiConfigured {
		t.Skip("AI_API_KEY 未配置")
	}

	client, user := loginTestUser(t, devConfig)
	internal := newAPIClient(t, devConfig.videoServerURL)
	authHeader := []string{"Authorization", "Bearer " + devConfig.agentToken}
	for _, topic := range []string{"avoid_horror", "horror_avoidance"} {
		response := internal.post("/internal/agent/memories", map[string]any{
			"userId":  user.ID,
			"topic":   topic,
			"content": "可以看恐怖片",
		}, authHeader...)
		expectStatus(t, response, http.StatusOK)
	}

	chatID := createAgentChat(t, client)
	stream := sendAgentMessage(t, client, chatID, "avoid_horror 和 horror_avoidance 说的是同一件恐怖片偏好，只留一条，删掉另一条。", nil)
	requireToolSuccess(t, stream.Tools, "delete_memory")

	left := listUserMemories(t, user.ID)
	var horror []string
	for topic, content := range left {
		if topic == "avoid_horror" || topic == "horror_avoidance" || containsHorror(content) {
			horror = append(horror, topic)
		}
	}
	if len(horror) != 1 {
		t.Fatalf("horror memories=%v contents=%v, want one", horror, left)
	}
	t.Logf("kept horror memory %s chat=%s", horror[0], chatID)
}

func TestAgentTmdbDetails(t *testing.T) {
	if !devConfig.agentEnabled {
		t.Skip("E2E_AGENT=0")
	}
	if !devConfig.aiConfigured {
		t.Skip("AI_API_KEY 未配置")
	}
	if !devConfig.tmdbConfigured {
		t.Skip("TMDB_API_KEY 未配置")
	}

	client, _ := loginTestUser(t, devConfig)
	chatID := createAgentChat(t, client)
	stream := sendAgentMessage(t, client, chatID, "《星际穿越》的导演是谁？TMDB 评分多少？请先查 TMDB 再回答。", nil)
	if !toolSucceeded(stream.Tools, "tmdb_search") && !toolSucceeded(stream.Tools, "tmdb_details") {
		t.Fatalf("TMDB details tools were not called successfully; tools=%+v", stream.Tools)
	}
	results := loadToolResults(t, chatID)
	if !toolResultHasText(results, "tmdb_search") && !toolResultHasText(results, "tmdb_details") {
		t.Fatalf("TMDB tool results are empty; tools=%v", toolNames(results))
	}
}

func TestAgentTmdbOutsideLibrary(t *testing.T) {
	if !devConfig.agentEnabled {
		t.Skip("E2E_AGENT=0")
	}
	if !devConfig.aiConfigured {
		t.Skip("AI_API_KEY 未配置")
	}
	if !devConfig.tmdbConfigured {
		t.Skip("TMDB_API_KEY 未配置")
	}

	client, _ := loginTestUser(t, devConfig)
	chatID := createAgentChat(t, client)
	stream := sendAgentMessage(t, client, chatID, "推荐几部 2020 年后的高分科幻电影，优先片库里没有的，并说明哪些能在片库播放。", nil)
	if !toolSucceeded(stream.Tools, "tmdb_discover") && !toolSucceeded(stream.Tools, "tmdb_search") && !toolSucceeded(stream.Tools, "tmdb_details") {
		t.Fatalf("TMDB recommendation tools were not called successfully; tools=%+v", stream.Tools)
	}
	requireToolSuccess(t, stream.Tools, "search_videos")

	results := loadToolResults(t, chatID)
	if !toolResultHasText(results, "search_videos") {
		t.Fatalf("search_videos result is empty; tools=%v", toolNames(results))
	}
	for _, name := range []string{"tmdb_search", "tmdb_details", "tmdb_discover"} {
		for _, text := range results[name] {
			if strings.Contains(text, `"collectionName"`) || strings.Contains(text, `"isDir"`) {
				t.Fatalf("%s result looks like a library playback hit: %s", name, text)
			}
		}
	}
}

func toolSucceeded(tools []streamedTool, name string) bool {
	for _, tool := range tools {
		if tool.Name == name && tool.Status == "success" {
			return true
		}
	}
	return false
}

func toolResultHasText(results map[string][]string, name string) bool {
	for _, text := range results[name] {
		if strings.TrimSpace(text) != "" {
			return true
		}
	}
	return false
}

func createAgentChat(t *testing.T, client *apiClient) string {
	t.Helper()
	response := client.post("/api/agent/chats", nil)
	expectStatus(t, response, http.StatusOK)
	var created struct {
		ID string `json:"id"`
	}
	response.decode(t, &created)
	if created.ID == "" {
		t.Fatal("empty chat id")
	}
	return created.ID
}

func sendAgentMessage(t *testing.T, client *apiClient, chatID, content string, parentID *string) agentStream {
	t.Helper()
	body := map[string]any{"content": content, "parentId": nil}
	if parentID != nil {
		body["parentId"] = *parentID
	}
	response := client.post("/api/agent/chats/"+chatID+"/messages", body)
	expectStatus(t, response, http.StatusOK)
	return parseSSE(t, response.body)
}

func requireToolSuccess(t *testing.T, tools []streamedTool, name string) {
	t.Helper()
	completed := 0
	for _, tool := range tools {
		if tool.Name != name || tool.Status == "running" {
			continue
		}
		if tool.Status != "success" {
			t.Fatalf("%s failed: %+v", name, tool)
		}
		completed++
	}
	if completed == 0 {
		t.Fatalf("%s was not called; tools=%+v", name, tools)
	}
}

type settingsMemory struct {
	Topic   string `json:"topic"`
	Content string `json:"content"`
}

func listSettingsMemories(t *testing.T, client *apiClient) []settingsMemory {
	t.Helper()
	response := client.get("/api/settings/memories")
	expectStatus(t, response, http.StatusOK)
	var memories []settingsMemory
	response.decode(t, &memories)
	return memories
}

func listUserMemories(t *testing.T, userID uint64) map[string]string {
	t.Helper()
	rows, err := database.Query(`SELECT topic, content FROM user_memories WHERE user_id = ?`, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	memories := make(map[string]string)
	for rows.Next() {
		var topic, content string
		if err := rows.Scan(&topic, &content); err != nil {
			t.Fatal(err)
		}
		memories[topic] = content
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return memories
}

func countUserMemory(t *testing.T, userID uint64, topic string) int {
	t.Helper()
	var count int
	if err := database.QueryRow(
		`SELECT COUNT(*) FROM user_memories WHERE user_id = ? AND topic = ?`,
		userID,
		topic,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func newHorrorMemory(before, after map[string]string) (topic, content string, matches int) {
	for savedTopic, savedContent := range after {
		if !avoidsHorror(savedContent) {
			continue
		}
		earlier, existed := before[savedTopic]
		if existed && earlier == savedContent {
			continue
		}
		matches++
		topic = savedTopic
		content = savedContent
	}
	return topic, content, matches
}

func avoidsHorror(content string) bool {
	return strings.Contains(content, "不看") && strings.Contains(content, "恐怖")
}

func acceptsHorror(content string) bool {
	if !containsHorror(content) || strings.Contains(content, "不可以") {
		return false
	}
	return strings.Contains(content, "可以接受") ||
		strings.Contains(content, "可以看") ||
		strings.Contains(content, "也可以") ||
		strings.Contains(content, "无需")
}

func containsHorror(content string) bool {
	return strings.Contains(content, "恐怖")
}

func settingsContain(memories []settingsMemory, match func(string) bool) bool {
	for _, memory := range memories {
		if match(memory.Content) {
			return true
		}
	}
	return false
}

func settingsHave(memories []settingsMemory, topic, content string) bool {
	for _, memory := range memories {
		if memory.Topic == topic && memory.Content == content {
			return true
		}
	}
	return false
}

func topicsWhere(memories map[string]string, match func(string) bool) []string {
	var topics []string
	for topic, content := range memories {
		if match(content) {
			topics = append(topics, topic)
		}
	}
	return topics
}

func memoryResultHasContent(text, content string) bool {
	if strings.Contains(text, content) {
		return true
	}
	var memories []settingsMemory
	if json.Unmarshal([]byte(text), &memories) != nil {
		return false
	}
	for _, memory := range memories {
		if memory.Content == content {
			return true
		}
	}
	return false
}

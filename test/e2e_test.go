// Package e2e 以黑盒 HTTP 方式验证整条链路，环境由 make e2e 拉起。
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

const (
	folder   = "测试"
	video    = folder + "/test-movie.mp4"
	subtitle = folder + "/test-movie.srt"
	password = "password123"
)

var (
	baseURL = env("E2E_BASE_URL", "http://localhost:18080")
	webURL  = os.Getenv("E2E_WEB_URL")
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func TestMain(m *testing.M) {
	if err := waitReady(baseURL, 90*time.Second); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func waitReady(base string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if resp, err := http.Get(base + "/api/auth/me"); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return nil
			}
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("server %s not ready after %s", base, timeout)
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, base string) *client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

type response struct {
	status int
	header http.Header
	body   []byte
}

type errBody struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

func (r response) err() errBody {
	var e errBody
	_ = json.Unmarshal(r.body, &e)
	return e
}

func (r response) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

// do 的 body 为 string 时原样发送（用于构造坏 JSON），其余按 JSON 编码；headers 为成对的 k, v。
func (c *client) do(method, path string, body any, headers ...string) response {
	c.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			c.t.Fatal(err)
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: data}
}

func (c *client) get(path string, headers ...string) response {
	return c.do(http.MethodGet, path, nil, headers...)
}

func (c *client) post(path string, body any, headers ...string) response {
	return c.do(http.MethodPost, path, body, headers...)
}

// expectErr 断言状态码、错误码，msg 非空时要求文案包含它。
func expectErr(t *testing.T, r response, status int, code, msg string) {
	t.Helper()
	e := r.err()
	if r.status != status || e.Code != code || !strings.Contains(e.Error, msg) {
		t.Errorf("got %d %s, want %d code=%s msg~%q", r.status, r.body, status, code, msg)
	}
}

func expectStatus(t *testing.T, r response, status int) {
	t.Helper()
	if r.status != status {
		t.Fatalf("got %d %s, want %d", r.status, r.body, status)
	}
}

func q(path string) string { return url.QueryEscape(path) }

func newUsername() string { return fmt.Sprintf("e2e_%d", rand.IntN(1_000_000_000)) }

// loggedIn 注册一个新用户并返回已带 cookie 的客户端。
func loggedIn(t *testing.T) *client {
	t.Helper()
	c := newClient(t, baseURL)
	r := c.post("/api/auth/register", map[string]string{"username": newUsername(), "password": password})
	expectStatus(t, r, http.StatusOK)
	return c
}

func TestAuth(t *testing.T) {
	c := newClient(t, baseURL)
	name := newUsername()
	creds := map[string]string{"username": name, "password": password}

	t.Run("unauthorized", func(t *testing.T) {
		expectErr(t, c.get("/api/auth/me"), 401, "auth.unauthorized", "请先登录")
	})
	t.Run("validation zh", func(t *testing.T) {
		r := c.post("/api/auth/register", map[string]string{"username": "a", "password": "123"})
		expectErr(t, r, 400, "common.invalid_params", "用户名长度必须至少为2个字符；密码长度必须至少为8个字符")
	})
	t.Run("validation en", func(t *testing.T) {
		r := c.post("/api/auth/register", map[string]string{"username": "a!", "password": password}, "Accept-Language", "en-US,en;q=0.9")
		expectErr(t, r, 400, "common.invalid_params", "Username may only contain letters, digits and underscores")
	})
	t.Run("unsupported lang falls back to zh", func(t *testing.T) {
		r := c.post("/api/auth/register", map[string]string{}, "Accept-Language", "ja")
		expectErr(t, r, 400, "common.invalid_params", "用户名为必填字段")
	})
	t.Run("bad json", func(t *testing.T) {
		expectErr(t, c.post("/api/auth/register", "{bad"), 400, "common.invalid_body", "请求格式错误")
	})
	t.Run("wrong type", func(t *testing.T) {
		expectErr(t, c.post("/api/auth/register", `{"username":1}`), 400, "common.invalid_body", "")
	})
	t.Run("register", func(t *testing.T) {
		r := c.post("/api/auth/register", creds)
		expectStatus(t, r, 200)
		var u struct {
			ID       uint64 `json:"id"`
			Username string `json:"username"`
		}
		r.decode(t, &u)
		if u.ID == 0 || u.Username != name {
			t.Errorf("user = %+v", u)
		}
	})
	t.Run("username taken, lang query wins", func(t *testing.T) {
		r := c.post("/api/auth/register?lang=en-US", creds, "Accept-Language", "zh-CN")
		expectErr(t, r, 409, "user.username_taken", "Username is already taken")
	})
	t.Run("bad credentials", func(t *testing.T) {
		r := c.post("/api/auth/login", map[string]string{"username": name, "password": "wrongpass1"})
		expectErr(t, r, 401, "user.bad_credentials", "用户名或密码错误")
	})
	t.Run("unknown user", func(t *testing.T) {
		r := c.post("/api/auth/login", map[string]string{"username": newUsername(), "password": password})
		expectErr(t, r, 401, "user.bad_credentials", "")
	})
	t.Run("login and me", func(t *testing.T) {
		fresh := newClient(t, baseURL)
		expectStatus(t, fresh.post("/api/auth/login", creds), 200)
		r := fresh.get("/api/auth/me")
		expectStatus(t, r, 200)
		if !strings.Contains(string(r.body), name) {
			t.Errorf("me = %s", r.body)
		}
	})
	t.Run("logout", func(t *testing.T) {
		expectStatus(t, c.get("/api/auth/me"), 200)
		expectStatus(t, c.post("/api/auth/logout", nil), 204)
		expectErr(t, c.get("/api/auth/me"), 401, "auth.unauthorized", "")
	})
	t.Run("forged token", func(t *testing.T) {
		u, _ := url.Parse(baseURL)
		fake := newClient(t, baseURL)
		fake.http.Jar.SetCookies(u, []*http.Cookie{{Name: "apollo_token", Value: "not-a-jwt"}})
		expectErr(t, fake.get("/api/auth/me"), 401, "auth.unauthorized", "")
	})
}

func TestMedia(t *testing.T) {
	c := loggedIn(t)

	t.Run("config", func(t *testing.T) {
		r := c.get("/api/config")
		expectStatus(t, r, 200)
		if !strings.Contains(string(r.body), folder) {
			t.Errorf("config = %s", r.body)
		}
	})
	t.Run("list folders", func(t *testing.T) {
		var items []struct {
			Name         string `json:"name"`
			IsCollection bool   `json:"isCollection"`
		}
		r := c.get("/api/videos")
		expectStatus(t, r, 200)
		r.decode(t, &items)
		if len(items) != 1 || items[0].Name != folder || !items[0].IsCollection {
			t.Errorf("folders = %+v", items)
		}
	})
	t.Run("list videos", func(t *testing.T) {
		var items []struct {
			Path string `json:"path"`
			Size int64  `json:"size"`
		}
		r := c.get("/api/videos?path=" + q(folder))
		expectStatus(t, r, 200)
		r.decode(t, &items)
		var found bool
		for _, it := range items {
			if strings.HasSuffix(it.Path, ".srt") {
				t.Errorf("subtitle listed as video: %s", it.Path)
			}
			found = found || (it.Path == video && it.Size > 0)
		}
		if !found {
			t.Errorf("videos = %+v", items)
		}
	})
	t.Run("folder not found", func(t *testing.T) {
		expectErr(t, c.get("/api/videos?path="+q("不存在/x")), 404, "media.folder_not_found", "目录「不存在」不存在")
	})
	t.Run("path traversal", func(t *testing.T) {
		expectErr(t, c.get("/api/videos/stream?path="+q(folder+"/../../etc/passwd")), 403, "media.path_forbidden", "")
	})
	t.Run("stream full", func(t *testing.T) {
		r := c.get("/api/videos/stream?path=" + q(video))
		expectStatus(t, r, 200)
		if r.header.Get("Content-Type") != "video/mp4" || r.header.Get("Accept-Ranges") != "bytes" || len(r.body) == 0 {
			t.Errorf("headers = %v, len = %d", r.header, len(r.body))
		}
	})
	t.Run("stream range", func(t *testing.T) {
		r := c.get("/api/videos/stream?path="+q(video), "Range", "bytes=0-99")
		expectStatus(t, r, 206)
		if len(r.body) != 100 || !strings.HasPrefix(r.header.Get("Content-Range"), "bytes 0-99/") {
			t.Errorf("len = %d, content-range = %q", len(r.body), r.header.Get("Content-Range"))
		}
	})
	t.Run("stream range not satisfiable", func(t *testing.T) {
		expectStatus(t, c.get("/api/videos/stream?path="+q(video), "Range", "bytes=999999999999-"), 416)
	})
	t.Run("stream not video", func(t *testing.T) {
		expectErr(t, c.get("/api/videos/stream?path="+q(subtitle)), 400, "media.not_video", "")
	})
	t.Run("stream missing file", func(t *testing.T) {
		expectErr(t, c.get("/api/videos/stream?path="+q(folder+"/nope.mp4")), 404, "media.file_not_found", "")
	})
	t.Run("stream missing path", func(t *testing.T) {
		expectErr(t, c.get("/api/videos/stream", "Accept-Language", "en-US"), 400, "common.invalid_params", "Path is required")
	})
	t.Run("subtitle", func(t *testing.T) {
		r := c.get("/api/videos/subtitle?path=" + q(subtitle))
		expectStatus(t, r, 200)
		if !strings.Contains(string(r.body), "apollo e2e subtitle") {
			t.Errorf("subtitle = %s", r.body)
		}
	})
	t.Run("subtitle not subtitle", func(t *testing.T) {
		expectErr(t, c.get("/api/videos/subtitle?path="+q(video)), 400, "media.not_subtitle", "不是字幕文件")
	})
}

type playback struct {
	Path        string  `json:"path"`
	PositionSec float64 `json:"positionSec"`
	DurationSec float64 `json:"durationSec"`
	OpenCount   int     `json:"openCount"`
	ResumeSec   float64 `json:"resumeSec"`
	FirstOpened string  `json:"firstOpenedAt"`
	LastOpened  string  `json:"lastOpenedAt"`
	UpdatedAt   string  `json:"updatedAt"`
}

func TestHistory(t *testing.T) {
	c := loggedIn(t)
	progress := func(pos, dur float64) map[string]any {
		return map[string]any{"path": video, "positionSec": pos, "durationSec": dur}
	}

	t.Run("not opened", func(t *testing.T) {
		expectErr(t, c.get("/api/videos/history?path="+q(video)), 404, "history.not_found", "")
	})
	t.Run("empty list", func(t *testing.T) {
		r := c.get("/api/videos/history")
		expectStatus(t, r, 200)
		if strings.TrimSpace(string(r.body)) != "[]" {
			t.Errorf("list = %s", r.body)
		}
	})
	t.Run("open", func(t *testing.T) {
		var p playback
		r := c.post("/api/videos/history/open", map[string]string{"path": video})
		expectStatus(t, r, 200)
		r.decode(t, &p)
		if p.OpenCount != 1 || p.FirstOpened == "" || p.FirstOpened != p.LastOpened {
			t.Errorf("open = %+v", p)
		}
		// 时间由 MySQL 生成并以 UTC 存取，与本机时间应在同一时刻附近。
		ts, err := time.Parse(time.RFC3339Nano, p.FirstOpened)
		if err != nil || time.Since(ts).Abs() > 5*time.Minute {
			t.Errorf("firstOpenedAt = %s, err = %v", p.FirstOpened, err)
		}
	})
	t.Run("reopen counts", func(t *testing.T) {
		var p playback
		r := c.post("/api/videos/history/open", map[string]string{"path": video})
		expectStatus(t, r, 200)
		r.decode(t, &p)
		if p.OpenCount != 2 {
			t.Errorf("openCount = %d", p.OpenCount)
		}
	})
	t.Run("save progress", func(t *testing.T) {
		expectStatus(t, c.post("/api/videos/history/progress", progress(42, 100)), 204)
		var p playback
		r := c.get("/api/videos/history?path=" + q(video))
		expectStatus(t, r, 200)
		r.decode(t, &p)
		if p.PositionSec != 42 || p.DurationSec != 100 || p.ResumeSec != 42 {
			t.Errorf("history = %+v", p)
		}
	})
	t.Run("list", func(t *testing.T) {
		var list []playback
		r := c.get("/api/videos/history")
		expectStatus(t, r, 200)
		r.decode(t, &list)
		if len(list) != 1 || list[0].Path != video {
			t.Errorf("list = %+v", list)
		}
	})
	t.Run("out of range", func(t *testing.T) {
		expectErr(t, c.post("/api/videos/history/progress", progress(500, 100)), 400, "history.position_out_of_range", "")
	})
	t.Run("validation en", func(t *testing.T) {
		r := c.post("/api/videos/history/progress", progress(-1, 0), "Accept-Language", "en-US")
		expectErr(t, r, 400, "common.invalid_params", "Playback position must be greater than or equal to 0; Duration must be greater than 0")
	})
	t.Run("open not video", func(t *testing.T) {
		expectErr(t, c.post("/api/videos/history/open", map[string]string{"path": subtitle}), 400, "media.not_video", "")
	})
	t.Run("open missing file", func(t *testing.T) {
		expectErr(t, c.post("/api/videos/history/open", map[string]string{"path": folder + "/nope.mp4"}), 404, "media.file_not_found", "")
	})
	t.Run("isolated per user", func(t *testing.T) {
		other := loggedIn(t)
		expectErr(t, other.get("/api/videos/history?path="+q(video)), 404, "history.not_found", "")
	})
}

func TestAgentChat(t *testing.T) {
	c := loggedIn(t)

	t.Run("unauthorized", func(t *testing.T) {
		guest := newClient(t, baseURL)
		expectErr(t, guest.get("/api/agent/chats"), 401, "auth.unauthorized", "")
	})

	var id string
	t.Run("create and list", func(t *testing.T) {
		r := c.post("/api/agent/chats", nil)
		expectStatus(t, r, 200)
		var created struct {
			ID string `json:"id"`
		}
		r.decode(t, &created)
		id = created.ID
		if id == "" {
			t.Fatal("empty id")
		}
		var list []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		r = c.get("/api/agent/chats")
		expectStatus(t, r, 200)
		r.decode(t, &list)
		if len(list) != 1 || list[0].ID != id || list[0].Title != "" {
			t.Fatalf("list = %+v", list)
		}
	})
	t.Run("empty messages", func(t *testing.T) {
		r := c.get("/api/agent/chats/" + id)
		expectStatus(t, r, 200)
		var msgs []map[string]string
		r.decode(t, &msgs)
		if len(msgs) != 0 {
			t.Fatalf("messages = %+v", msgs)
		}
	})
	t.Run("validation", func(t *testing.T) {
		r := c.post("/api/agent/chats/"+id+"/messages", map[string]string{})
		expectErr(t, r, 400, "common.invalid_params", "内容为必填字段")
		r = c.post("/api/agent/chats/"+id+"/messages", map[string]string{"content": "  "})
		expectErr(t, r, 400, "common.invalid_params", "请求参数不合法")
	})
	t.Run("missing", func(t *testing.T) {
		expectErr(t, c.get("/api/agent/chats/not-a-uuid"), 404, "chat.not_found", "")
	})
	t.Run("isolated", func(t *testing.T) {
		other := loggedIn(t)
		expectErr(t, other.get("/api/agent/chats/"+id), 404, "chat.not_found", "")
		expectErr(t, other.do(http.MethodDelete, "/api/agent/chats/"+id, nil), 404, "chat.not_found", "")
	})
	t.Run("delete", func(t *testing.T) {
		expectStatus(t, c.do(http.MethodDelete, "/api/agent/chats/"+id, nil), http.StatusNoContent)
		expectErr(t, c.get("/api/agent/chats/"+id), 404, "chat.not_found", "")
		var list []struct {
			ID string `json:"id"`
		}
		r := c.get("/api/agent/chats")
		expectStatus(t, r, 200)
		r.decode(t, &list)
		if len(list) != 0 {
			t.Fatalf("list = %+v", list)
		}
	})
	t.Run("stream", func(t *testing.T) {
		if os.Getenv("E2E_CHAT") != "1" {
			t.Skip("会调用真实 LLM，设置 E2E_CHAT=1 开启")
		}
		r := c.post("/api/agent/chats", nil)
		expectStatus(t, r, 200)
		var created struct {
			ID string `json:"id"`
		}
		r.decode(t, &created)
		r = c.post("/api/agent/chats/"+created.ID+"/messages", map[string]string{"content": "用一句话推荐一部电影"})
		expectStatus(t, r, 200)
		if !strings.Contains(string(r.body), "data: ") {
			t.Errorf("chat = %s", r.body)
		}
	})
}

func TestRouting(t *testing.T) {
	c := newClient(t, baseURL)
	t.Run("route not found", func(t *testing.T) {
		expectErr(t, c.get("/api/nope"), 404, "common.route_not_found", "接口不存在")
	})
	t.Run("method not allowed", func(t *testing.T) {
		expectErr(t, c.do(http.MethodDelete, "/api/auth/login", nil, "Accept-Language", "en-US"), 405, "common.method_not_allowed", "")
	})
}

// TestWebProxy 经 web 的 nginx 访问，确认反向代理与 cookie 链路可用。
func TestWebProxy(t *testing.T) {
	if webURL == "" {
		t.Skip("未设置 E2E_WEB_URL")
	}
	c := newClient(t, webURL)
	expectStatus(t, c.get("/"), 200)
	expectStatus(t, c.post("/api/auth/register", map[string]string{"username": newUsername(), "password": password}), 200)
	expectStatus(t, c.get("/api/auth/me"), 200)
	expectStatus(t, c.get("/api/videos/stream?path="+q(video), "Range", "bytes=0-9"), 206)
}

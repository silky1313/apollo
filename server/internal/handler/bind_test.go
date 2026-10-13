package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/http/i18n"
	"github.com/silky/apollo/server/internal/http/respond"
	"github.com/silky/apollo/server/internal/validate"
)

func TestMain(m *testing.M) {
	if err := validate.Setup(); err != nil {
		panic(err)
	}
	m.Run()
}

func TestRequestValidation(t *testing.T) {
	zh := i18n.New("zh-CN")
	en := i18n.New("en-US")
	cases := []struct {
		name   string
		req    any
		wantZH string
		wantEN string
	}{
		{"register ok", &registerRequest{"alice_01", "12345678"}, "", ""},
		{"register 32 chars", &registerRequest{strings.Repeat("a", 32), "12345678"}, "", ""},
		{"register cjk password", &registerRequest{"ab", "密码密码密码密码"}, "", ""},
		{"username too short", &registerRequest{"a", "12345678"}, "用户名长度必须至少为2个字符", "Username must be at least 2 characters"},
		{"username too long", &registerRequest{strings.Repeat("a", 33), "12345678"}, "用户名长度不能超过32个字符", "Username must be at most 32 characters"},
		{"username charset", &registerRequest{"中文名", "12345678"}, "用户名只能包含字母、数字或下划线", "Username may only contain letters, digits and underscores"},
		{"username space", &registerRequest{"has space", "12345678"}, "用户名只能包含字母、数字或下划线", "Username may only contain letters, digits and underscores"},
		{"password too short", &registerRequest{"alice", "1234567"}, "密码长度必须至少为8个字符", "Password must be at least 8 characters"},
		{"password 128 cjk chars", &registerRequest{"alice", strings.Repeat("密", 128)}, "", ""},
		{"password too long", &registerRequest{"alice", strings.Repeat("a", 129)}, "密码长度不能超过128个字符", "Password must be at most 128 characters"},
		{"register empty", &registerRequest{}, "用户名为必填字段；密码为必填字段", "Username is required; Password is required"},

		{"login empty", &loginRequest{}, "用户名为必填字段；密码为必填字段", "Username is required; Password is required"},
		{"login lenient", &loginRequest{"a", "1"}, "", ""},

		{"progress ok", &progressRequest{Path: "电影/a.mp4", PositionSec: 0, DurationSec: 100}, "", ""},
		{"progress no path", &progressRequest{DurationSec: 100}, "路径为必填字段", "Path is required"},
		{"progress path 512 cjk chars", &progressRequest{Path: strings.Repeat("片", 512), DurationSec: 1}, "", ""},
		{"progress path too long", &progressRequest{Path: strings.Repeat("a", 513), DurationSec: 1}, "路径长度不能超过512个字符", "Path must be at most 512 characters"},
		{"progress zero duration", &progressRequest{Path: "a.mp4"}, "总时长必须大于0", "Duration must be greater than 0"},
		{"progress negative position", &progressRequest{Path: "a.mp4", PositionSec: -1, DurationSec: 1}, "播放位置必须大于或等于0", "Playback position must be greater than or equal to 0"},

		{"chat ok", &chatRequest{[]agent.Message{{Role: "user", Content: "hi"}, {Role: "assistant", Content: "yo"}}}, "", ""},
		{"chat empty", &chatRequest{[]agent.Message{}}, "消息列表必须至少包含1项", "Messages must contain at least 1 items"},
		{"chat system role", &chatRequest{[]agent.Message{{Role: "system", Content: "x"}}}, "角色必须是 user, assistant 之一", "Role must be one of user, assistant"},
		{"chat empty content", &chatRequest{[]agent.Message{{Role: "user"}}}, "内容为必填字段", "Content is required"},
	}
	for _, c := range cases {
		err := binding.Validator.ValidateStruct(c.req)
		if c.wantZH == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", c.name, err)
			}
			continue
		}
		var verrs validator.ValidationErrors
		if !errorsAs(err, &verrs) {
			t.Errorf("%s: want ValidationErrors, got %v", c.name, err)
			continue
		}
		if got := validate.Message(verrs, zh); got != c.wantZH {
			t.Errorf("%s zh: got %q, want %q", c.name, got, c.wantZH)
		}
		if got := validate.Message(verrs, en); got != c.wantEN {
			t.Errorf("%s en: got %q, want %q", c.name, got, c.wantEN)
		}
	}
}

func TestBindErrorResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(respond.I18n(), respond.Errors())
	r.POST("/register", func(c *gin.Context) {
		var req registerRequest
		if bindJSON(c, &req) {
			c.Status(http.StatusNoContent)
		}
	})
	r.GET("/progress", func(c *gin.Context) {
		var req progressRequest
		if bindQuery(c, &req) {
			c.Status(http.StatusNoContent)
		}
	})

	cases := []struct {
		name, method, target, body string
		wantStatus                 int
		wantCode                   string
	}{
		{"bad json", http.MethodPost, "/register", "{bad", 400, "common.invalid_body"},
		{"wrong type", http.MethodPost, "/register", `{"username":1}`, 400, "common.invalid_body"},
		{"validation", http.MethodPost, "/register", `{"username":"a","password":"12345678"}`, 400, "common.invalid_params"},
		{"bad query number", http.MethodGet, "/progress?path=a&durationSec=x", "", 400, "common.invalid_params"},
		{"ok", http.MethodPost, "/register", `{"username":"alice","password":"12345678"}`, 204, ""},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(c.method, c.target, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != c.wantStatus || !strings.Contains(w.Body.String(), c.wantCode) {
			t.Errorf("%s: got %d %s, want %d %s", c.name, w.Code, w.Body.String(), c.wantStatus, c.wantCode)
		}
	}
}

func errorsAs(err error, target *validator.ValidationErrors) bool {
	if err == nil {
		return false
	}
	v, ok := err.(validator.ValidationErrors)
	if !ok {
		return false
	}
	*target = v
	return true
}

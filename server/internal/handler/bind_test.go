package handler

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/validate"
)

func TestMain(m *testing.M) {
	if err := validate.Setup(); err != nil {
		panic(err)
	}
	m.Run()
}

func TestRequestValidation(t *testing.T) {
	cases := []struct {
		name    string
		req     any
		wantMsg string
	}{
		{"register ok", &registerRequest{"alice_01", "12345678"}, ""},
		{"register 32 chars", &registerRequest{strings.Repeat("a", 32), "12345678"}, ""},
		{"register cjk password", &registerRequest{"ab", "密码密码密码密码"}, ""},
		{"username too short", &registerRequest{"a", "12345678"}, "用户名长度必须至少为2个字符"},
		{"username too long", &registerRequest{strings.Repeat("a", 33), "12345678"}, "用户名长度不能超过32个字符"},
		{"username charset", &registerRequest{"中文名", "12345678"}, "用户名只能包含字母、数字或下划线"},
		{"username space", &registerRequest{"has space", "12345678"}, "用户名只能包含字母、数字或下划线"},
		{"password too short", &registerRequest{"alice", "1234567"}, "密码长度必须至少为8个字符"},
		{"password 128 cjk chars", &registerRequest{"alice", strings.Repeat("密", 128)}, ""},
		{"password too long", &registerRequest{"alice", strings.Repeat("a", 129)}, "密码长度不能超过128个字符"},
		{"register empty", &registerRequest{}, "用户名为必填字段；密码为必填字段"},

		{"login empty", &loginRequest{}, "用户名为必填字段；密码为必填字段"},
		{"login lenient", &loginRequest{"a", "1"}, ""},

		{"progress ok", &progressRequest{Path: "电影/a.mp4", PositionSec: 0, DurationSec: 100}, ""},
		{"progress no path", &progressRequest{DurationSec: 100}, "路径为必填字段"},
		{"progress path 512 cjk chars", &progressRequest{Path: strings.Repeat("片", 512), DurationSec: 1}, ""},
		{"progress path too long", &progressRequest{Path: strings.Repeat("a", 513), DurationSec: 1}, "路径长度不能超过512个字符"},
		{"progress zero duration", &progressRequest{Path: "a.mp4"}, "总时长必须大于0"},
		{"progress negative position", &progressRequest{Path: "a.mp4", PositionSec: -1, DurationSec: 1}, "播放位置必须大于或等于0"},

		{"chat ok", &chatRequest{[]agent.Message{{Role: "user", Content: "hi"}, {Role: "assistant", Content: "yo"}}}, ""},
		{"chat empty", &chatRequest{[]agent.Message{}}, "消息列表必须至少包含1项"},
		{"chat system role", &chatRequest{[]agent.Message{{Role: "system", Content: "x"}}}, "角色必须是[user assistant]中的一个"},
		{"chat empty content", &chatRequest{[]agent.Message{{Role: "user"}}}, "内容为必填字段"},
	}
	for _, c := range cases {
		err := binding.Validator.ValidateStruct(c.req)
		if c.wantMsg == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", c.name, validate.Message(err))
			}
			continue
		}
		if got := validate.Message(err); got != c.wantMsg {
			t.Errorf("%s: got %q, want %q", c.name, got, c.wantMsg)
		}
	}
}

//go:build dev

package devtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"
)

type apiClient struct {
	t    *testing.T
	base string
	http *http.Client
}

type apiResponse struct {
	status int
	header http.Header
	body   []byte
}

func newAPIClient(t *testing.T, base string) *apiClient {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &apiClient{
		t:    t,
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Jar: jar, Timeout: 3 * time.Minute},
	}
}

func (c *apiClient) get(path string, headers ...string) apiResponse {
	return c.do(http.MethodGet, path, nil, headers...)
}

func (c *apiClient) post(path string, body any, headers ...string) apiResponse {
	return c.do(http.MethodPost, path, body, headers...)
}

func (c *apiClient) put(path string, body any, headers ...string) apiResponse {
	return c.do(http.MethodPut, path, body, headers...)
}

func (c *apiClient) delete(path string, headers ...string) apiResponse {
	return c.do(http.MethodDelete, path, nil, headers...)
}

func (c *apiClient) do(method, path string, body any, headers ...string) apiResponse {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if reader != nil {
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
	return apiResponse{status: resp.StatusCode, header: resp.Header, body: data}
}

func (r apiResponse) decode(t *testing.T, out any) {
	t.Helper()
	if err := json.Unmarshal(r.body, out); err != nil {
		t.Fatalf("decode status=%d body=%s: %v", r.status, r.body, err)
	}
}

func expectStatus(t *testing.T, response apiResponse, status int) {
	t.Helper()
	if response.status != status {
		t.Fatalf("status=%d body=%s, want %d", response.status, response.body, status)
	}
}

type testUser struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
}

func loginTestUser(t *testing.T, cfg testConfig) (*apiClient, testUser) {
	t.Helper()
	client := newAPIClient(t, cfg.baseURL)
	credentials := map[string]string{"username": cfg.username, "password": cfg.password}
	response := client.post("/api/auth/register", credentials)
	switch response.status {
	case http.StatusOK:
	case http.StatusConflict:
		expectStatus(t, client.post("/api/auth/login", credentials), http.StatusOK)
	default:
		t.Fatalf("register test user: status=%d body=%s", response.status, response.body)
	}

	response = client.get("/api/auth/me")
	expectStatus(t, response, http.StatusOK)
	var user testUser
	response.decode(t, &user)
	if user.ID == 0 || user.Username != cfg.username {
		t.Fatalf("unexpected user: %+v", user)
	}
	return client, user
}

func query(path string) string {
	return url.QueryEscape(path)
}

func waitReady(base string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		response, err := http.Get(strings.TrimRight(base, "/") + "/api/auth/me")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusUnauthorized {
				return nil
			}
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("dev server %s not ready after %s", base, timeout)
}

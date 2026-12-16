package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"go-homework04/config"
	"go-homework04/models"
	"go-homework04/utils"
)

type testServer struct {
	router *gin.Engine
	db     *gorm.DB
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	gin.SetMode(gin.TestMode)

	c := &config.Config{
		Server:   config.ServerConfig{Port: 8080, Mode: "test"},
		Database: config.DatabaseConfig{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "test.db")},
		JWT:      config.JWTConfig{Secret: "test-secret", ExpireHours: 1},
	}
	utils.SetTokenExpire(c.JWT.ExpireHours)

	conn, err := openDB(c)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	sqlDB, err := conn.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	r := gin.Default()
	setupRoutes(r, conn, []byte(c.JWT.Secret))
	return &testServer{router: r, db: conn}
}

// request 发送 JSON 请求；token 非空时带上 Authorization: Bearer <token>
func (s *testServer) request(t *testing.T, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	switch v := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}

	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec
}

type responseBody struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	Error   interface{}     `json:"error"`
}

func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var body responseBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response %q: %v", rec.Body.String(), err)
	}
	if body.Code != http.StatusOK {
		t.Fatalf("response code = %d, want 200, body = %s", body.Code, rec.Body.String())
	}
	var v T
	if len(body.Data) > 0 {
		if err := json.Unmarshal(body.Data, &v); err != nil {
			t.Fatalf("unmarshal response data %q: %v", string(body.Data), err)
		}
	}
	return v
}

func (s *testServer) register(t *testing.T, username string) models.User {
	t.Helper()
	rec := s.request(t, http.MethodPost, "/api/v1/users/register", map[string]string{
		"username": username,
		"password": "password123",
		"email":    username + "@example.com",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("register %s: status = %d, body = %s", username, rec.Code, rec.Body.String())
	}
	return decodeData[models.User](t, rec)
}

func (s *testServer) login(t *testing.T, username string) string {
	t.Helper()
	rec := s.request(t, http.MethodPost, "/api/v1/users/login", map[string]string{
		"username": username,
		"password": "password123",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s: status = %d, body = %s", username, rec.Code, rec.Body.String())
	}
	data := decodeData[map[string]string](t, rec)
	if data["token"] == "" {
		t.Fatalf("login %s: empty token", username)
	}
	return data["token"]
}

func (s *testServer) createPost(t *testing.T, token, title, content string) models.Post {
	t.Helper()
	rec := s.request(t, http.MethodPost, "/api/v1/posts", map[string]string{
		"title":   title,
		"content": content,
	}, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create post: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	return decodeData[models.Post](t, rec)
}

func TestLoadConfig(t *testing.T) {
	cfg, err := config.LoadConfig()
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("server.port = %d, want 8080", cfg.Server.Port)
	}
	if cfg.Database.Driver != "sqlite" {
		t.Errorf("database.driver = %q, want sqlite", cfg.Database.Driver)
	}
	if cfg.JWT.Secret == "" || cfg.JWT.ExpireHours != 24 {
		t.Errorf("unexpected jwt config: %+v", cfg.JWT)
	}
}

func TestRegisterAndLogin(t *testing.T) {
	s := newTestServer(t)

	// 参数校验
	for name, body := range map[string]any{
		"empty body":     map[string]string{},
		"short username": map[string]string{"username": "ab", "password": "password123", "email": "ab@example.com"},
		"short password": map[string]string{"username": "bobby", "password": "123", "email": "bobby@example.com"},
		"invalid email":  map[string]string{"username": "bobby", "password": "password123", "email": "bad"},
		"malformed json": `{`,
	} {
		t.Run(name, func(t *testing.T) {
			rec := s.request(t, http.MethodPost, "/api/v1/users/register", body, "")
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400, body = %s", rec.Code, rec.Body.String())
			}
		})
	}

	// 注册成功：返回用户信息且不暴露密码
	rec := s.request(t, http.MethodPost, "/api/v1/users/register", map[string]string{
		"username": "alice", "password": "password123", "email": "alice@example.com",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("register status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Errorf("response must not contain password: %s", rec.Body.String())
	}
	alice := decodeData[models.User](t, rec)
	if alice.ID == 0 || alice.Username != "alice" {
		t.Errorf("unexpected user: %+v", alice)
	}

	// 数据库中密码必须为 bcrypt 哈希
	var stored models.User
	if err := s.db.First(&stored, alice.ID).Error; err != nil {
		t.Fatalf("query user: %v", err)
	}
	if stored.Password == "password123" {
		t.Fatal("password stored in plaintext")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(stored.Password), []byte("password123")); err != nil {
		t.Errorf("password is not a valid bcrypt hash: %v", err)
	}

	// 用户名或邮箱重复
	rec = s.request(t, http.MethodPost, "/api/v1/users/register", map[string]string{
		"username": "alice", "password": "password123", "email": "other@example.com",
	}, "")
	if rec.Code != http.StatusConflict {
		t.Errorf("duplicate username status = %d, want 409", rec.Code)
	}
	rec = s.request(t, http.MethodPost, "/api/v1/users/register", map[string]string{
		"username": "alice2", "password": "password123", "email": "alice@example.com",
	}, "")
	if rec.Code != http.StatusConflict {
		t.Errorf("duplicate email status = %d, want 409", rec.Code)
	}

	// 登录成功
	rec = s.request(t, http.MethodPost, "/api/v1/users/login", map[string]string{
		"username": "alice", "password": "password123",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if decodeData[map[string]string](t, rec)["token"] == "" {
		t.Error("expected non-empty token")
	}

	// 登录失败
	for name, body := range map[string]any{
		"wrong password": map[string]string{"username": "alice", "password": "wrong-password"},
		"unknown user":   map[string]string{"username": "nobody", "password": "password123"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := s.request(t, http.MethodPost, "/api/v1/users/login", body, "")
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401, body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPostFlow(t *testing.T) {
	s := newTestServer(t)
	alice := s.register(t, "alice")
	aliceToken := s.login(t, "alice")
	bob := s.register(t, "bob")
	bobToken := s.login(t, "bob")
	_ = alice
	_ = bob

	// 未登录 / 非法 token 不能创建文章
	if rec := s.request(t, http.MethodPost, "/api/v1/posts", map[string]string{"title": "t", "content": "c"}, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("create without token status = %d, want 401", rec.Code)
	}
	if rec := s.request(t, http.MethodPost, "/api/v1/posts", map[string]string{"title": "t", "content": "c"}, "bad-token"); rec.Code != http.StatusUnauthorized {
		t.Errorf("create with invalid token status = %d, want 401", rec.Code)
	}

	// 参数校验
	for name, body := range map[string]any{
		"missing title":   map[string]string{"content": "c"},
		"missing content": map[string]string{"title": "t"},
		"malformed json":  `{`,
	} {
		t.Run(name, func(t *testing.T) {
			if rec := s.request(t, http.MethodPost, "/api/v1/posts", body, aliceToken); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
		})
	}

	// 创建文章
	post := s.createPost(t, aliceToken, "Hello", "First post")
	if post.ID == 0 || post.UserID != alice.ID || post.Title != "Hello" || post.User.Username != "alice" {
		t.Fatalf("unexpected created post: %+v", post)
	}

	// 文章列表与详情
	rec := s.request(t, http.MethodGet, "/api/v1/posts", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	posts := decodeData[[]models.Post](t, rec)
	if len(posts) != 1 || posts[0].ID != post.ID || posts[0].User.Username != "alice" {
		t.Errorf("unexpected post list: %+v", posts)
	}

	postURL := "/api/v1/posts/" + itoa(post.ID)
	rec = s.request(t, http.MethodGet, postURL, nil, "")
	if rec.Code != http.StatusOK || decodeData[models.Post](t, rec).Title != "Hello" {
		t.Errorf("get post failed: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec := s.request(t, http.MethodGet, "/api/v1/posts/99999", nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("get missing post status = %d, want 404", rec.Code)
	}
	if rec := s.request(t, http.MethodGet, "/api/v1/posts/abc", nil, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("get invalid id status = %d, want 400", rec.Code)
	}

	// 非作者不能更新或删除
	rec = s.request(t, http.MethodPut, postURL, map[string]string{"title": "Hack", "content": "try"}, bobToken)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"error":"you can only update your own posts"`) {
		t.Errorf("non-owner update: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = s.request(t, http.MethodDelete, postURL, nil, bobToken)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"error":"you can only delete your own posts"`) {
		t.Errorf("non-owner delete: status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 更新校验
	if rec := s.request(t, http.MethodPut, postURL, map[string]string{}, aliceToken); rec.Code != http.StatusBadRequest {
		t.Errorf("update invalid body status = %d, want 400", rec.Code)
	}
	if rec := s.request(t, http.MethodPut, "/api/v1/posts/99999", map[string]string{"title": "t", "content": "c"}, aliceToken); rec.Code != http.StatusNotFound {
		t.Errorf("update missing post status = %d, want 404", rec.Code)
	}

	// 作者更新成功
	rec = s.request(t, http.MethodPut, postURL, map[string]string{"title": "Updated", "content": "new content"}, aliceToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", rec.Code, rec.Body.String())
	}
	updated := decodeData[models.Post](t, rec)
	if updated.Title != "Updated" || updated.Content != "new content" {
		t.Errorf("unexpected updated post: %+v", updated)
	}
	rec = s.request(t, http.MethodGet, postURL, nil, "")
	if decodeData[models.Post](t, rec).Title != "Updated" {
		t.Error("update was not persisted")
	}

	// 作者删除成功，再次查询 404
	rec = s.request(t, http.MethodDelete, postURL, nil, aliceToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec := s.request(t, http.MethodGet, postURL, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("get deleted post status = %d, want 404", rec.Code)
	}
	if rec := s.request(t, http.MethodDelete, postURL, nil, aliceToken); rec.Code != http.StatusNotFound {
		t.Errorf("delete deleted post status = %d, want 404", rec.Code)
	}
}

func TestCommentFlow(t *testing.T) {
	s := newTestServer(t)
	alice := s.register(t, "alice")
	aliceToken := s.login(t, "alice")
	bob := s.register(t, "bob")
	bobToken := s.login(t, "bob")
	post := s.createPost(t, aliceToken, "Post", "content")

	commentsURL := "/api/v1/posts/" + itoa(post.ID) + "/comments"

	// 未登录不能评论
	if rec := s.request(t, http.MethodPost, commentsURL, map[string]string{"content": "hi"}, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("comment without token status = %d, want 401", rec.Code)
	}
	// 文章不存在
	if rec := s.request(t, http.MethodPost, "/api/v1/posts/99999/comments", map[string]string{"content": "hi"}, bobToken); rec.Code != http.StatusNotFound {
		t.Errorf("comment on missing post status = %d, want 404", rec.Code)
	}
	if rec := s.request(t, http.MethodPost, "/api/v1/posts/abc/comments", map[string]string{"content": "hi"}, bobToken); rec.Code != http.StatusBadRequest {
		t.Errorf("comment invalid post id status = %d, want 400", rec.Code)
	}
	// 参数校验
	if rec := s.request(t, http.MethodPost, commentsURL, map[string]string{}, bobToken); rec.Code != http.StatusBadRequest {
		t.Errorf("empty comment status = %d, want 400", rec.Code)
	}

	// 发表评论
	rec := s.request(t, http.MethodPost, commentsURL, map[string]string{"content": "Nice post!"}, bobToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("create comment status = %d, body = %s", rec.Code, rec.Body.String())
	}
	first := decodeData[models.Comment](t, rec)
	if first.ID == 0 || first.Content != "Nice post!" || first.UserID != bob.ID || first.PostID != post.ID || first.User.Username != "bob" {
		t.Errorf("unexpected comment: %+v", first)
	}

	rec = s.request(t, http.MethodPost, commentsURL, map[string]string{"content": "Thanks!"}, aliceToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("second comment status = %d, body = %s", rec.Code, rec.Body.String())
	}
	second := decodeData[models.Comment](t, rec)
	if second.UserID != alice.ID {
		t.Errorf("unexpected second comment: %+v", second)
	}

	// 评论列表按 id 正序
	rec = s.request(t, http.MethodGet, commentsURL, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list comments status = %d", rec.Code)
	}
	comments := decodeData[[]models.Comment](t, rec)
	if len(comments) != 2 || comments[0].ID != first.ID || comments[1].ID != second.ID || comments[0].User.Username != "bob" {
		t.Errorf("unexpected comments: %+v", comments)
	}

	// 没有评论的文章返回空数组
	emptyPost := s.createPost(t, aliceToken, "Empty", "no comments")
	rec = s.request(t, http.MethodGet, "/api/v1/posts/"+itoa(emptyPost.ID)+"/comments", nil, "")
	emptyComments := decodeData[[]models.Comment](t, rec)
	if rec.Code != http.StatusOK || emptyComments == nil || len(emptyComments) != 0 {
		t.Errorf("empty comments: status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// 不存在的文章查评论
	if rec := s.request(t, http.MethodGet, "/api/v1/posts/99999/comments", nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("list missing post comments status = %d, want 404", rec.Code)
	}
	if rec := s.request(t, http.MethodGet, "/api/v1/posts/abc/comments", nil, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid post id status = %d, want 400", rec.Code)
	}

	// 删除文章时同步删除评论
	if rec := s.request(t, http.MethodDelete, "/api/v1/posts/"+itoa(post.ID), nil, aliceToken); rec.Code != http.StatusOK {
		t.Fatalf("delete post status = %d", rec.Code)
	}
	var count int64
	if err := s.db.Model(&models.Comment{}).Where("post_id = ?", post.ID).Count(&count).Error; err != nil {
		t.Fatalf("count comments: %v", err)
	}
	if count != 0 {
		t.Errorf("comments remaining = %d, want 0", count)
	}
	if rec := s.request(t, http.MethodPost, commentsURL, map[string]string{"content": "late"}, bobToken); rec.Code != http.StatusNotFound {
		t.Errorf("comment on deleted post status = %d, want 404", rec.Code)
	}
}

func itoa(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}

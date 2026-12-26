package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/syarifmhidayatullah/portfolio/config"
	"github.com/syarifmhidayatullah/portfolio/internal/model"
	"github.com/syarifmhidayatullah/portfolio/internal/repository"
)

// In-memory repositories: only the methods the tests reach are implemented,
// the embedded nil interface would panic on anything else.
type fakeUsers struct {
	repository.UserRepository
	user model.User
}

func (f fakeUsers) FindByEmail(email string) (*model.User, error) {
	if email == f.user.Email {
		return &f.user, nil
	}
	return nil, errors.New("not found")
}

type fakePosts struct {
	repository.PostRepository
	posts []model.Post
	err   error
}

func (f fakePosts) FindAll(bool) ([]model.Post, error) { return f.posts, f.err }
func (f fakePosts) Recent(int) ([]model.Post, error)   { return f.posts, f.err }
func (f fakePosts) FindBySlug(slug string) (*model.Post, error) {
	for _, p := range f.posts {
		if p.Slug == slug {
			return &p, nil
		}
	}
	return nil, errors.New("not found")
}

type fakeProjects struct {
	repository.ProjectRepository
	projects []model.Project
}

func (f fakeProjects) FindAll() ([]model.Project, error)      { return f.projects, nil }
func (f fakeProjects) FindFeatured() ([]model.Project, error) { return f.projects, nil }

type fakeMessages struct {
	repository.MessageRepository
	saved *[]model.ContactMessage
}

func (f fakeMessages) Create(m *model.ContactMessage) error {
	*f.saved = append(*f.saved, *m)
	return nil
}

type fakeProfile struct {
	repository.SiteProfileRepository
}

func (fakeProfile) GetOrCreate() (*model.SiteProfile, error) {
	return &model.SiteProfile{Bio1: "Bio", StatsYears: 11, StatsProjects: 3}, nil
}

type fakeExperiences struct {
	repository.ExperienceRepository
	items []model.Experience
}

func (f fakeExperiences) FindAll() ([]model.Experience, error) { return f.items, nil }

func testRepos(saved *[]model.ContactMessage) repos {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse"), bcrypt.MinCost)
	at := time.Date(2026, 4, 27, 0, 0, 0, 0, time.UTC)
	return repos{
		user: fakeUsers{user: model.User{ID: uuid.New(), Email: "admin@example.test", PasswordHash: string(hash)}},
		post: fakePosts{posts: []model.Post{{Title: "HTTP vs gRPC", Slug: "http-vs-grpc", Excerpt: "Excerpt", Content: "## One\n\nText\n\n## Two\n\n`code`", CoverImage: "/static/uploads/cover.jpg", Tags: []string{"go"}, PublishedAt: &at}}},
		project: fakeProjects{projects: []model.Project{
			{Title: "Finansia", Description: "Tracks monthly bills.\n\n• Recurring bills\n• Reports", TechStack: []string{"Go", "PostgreSQL"}, LiveURL: "https://example.test", Featured: true, CreatedAt: at},
			{Title: "Wayt", Description: "Restaurant reservations.", TechStack: []string{"Go", "Postgres"}, GithubURL: "https://example.test/src", CreatedAt: at},
		}},
		message:    fakeMessages{saved: saved},
		profile:    fakeProfile{},
		experience: fakeExperiences{items: []model.Experience{{Role: "Backend Engineer", Company: "Example", PeriodStart: "2019", PeriodEnd: "2021", Description: "Lead. • One • Two", TechStack: []string{"Grpc"}}}},
	}
}

func newTestRouter(t *testing.T, r repos) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	return newRouter(&config.Config{AppURL: "https://site.test", SessionSecret: "test-only-secret"}, r)
}

func TestMain(m *testing.M) {
	// Templates and static files are loaded relative to the repo root.
	if err := os.Chdir("../.."); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func do(r http.Handler, method, path string, form url.Values, ip string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if ip != "" {
		req.Header.Set("X-Real-IP", ip)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestPublicPages(t *testing.T) {
	r := newTestRouter(t, testRepos(&[]model.ContactMessage{}))
	for path, want := range map[string][]string{
		"/": {"<title>Syarif Hidayatullah — Backend Engineer &amp; Product Builder</title>",
			`property="og:image" content="https://site.test/static/img/og.png"`, `rel="canonical" href="https://site.test/"`, "<li>gRPC</li>"},
		"/projects":          {`rel="canonical" href="https://site.test/projects"`, "Tracks monthly bills.</p>", "• Recurring bills", "Featured"},
		"/blog":              {"HTTP vs gRPC", `rel="canonical" href="https://site.test/blog"`},
		"/blog/http-vs-grpc": {`property="og:image" content="https://site.test/static/uploads/cover.jpg"`},
	} {
		w := do(r, "GET", path, nil, "")
		if w.Code != 200 {
			t.Fatalf("GET %s = %d", path, w.Code)
		}
		body := w.Body.String()
		for _, s := range want {
			if !strings.Contains(body, s) {
				t.Errorf("GET %s: missing %q", path, s)
			}
		}
		if strings.Contains(body, "ZgotmplZ") {
			t.Errorf("GET %s: template sanitizer rejected a value", path)
		}
		if !strings.Contains(body, "</html>") {
			t.Errorf("GET %s: page was cut off by a template error", path)
		}
		if w := do(r, "HEAD", path, nil, ""); w.Code != 200 {
			t.Errorf("HEAD %s = %d", path, w.Code)
		}
	}
	if body := do(r, "GET", "/projects", nil, "").Body.String(); strings.Contains(body, `data-t="Postgres"`) || strings.Count(body, `data-t="PostgreSQL"`) != 1 {
		t.Error("Postgres and PostgreSQL should share one filter")
	}
}

func TestErrorPages(t *testing.T) {
	rp := testRepos(&[]model.ContactMessage{})
	r := newTestRouter(t, rp)
	for _, path := range []string{"/nope", "/blog/nope"} {
		if w := do(r, "GET", path, nil, ""); w.Code != 404 || !strings.Contains(w.Body.String(), "Page not found") {
			t.Errorf("GET %s = %d, want the styled 404", path, w.Code)
		}
	}
	rp.post = fakePosts{err: errors.New("db password leaked")}
	w := do(newTestRouter(t, rp), "GET", "/blog", nil, "")
	if w.Code != 500 || strings.Contains(w.Body.String(), "leaked") || strings.Contains(w.Body.String(), "404") {
		t.Errorf("500 page is wrong or exposes the cause: %d", w.Code)
	}
}

func TestContact(t *testing.T) {
	var saved []model.ContactMessage
	r := newTestRouter(t, testRepos(&saved))
	form := func(kv ...string) url.Values {
		v := url.Values{"name": {"Ana"}, "email": {"ana@example.test"}, "message": {"Hi"}}
		for i := 0; i < len(kv); i += 2 {
			v.Set(kv[i], kv[i+1])
		}
		return v
	}
	if w := do(r, "POST", "/contact", form("website", "spam"), "1.1.1.1"); w.Code != 200 || len(saved) != 0 {
		t.Errorf("honeypot: code %d, saved %d", w.Code, len(saved))
	}
	if w := do(r, "POST", "/contact", form("email", "not-an-email"), "1.1.1.1"); w.Code != 400 {
		t.Errorf("bad email = %d", w.Code)
	}
	if w := do(r, "POST", "/contact", form("message", strings.Repeat("a", 5001)), "1.1.1.1"); w.Code != 400 {
		t.Errorf("long message = %d", w.Code)
	}
	if w := do(r, "POST", "/contact", form("name", "Ana\r\nBcc: x@example.test"), "1.1.1.1"); w.Code != 200 || len(saved) != 1 || strings.ContainsAny(saved[0].Name, "\r\n") {
		t.Errorf("valid message not saved on one line: %d %+v", w.Code, saved)
	}
	do(r, "POST", "/contact", form(), "1.1.1.1")
	if w := do(r, "POST", "/contact", form(), "1.1.1.1"); w.Code != 429 {
		t.Errorf("6th message = %d, want 429", w.Code)
	}
	if w := do(r, "POST", "/contact", form(), "2.2.2.2"); w.Code != 200 {
		t.Errorf("another visitor = %d, want 200", w.Code)
	}
}

func TestLogin(t *testing.T) {
	r := newTestRouter(t, testRepos(&[]model.ContactMessage{}))
	good := url.Values{"email": {"admin@example.test"}, "password": {"correct-horse"}}
	w := do(r, "POST", "/admin/login", good, "1.1.1.1")
	if w.Code != 302 || w.Header().Get("Location") != "/admin" {
		t.Fatalf("login = %d %s", w.Code, w.Header().Get("Location"))
	}
	c := w.Header().Get("Set-Cookie")
	for _, attr := range []string{"HttpOnly", "Secure", "SameSite=Lax"} {
		if !strings.Contains(c, attr) {
			t.Errorf("session cookie lacks %s: %s", attr, c)
		}
	}
	bad := url.Values{"email": {"admin@example.test"}, "password": {"wrong"}}
	for i := 0; i < 10; i++ {
		if w := do(r, "POST", "/admin/login", bad, "2.2.2.2"); w.Code != 401 {
			t.Fatalf("attempt %d = %d", i+1, w.Code)
		}
	}
	if w := do(r, "POST", "/admin/login", good, "2.2.2.2"); w.Code != 429 {
		t.Errorf("11th attempt = %d, want 429", w.Code)
	}
}

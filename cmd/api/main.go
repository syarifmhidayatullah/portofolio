package main

import (
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/syarifmhidayatullah/portfolio/config"
	"github.com/syarifmhidayatullah/portfolio/internal/handler"
	adminHandler "github.com/syarifmhidayatullah/portfolio/internal/handler/admin"
	"github.com/syarifmhidayatullah/portfolio/internal/middleware"
	"github.com/syarifmhidayatullah/portfolio/internal/model"
	"github.com/syarifmhidayatullah/portfolio/internal/repository"
	"github.com/syarifmhidayatullah/portfolio/internal/service"
)

func main() {
	cfg := config.Load()

	// Database
	db, err := gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to get sql.DB: %v", err)
	}
	// database/sql defaults to unlimited open connections — cap it so idle
	// memory doesn't grow unbounded on low-traffic Railway deploys
	sqlDB.SetMaxOpenConns(5)
	sqlDB.SetMaxIdleConns(2)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	// Auto migrate
	if err := db.AutoMigrate(
		&model.User{},
		&model.Post{},
		&model.Project{},
		&model.ContactMessage{},
		&model.SiteProfile{},
		&model.Experience{},
	); err != nil {
		log.Fatalf("failed to migrate: %v", err)
	}

	// Seed admin user
	seedAdmin(db, cfg)

	r := newRouter(cfg, repos{
		user:       repository.NewUserRepository(db),
		post:       repository.NewPostRepository(db),
		project:    repository.NewProjectRepository(db),
		message:    repository.NewMessageRepository(db),
		profile:    repository.NewSiteProfileRepository(db),
		experience: repository.NewExperienceRepository(db),
	})

	log.Printf("Server starting on %s", cfg.Port)
	if err := r.Run(cfg.Port); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

type repos struct {
	user       repository.UserRepository
	post       repository.PostRepository
	project    repository.ProjectRepository
	message    repository.MessageRepository
	profile    repository.SiteProfileRepository
	experience repository.ExperienceRepository
}

// newRouter wires services, handlers and routes. It takes repositories rather
// than a DB so tests can run it with in-memory data.
func newRouter(cfg *config.Config, repo repos) *gin.Engine {
	// Services
	emailSvc := service.NewEmailService(cfg)
	postSvc := service.NewPostService(repo.post)
	projectSvc := service.NewProjectService(repo.project)
	messageSvc := service.NewMessageService(repo.message, emailSvc)
	profileSvc := service.NewSiteProfileService(repo.profile)
	experienceSvc := service.NewExperienceService(repo.experience)

	// Handlers
	homeH := handler.NewHomeHandler(postSvc, projectSvc, profileSvc, experienceSvc)
	seoH := handler.NewSEOHandler(postSvc, projectSvc, cfg.AppURL)
	blogH := handler.NewBlogHandler(postSvc)
	projectH := handler.NewProjectHandler(projectSvc)
	contactH := handler.NewContactHandler(messageSvc)

	adminAuthH := adminHandler.NewAuthHandler(repo.user, cfg)
	adminDashH := adminHandler.NewDashboardHandler(postSvc, projectSvc, messageSvc)
	adminPostH := adminHandler.NewPostHandler(postSvc)
	adminProjectH := adminHandler.NewProjectHandler(projectSvc)
	adminMessageH := adminHandler.NewMessageHandler(messageSvc)
	adminProfileH := adminHandler.NewProfileHandler(profileSvc, experienceSvc)

	// Router
	r := gin.Default()
	// Railway's edge sets X-Real-IP to the visitor's address. Don't use
	// X-Forwarded-For: its first entry may be chosen by the client, which
	// would let them dodge the rate limits below.
	r.RemoteIPHeaders = []string{"X-Real-IP"}

	// Templates
	r.SetHTMLTemplate(loadTemplates(cfg.AppURL))
	r.Static("/static", "./web/static")
	r.NoRoute(handler.NotFound)

	// Session
	store := cookie.NewStore([]byte(cfg.SessionSecret))
	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   7 * 24 * 60 * 60,
		HttpOnly: true,
		Secure:   strings.HasPrefix(cfg.AppURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	})
	r.Use(sessions.Sessions("portfolio_sess", store))

	// Public routes
	// (HEAD too: link checkers and uptime monitors use it)
	public := func(path string, h gin.HandlerFunc) {
		r.GET(path, h)
		r.HEAD(path, h)
	}
	public("/", homeH.Index)
	public("/blog", blogH.List)
	public("/blog/:slug", blogH.Detail)
	public("/projects", projectH.List)
	public("/robots.txt", seoH.Robots)
	public("/sitemap.xml", seoH.Sitemap)
	public("/feed.xml", seoH.RSS)
	r.StaticFile("/favicon.ico", "./web/static/img/favicon.ico")

	contactLimit := middleware.NewRateLimiter(5, 10*time.Minute)
	r.POST("/contact", contactLimit.Limit(func(c *gin.Context, status int) {
		c.JSON(status, gin.H{"error": "Too many messages. Please try again in a few minutes."})
	}), contactH.Submit)

	// Admin auth (public)
	r.GET("/admin/login", adminAuthH.LoginPage)
	loginLimit := middleware.NewRateLimiter(10, 15*time.Minute)
	r.POST("/admin/login", loginLimit.Limit(func(c *gin.Context, status int) {
		c.HTML(status, "admin_login.html", gin.H{
			"title": "Admin Login",
			"error": "Too many attempts. Please try again in 15 minutes.",
		})
	}), adminAuthH.LoginSubmit)
	r.POST("/admin/logout", adminAuthH.Logout)

	// Admin protected routes
	adm := r.Group("/admin", middleware.AuthRequired())
	adm.GET("", adminDashH.Index)

	adm.GET("/posts", adminPostH.List)
	adm.GET("/posts/new", adminPostH.New)
	adm.POST("/posts", adminPostH.Create)
	adm.GET("/posts/:id/edit", adminPostH.Edit)
	adm.POST("/posts/:id", adminPostH.Update)
	adm.POST("/posts/:id/delete", adminPostH.Delete)
	adm.POST("/posts/:id/toggle-publish", adminPostH.TogglePublish)

	adm.GET("/projects", adminProjectH.List)
	adm.GET("/projects/new", adminProjectH.New)
	adm.POST("/projects", adminProjectH.Create)
	adm.GET("/projects/:id/edit", adminProjectH.Edit)
	adm.POST("/projects/:id", adminProjectH.Update)
	adm.POST("/projects/:id/delete", adminProjectH.Delete)

	adm.GET("/messages", adminMessageH.List)
	adm.POST("/messages/:id/read", adminMessageH.MarkRead)
	adm.POST("/messages/:id/delete", adminMessageH.Delete)

	adm.GET("/profile", adminProfileH.Page)
	adm.POST("/profile", adminProfileH.SaveProfile)
	adm.POST("/profile/experience", adminProfileH.CreateExperience)
	adm.GET("/profile/experience/:id/edit", adminProfileH.EditExperiencePage)
	adm.POST("/profile/experience/:id", adminProfileH.UpdateExperience)
	adm.POST("/profile/experience/:id/delete", adminProfileH.DeleteExperience)

	return r
}

func loadTemplates(appURL string) *template.Template {
	appURL = strings.TrimRight(appURL, "/")
	funcMap := template.FuncMap{
		// absURL turns a site path into a full URL (social previews and
		// canonical links require one). Full URLs pass through unchanged.
		"absURL": func(s string) string {
			if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
				return s
			}
			return appURL + "/" + strings.TrimLeft(s, "/")
		},
		// leadLine is the first line of a description; restLines the remainder.
		"leadLine": func(s string) string {
			lead, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
			return strings.TrimSpace(lead)
		},
		"restLines": func(s string) string {
			_, rest, _ := strings.Cut(strings.TrimSpace(s), "\n")
			return strings.TrimSpace(rest)
		},
		"safeHTML": func(s string) template.HTML {
			return template.HTML(s)
		},
		"currentYear": func() int {
			return time.Now().Year()
		},
		"readingTime": func(content string) int {
			words := len(strings.Fields(content))
			mins := words / 200
			if mins < 1 {
				return 1
			}
			return mins
		},
		"joinStrings": func(ss []string, sep string) string {
			result := ""
			for i, s := range ss {
				if i > 0 {
					result += sep
				}
				result += s
			}
			return result
		},
		// bulletize turns a "• "-delimited description into a short lead
		// paragraph + a real <ul> list. Splitting the monolithic paragraph
		// improves readability and makes the block less "article-like" so
		// Chrome mobile is less likely to auto-trigger Reading Mode.
		"bulletize": func(s string) template.HTML {
			s = strings.TrimSpace(s)
			if s == "" {
				return ""
			}
			parts := strings.Split(s, "•")
			var b strings.Builder
			if lead := strings.TrimSpace(parts[0]); lead != "" {
				b.WriteString(`<p class="exp-lead">`)
				b.WriteString(template.HTMLEscapeString(lead))
				b.WriteString(`</p>`)
			}
			var items []string
			for _, p := range parts[1:] {
				if p = strings.TrimSpace(p); p != "" {
					items = append(items, p)
				}
			}
			if len(items) > 0 {
				b.WriteString(`<ul class="exp-points">`)
				for _, it := range items {
					b.WriteString(`<li>`)
					b.WriteString(template.HTMLEscapeString(it))
					b.WriteString(`</li>`)
				}
				b.WriteString(`</ul>`)
			}
			return template.HTML(b.String())
		},
	}

	tmpl := template.Must(
		template.New("").Funcs(funcMap).ParseGlob("web/templates/partials/*.html"),
	)
	template.Must(tmpl.ParseGlob("web/templates/*.html"))
	template.Must(tmpl.ParseGlob("web/templates/admin/*.html"))

	return tmpl
}

func seedAdmin(db *gorm.DB, cfg *config.Config) {
	userRepo := repository.NewUserRepository(db)
	if userRepo.Exists() {
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("failed to hash admin password: %v", err)
		return
	}

	user := &model.User{
		Email:        cfg.AdminEmail,
		PasswordHash: string(hash),
	}

	if err := userRepo.Create(user); err != nil {
		log.Printf("failed to seed admin: %v", err)
		return
	}

	log.Printf("Admin user created: %s", cfg.AdminEmail)
}

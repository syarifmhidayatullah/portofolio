package handler

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// NotFound renders the styled 404 page. Also used as the router's NoRoute.
func NotFound(c *gin.Context) {
	c.HTML(http.StatusNotFound, "error.html", gin.H{
		"code":    http.StatusNotFound,
		"message": "Page not found. It may have been moved, deleted, or never existed.",
	})
}

// serverError logs the real cause and shows visitors a generic 500 page.
func serverError(c *gin.Context, err error) {
	log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	c.HTML(http.StatusInternalServerError, "error.html", gin.H{
		"code":    http.StatusInternalServerError,
		"message": "Something went wrong on my side. Please try again in a moment.",
	})
}

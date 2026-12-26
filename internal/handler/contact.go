package handler

import (
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/syarifmhidayatullah/portfolio/internal/service"
)

type ContactHandler struct {
	messageSvc service.MessageService
}

func NewContactHandler(messageSvc service.MessageService) *ContactHandler {
	return &ContactHandler{messageSvc: messageSvc}
}

const (
	maxContactField   = 200
	maxContactMessage = 5000
)

// oneLine collapses whitespace, so a value can't inject extra email headers.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (h *ContactHandler) Submit(c *gin.Context) {
	// Honeypot: hidden from people, so only bots fill it in. Pretend success.
	if c.PostForm("website") != "" {
		c.JSON(http.StatusOK, gin.H{"message": "Your message has been sent! I'll get back to you soon."})
		return
	}

	name := oneLine(c.PostForm("name"))
	email := strings.TrimSpace(c.PostForm("email"))
	subject := oneLine(c.PostForm("subject"))
	message := strings.TrimSpace(c.PostForm("message"))

	if name == "" || email == "" || message == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Name, email, and message are required"})
		return
	}

	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Please enter a valid email address"})
		return
	}
	if utf8.RuneCountInString(name) > maxContactField ||
		utf8.RuneCountInString(email) > maxContactField ||
		utf8.RuneCountInString(subject) > maxContactField ||
		utf8.RuneCountInString(message) > maxContactMessage {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Your message is too long. Please shorten it."})
		return
	}

	err := h.messageSvc.Submit(service.ContactInput{
		Name:    name,
		Email:   email,
		Subject: subject,
		Message: message,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send message. Please try again."})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Your message has been sent! I'll get back to you soon."})
}

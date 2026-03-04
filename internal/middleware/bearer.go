package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"ribakov/internal/models"
)

func BearerAuth(expectedToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				models.ErrorResponse{Error: "missing Authorization header"})
			return
		}

		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				models.ErrorResponse{Error: "malformed Authorization header"})
			return
		}

		if parts[1] != expectedToken {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				models.ErrorResponse{Error: "invalid token"})
			return
		}

		c.Next()
	}
}

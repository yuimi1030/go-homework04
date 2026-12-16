package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"go-homework04/utils"
)

func AuthMiddleware(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			utils.Error(c, 401, "Authorization header required")
			c.Abort()
			return
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			utils.Error(c, 401, "Invalid authorization header format")
			c.Abort()
			return
		}
		tokenString := parts[1]

		claims, err := utils.ParseToken(tokenString, secret)
		if err != nil {
			utils.Error(c, 401, "Invalid token")
			c.Abort()
			return
		}

		c.Set("userID", claims.UserID)
		c.Set("username", claims.Username)
		c.Next()
	}
}

package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-homework04/services"
	"go-homework04/utils"
)

type registerRequest struct {
	Username string `json:"username" binding:"required,min=3,max=32"`
	Password string `json:"password" binding:"required,min=6,max=72"`
	Email    string `json:"email" binding:"required,email"`
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func Register(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req registerRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
			return
		}

		user, err := services.RegisterUser(db, req.Username, req.Password, req.Email)
		if err != nil {
			if errors.Is(err, services.ErrUserExists) {
				utils.Error(c, http.StatusConflict, "username or email already exists")
				return
			}
			utils.ServerError(c, err)
			return
		}
		utils.Success(c, user)
	}
}

func Login(db *gorm.DB, secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req loginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
			return
		}

		user, err := services.LoginUser(db, req.Username, req.Password)
		if err != nil {
			if errors.Is(err, services.ErrInvalidCredentials) {
				utils.Error(c, http.StatusUnauthorized, "invalid username or password")
				return
			}
			utils.ServerError(c, err)
			return
		}

		token, err := utils.GenerateToken(user.ID, user.Username, secret)
		if err != nil {
			utils.ServerError(c, err)
			return
		}
		utils.Success(c, gin.H{"token": token})
	}
}

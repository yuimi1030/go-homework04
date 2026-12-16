package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-homework04/services"
	"go-homework04/utils"
)

type commentRequest struct {
	Content string `json:"content" binding:"required"`
}

func CreateComment(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		postID, err := parseID(c)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, err.Error())
			return
		}

		var req commentRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
			return
		}
		comment, err := services.CreateComment(db, postID, currentUserID(c), req.Content)
		if err != nil {
			if errors.Is(err, services.ErrPostNotFound) {
				utils.Error(c, http.StatusNotFound, "post not found")
				return
			}
			utils.ServerError(c, err)
			return
		}
		utils.Success(c, comment)
	}
}

func ListComments(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		postID, err := parseID(c)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, err.Error())
			return
		}

		comments, err := services.ListComments(db, postID)
		if err != nil {
			if errors.Is(err, services.ErrPostNotFound) {
				utils.Error(c, http.StatusNotFound, "post not found")
				return
			}
			utils.ServerError(c, err)
			return
		}
		utils.Success(c, comments)
	}
}

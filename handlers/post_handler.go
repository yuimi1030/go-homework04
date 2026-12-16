package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-homework04/services"
	"go-homework04/utils"
)

type postRequest struct {
	Title   string `json:"title" binding:"required"`
	Content string `json:"content" binding:"required"`
}

func CreatePost(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req postRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
			return
		}
		post, err := services.CreatePost(db, currentUserID(c), req.Title, req.Content)
		if err != nil {
			utils.ServerError(c, err)
			return
		}
		utils.Success(c, post)
	}
}

func ListPosts(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		posts, err := services.ListPosts(db)
		if err != nil {
			utils.ServerError(c, err)
			return
		}
		utils.Success(c, posts)
	}
}

func GetPost(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := parseID(c)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, err.Error())
			return
		}

		post, err := services.GetPost(db, id)
		if err != nil {
			if errors.Is(err, services.ErrPostNotFound) {
				utils.Error(c, http.StatusNotFound, "post not found")
				return
			}
			utils.ServerError(c, err)
			return
		}
		utils.Success(c, post)
	}
}

func UpdatePost(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := parseID(c)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, err.Error())
			return
		}

		var req postRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			utils.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
			return
		}
		post, err := services.UpdatePost(db, id, currentUserID(c), req.Title, req.Content)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrPostNotFound):
				utils.Error(c, http.StatusNotFound, "post not found")
			case errors.Is(err, services.ErrForbidden):
				utils.Error(c, http.StatusForbidden, "you can only update your own posts")
			default:
				utils.ServerError(c, err)
			}
			return
		}
		utils.Success(c, post)
	}
}

func DeletePost(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := parseID(c)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, err.Error())
			return
		}

		err = services.DeletePost(db, id, currentUserID(c))
		if err != nil {
			switch {
			case errors.Is(err, services.ErrPostNotFound):
				utils.Error(c, http.StatusNotFound, "post not found")
			case errors.Is(err, services.ErrForbidden):
				utils.Error(c, http.StatusForbidden, "you can only delete your own posts")
			default:
				utils.ServerError(c, err)
			}
			return
		}
		utils.Success(c, gin.H{"message": "post deleted"})
	}
}

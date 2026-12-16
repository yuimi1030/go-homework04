package services

import (
	"errors"

	"gorm.io/gorm"

	"go-homework04/models"
)

func checkPostExists(db *gorm.DB, postID uint) error {
	var post models.Post
	if err := db.First(&post, postID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPostNotFound
		}
		return err
	}
	return nil
}

func CreateComment(db *gorm.DB, postID, userID uint, content string) (*models.Comment, error) {
	if err := checkPostExists(db, postID); err != nil {
		return nil, err
	}

	comment := models.Comment{
		Content: content,
		UserID:  userID,
		PostID:  postID,
	}
	if err := db.Create(&comment).Error; err != nil {
		return nil, err
	}
	if err := db.Preload("User").First(&comment, comment.ID).Error; err != nil {
		return nil, err
	}
	return &comment, nil
}

func ListComments(db *gorm.DB, postID uint) ([]models.Comment, error) {
	if err := checkPostExists(db, postID); err != nil {
		return nil, err
	}

	comments := make([]models.Comment, 0)
	if err := db.Preload("User").
		Where("post_id = ?", postID).
		Order("id ASC").
		Find(&comments).Error; err != nil {
		return nil, err
	}
	return comments, nil
}

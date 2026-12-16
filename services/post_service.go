package services

import (
	"errors"

	"gorm.io/gorm"

	"go-homework04/models"
)

var (
	ErrPostNotFound = errors.New("post not found")
	ErrForbidden    = errors.New("forbidden")
)

func CreatePost(db *gorm.DB, userID uint, title, content string) (*models.Post, error) {
	post := models.Post{
		Title:   title,
		Content: content,
		UserID:  userID,
	}
	if err := db.Create(&post).Error; err != nil {
		return nil, err
	}
	if err := db.Preload("User").First(&post, post.ID).Error; err != nil {
		return nil, err
	}
	return &post, nil
}

func ListPosts(db *gorm.DB) ([]models.Post, error) {
	posts := make([]models.Post, 0)
	if err := db.Preload("User").Order("id DESC").Find(&posts).Error; err != nil {
		return nil, err
	}
	return posts, nil
}

func GetPost(db *gorm.DB, id uint) (*models.Post, error) {
	var post models.Post
	if err := db.Preload("User").First(&post, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPostNotFound
		}
		return nil, err
	}
	return &post, nil
}

func UpdatePost(db *gorm.DB, id, userID uint, title, content string) (*models.Post, error) {
	var post models.Post
	if err := db.First(&post, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPostNotFound
		}
		return nil, err
	}
	if post.UserID != userID {
		return nil, ErrForbidden
	}

	post.Title = title
	post.Content = content
	if err := db.Save(&post).Error; err != nil {
		return nil, err
	}
	if err := db.Preload("User").First(&post, post.ID).Error; err != nil {
		return nil, err
	}
	return &post, nil
}

func DeletePost(db *gorm.DB, id, userID uint) error {
	var post models.Post
	if err := db.First(&post, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPostNotFound
		}
		return err
	}
	if post.UserID != userID {
		return ErrForbidden
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("post_id = ?", id).Delete(&models.Comment{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Post{}, id).Error
	})
}

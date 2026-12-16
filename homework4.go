package main

import (
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-homework04/config"
	"go-homework04/handlers"
	"go-homework04/middleware"
	"go-homework04/models"
	"go-homework04/utils"
)

func openDB(c *config.Config) (*gorm.DB, error) {
	if c.Database.Driver != "sqlite" {
		return nil, fmt.Errorf("不支持的数据库驱动: %s", c.Database.Driver)
	}

	conn, err := gorm.Open(sqlite.Open(c.Database.DSN), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	if sqlDB, err := conn.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	if err := conn.AutoMigrate(&models.User{}, &models.Post{}, &models.Comment{}); err != nil {
		return nil, fmt.Errorf("自动迁移失败: %w", err)
	}
	return conn, nil
}

func setupRoutes(r *gin.Engine, db *gorm.DB, jwtSecret []byte) {
	public := r.Group("/api/v1")
	{
		public.POST("/users/register", handlers.Register(db))
		public.POST("/users/login", handlers.Login(db, jwtSecret))
		public.GET("/posts", handlers.ListPosts(db))
		public.GET("/posts/:id", handlers.GetPost(db))
		public.GET("/posts/:id/comments", handlers.ListComments(db))
	}

	protected := r.Group("/api/v1")
	protected.Use(middleware.AuthMiddleware(jwtSecret))
	{
		protected.POST("/posts", handlers.CreatePost(db))
		protected.PUT("/posts/:id", handlers.UpdatePost(db))
		protected.DELETE("/posts/:id", handlers.DeletePost(db))
		protected.POST("/posts/:id/comments", handlers.CreateComment(db))
	}
}

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	gin.SetMode(cfg.Server.Mode)
	utils.SetTokenExpire(cfg.JWT.ExpireHours)

	db, err := openDB(cfg)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}

	r := gin.Default()
	setupRoutes(r, db, []byte(cfg.JWT.Secret))

	log.Printf("服务启动")
	if err := r.Run(fmt.Sprintf(":%d", cfg.Server.Port)); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}

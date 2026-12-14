package httpapi

import (
	"database/sql"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/config"
	"live-personal-tool/web/api/internal/database"
)

type Server struct {
	Config config.Config
	DB     *sql.DB
	mu     sync.RWMutex
	syncMu sync.Mutex
}

func New(cfg config.Config, db *sql.DB) (*gin.Engine, error) {
	if cfg.InstanceID == "" {
		err := db.QueryRow(`SELECT value FROM sync_state WHERE key='web_instance_id'`).Scan(&cfg.InstanceID)
		if err == sql.ErrNoRows {
			cfg.InstanceID, err = newID()
			if err == nil {
				_, err = db.Exec(`INSERT INTO sync_state(key,value,updated_at) VALUES('web_instance_id',?,?)`,
					cfg.InstanceID, database.Timestamp())
			}
		}
		if err != nil {
			return nil, err
		}
	}
	server := &Server{Config: cfg, DB: db}
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), cors(), server.dbReadLock())
	router.GET("/api/v1/health", func(c *gin.Context) {
		if err := server.DB.PingContext(c.Request.Context()); err != nil {
			writeError(c, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	api := router.Group("/api/v1")
	server.registerSharedRoutes(api)
	server.registerFitRoutes(api)
	server.registerVehicleRoutes(api)
	server.registerLoanRoutes(api)
	server.registerBackupRoutes(api)
	server.registerSyncRoutes(api)
	router.Static("/sdk", cfg.ExtJSSDKPath)
	clientDir := cfg.ClientDir
	if clientDir == "" {
		clientDir = "../client"
	}
	router.Static("/app", clientDir+"/app")
	router.Static("/resources", clientDir+"/resources")
	router.StaticFile("/app.js", clientDir+"/app.js")
	router.StaticFile("/app.json", clientDir+"/app.json")
	router.StaticFile("/", clientDir+"/index.html")
	return router, nil
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == "" || origin == "http://localhost:1841" || origin == "http://127.0.0.1:1841" {
			if origin != "" {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Client-ID")
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		}
		c.Next()
	}
}

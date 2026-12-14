package httpapi

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/database"
)

const maxBackupSize = 1 << 30

func (s *Server) dbReadLock() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodPost && c.Request.URL.Path == "/api/v1/restore" {
			c.Next()
			return
		}
		s.mu.RLock()
		defer s.mu.RUnlock()
		c.Next()
	}
}

func (s *Server) registerBackupRoutes(api *gin.RouterGroup) {
	api.GET("/backup", s.downloadBackup)
	api.POST("/restore", s.restoreBackup)
}

func (s *Server) downloadBackup(c *gin.Context) {
	if err := os.MkdirAll(s.Config.BackupDir, 0o750); err != nil {
		serverError(c, err)
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	snapshotPath := filepath.Join(s.Config.BackupDir, ".snapshot-"+id+".sqlite")
	archivePath := filepath.Join(s.Config.BackupDir, "live-personal-tool-"+time.Now().UTC().Format("20060102T150405Z")+".zip")
	defer os.Remove(snapshotPath)
	defer os.Remove(archivePath)
	if _, err := s.DB.ExecContext(c, `VACUUM INTO ?`, snapshotPath); err != nil {
		serverError(c, fmt.Errorf("create consistent SQLite snapshot: %w", err))
		return
	}
	snapshotDB, err := database.Open(snapshotPath, s.Config.Bootstrap)
	if err != nil {
		serverError(c, fmt.Errorf("prepare backup snapshot: %w", err))
		return
	}
	_, scrubErr := snapshotDB.ExecContext(c, `DELETE FROM sync_state WHERE key LIKE 'google_%' OR key LIKE 'drive_%' OR key='last_synced_at'`)
	closeErr := snapshotDB.Close()
	if scrubErr != nil {
		serverError(c, fmt.Errorf("remove Google credentials from backup: %w", scrubErr))
		return
	}
	if closeErr != nil {
		serverError(c, fmt.Errorf("finalize backup snapshot: %w", closeErr))
		return
	}
	snapshot, err := os.Open(snapshotPath)
	if err != nil {
		serverError(c, err)
		return
	}
	defer snapshot.Close()
	out, err := os.Create(archivePath)
	if err != nil {
		serverError(c, err)
		return
	}
	zipWriter := zip.NewWriter(out)
	manifest, _ := json.Marshal(gin.H{"formatVersion": 1, "createdAt": database.Timestamp()})
	manifestFile, err := zipWriter.Create("manifest.json")
	if err == nil {
		_, err = manifestFile.Write(manifest)
	}
	if err == nil {
		var target io.Writer
		target, err = zipWriter.Create("database.sqlite")
		if err == nil {
			_, err = io.Copy(target, snapshot)
		}
	}
	if err == nil {
		err = zipDirectory(zipWriter, s.Config.MediaDir, "media")
	}
	closeZipErr := zipWriter.Close()
	closeFileErr := out.Close()
	if err != nil {
		serverError(c, err)
		return
	}
	if closeZipErr != nil {
		serverError(c, closeZipErr)
		return
	}
	if closeFileErr != nil {
		serverError(c, closeFileErr)
		return
	}
	c.Header("Content-Type", "application/zip")
	c.FileAttachment(archivePath, filepath.Base(archivePath))
}

func (s *Server) restoreBackup(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBackupSize)
	backup, header, err := c.Request.FormFile("backup")
	if err != nil {
		writeError(c, http.StatusBadRequest, "backup archive is required")
		return
	}
	defer backup.Close()
	if header.Size > maxBackupSize {
		writeError(c, http.StatusRequestEntityTooLarge, "backup archive exceeds the 1 GiB limit")
		return
	}
	if err := os.MkdirAll(s.Config.BackupDir, 0o750); err != nil {
		serverError(c, err)
		return
	}
	archive, err := os.CreateTemp(s.Config.BackupDir, ".restore-upload-*.zip")
	if err != nil {
		serverError(c, err)
		return
	}
	archivePath := archive.Name()
	defer os.Remove(archivePath)
	written, err := io.Copy(archive, io.LimitReader(backup, maxBackupSize+1))
	if err != nil {
		archive.Close()
		serverError(c, err)
		return
	}
	if err := archive.Close(); err != nil {
		serverError(c, err)
		return
	}
	if written == 0 || written > maxBackupSize {
		writeError(c, http.StatusBadRequest, "backup archive is empty or exceeds the size limit")
		return
	}

	stageRoot, err := os.MkdirTemp(filepath.Dir(s.Config.Database), ".restore-stage-")
	if err != nil {
		serverError(c, err)
		return
	}
	defer os.RemoveAll(stageRoot)
	stagedDB := filepath.Join(stageRoot, "database.sqlite")
	stagedMedia := filepath.Join(stageRoot, "media")
	if err := os.MkdirAll(stagedMedia, 0o750); err != nil {
		serverError(c, err)
		return
	}
	if err := extractBackup(archivePath, stagedDB, stagedMedia); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateSQLite(stagedDB, s.Config.Bootstrap); err != nil {
		writeError(c, http.StatusBadRequest, "backup database is invalid: "+err.Error())
		return
	}
	if err := s.replaceDatabase(stagedDB, stagedMedia); err != nil {
		serverError(c, fmt.Errorf("restore backup: %w", err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"restored": true})
}

func extractBackup(archivePath, databasePath, mediaPath string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("invalid ZIP archive")
	}
	defer reader.Close()
	var total uint64
	databaseFound := false
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		clean, ok := safeArchivePath(file.Name)
		if !ok {
			return fmt.Errorf("archive contains an unsafe path")
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive cannot contain symbolic links")
		}
		total += file.UncompressedSize64
		if total > maxBackupSize {
			return fmt.Errorf("uncompressed backup exceeds the 1 GiB limit")
		}
		var destination string
		switch filepath.ToSlash(clean) {
		case "database.sqlite":
			destination, databaseFound = databasePath, true
		default:
			if strings.HasPrefix(filepath.ToSlash(clean), "media/") {
				destination = filepath.Join(mediaPath, filepath.FromSlash(strings.TrimPrefix(filepath.ToSlash(clean), "media/")))
			} else if filepath.ToSlash(clean) != "manifest.json" {
				return fmt.Errorf("archive contains an unsupported file")
			}
		}
		if destination == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o750); err != nil {
			return fmt.Errorf("prepare restore staging directory: %w", err)
		}
		source, err := file.Open()
		if err != nil {
			return fmt.Errorf("read backup archive entry: %w", err)
		}
		target, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if err != nil {
			source.Close()
			return fmt.Errorf("write restore staging file: %w", err)
		}
		_, copyErr := io.Copy(target, source)
		closeSourceErr := source.Close()
		closeTargetErr := target.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeSourceErr != nil {
			return closeSourceErr
		}
		if closeTargetErr != nil {
			return closeTargetErr
		}
	}
	if !databaseFound {
		return fmt.Errorf("archive does not contain database.sqlite")
	}
	return nil
}

func validateSQLite(path, bootstrap string) error {
	db, err := database.Open(path, bootstrap)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity check failed: %s", result)
	}
	return nil
}

func (s *Server) replaceDatabase(stagedDB, stagedMedia string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.DB.Close(); err != nil {
		return fmt.Errorf("close current database: %w", err)
	}
	liveDB := s.Config.Database
	oldDB := liveDB + ".restore-old"
	liveMedia := s.Config.MediaDir
	oldMedia := liveMedia + ".restore-old"
	_ = os.Remove(liveDB + "-wal")
	_ = os.Remove(liveDB + "-shm")
	_ = os.Remove(oldDB)
	_ = os.RemoveAll(oldMedia)
	if err := os.Rename(liveDB, oldDB); err != nil && !os.IsNotExist(err) {
		s.reopenCurrentDatabase()
		return err
	}
	if err := os.Rename(liveMedia, oldMedia); err != nil && !os.IsNotExist(err) {
		_ = os.Rename(oldDB, liveDB)
		s.reopenCurrentDatabase()
		return err
	}
	if err := os.Rename(stagedDB, liveDB); err != nil {
		_ = os.Rename(oldDB, liveDB)
		_ = os.Rename(oldMedia, liveMedia)
		s.reopenCurrentDatabase()
		return err
	}
	if err := os.Rename(stagedMedia, liveMedia); err != nil {
		_ = os.Remove(liveDB)
		_ = os.Rename(oldDB, liveDB)
		_ = os.Rename(oldMedia, liveMedia)
		s.reopenCurrentDatabase()
		return err
	}
	restored, err := database.Open(liveDB, s.Config.Bootstrap)
	if err != nil {
		_ = os.Remove(liveDB)
		_ = os.RemoveAll(liveMedia)
		_ = os.Rename(oldDB, liveDB)
		_ = os.Rename(oldMedia, liveMedia)
		s.reopenCurrentDatabase()
		return err
	}
	s.DB = restored
	_ = os.Remove(oldDB)
	_ = os.RemoveAll(oldMedia)
	return nil
}

func (s *Server) reopenCurrentDatabase() {
	db, err := database.Open(s.Config.Database, s.Config.Bootstrap)
	if err == nil {
		s.DB = db
	}
}

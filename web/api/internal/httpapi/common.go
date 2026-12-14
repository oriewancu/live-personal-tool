package httpapi

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/database"
)

const maxJSONBody = 2 << 20

func newID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("generate record ID: %w", err)
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(bytes[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func decodeJSON(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBody)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(c, http.StatusBadRequest, "invalid request body: "+err.Error())
		return false
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, "request body must contain a single JSON value")
		return false
	}
	return true
}

func writeError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
}

func serverError(c *gin.Context, err error) {
	c.Error(err)
	writeError(c, http.StatusInternalServerError, "internal server error")
}

func readTimestamp(c *gin.Context) string {
	return database.Timestamp()
}

func validateDate(value string) error {
	if value == "" {
		return fmt.Errorf("date is required")
	}
	_, err := time.Parse("2006-01-02", value)
	if err != nil {
		return fmt.Errorf("date must use YYYY-MM-DD format")
	}
	return nil
}

func clientID(c *gin.Context) string {
	if value := strings.TrimSpace(c.GetHeader("X-Client-ID")); value != "" {
		return value
	}
	return "web-local"
}

func handleDBError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(c, http.StatusNotFound, "record not found")
	case strings.Contains(strings.ToLower(err.Error()), "unique constraint"):
		writeError(c, http.StatusConflict, "a record with the same unique value already exists")
	case strings.Contains(strings.ToLower(err.Error()), "foreign key constraint"):
		writeError(c, http.StatusBadRequest, "referenced record does not exist")
	default:
		serverError(c, err)
	}
}

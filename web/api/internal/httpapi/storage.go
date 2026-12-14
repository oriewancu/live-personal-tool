package httpapi

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"mime/multipart"
)

const maxImageSize = 10 << 20

func saveImage(directory string, source multipart.File, header *multipart.FileHeader) (string, string, int64, string, error) {
	if header.Size > maxImageSize {
		return "", "", 0, "", fmt.Errorf("image must be 10 MiB or smaller")
	}
	data, err := io.ReadAll(io.LimitReader(source, maxImageSize+1))
	if err != nil {
		return "", "", 0, "", fmt.Errorf("read image: %w", err)
	}
	if len(data) == 0 || len(data) > maxImageSize {
		return "", "", 0, "", fmt.Errorf("image must be between 1 byte and 10 MiB")
	}
	contentType := http.DetectContentType(data[:min(len(data), 512)])
	extension, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/gif":  ".gif",
		"image/webp": ".webp",
	}[contentType]
	if !ok {
		return "", "", 0, "", fmt.Errorf("unsupported image format")
	}
	id, err := newID()
	if err != nil {
		return "", "", 0, "", err
	}
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return "", "", 0, "", fmt.Errorf("create media directory: %w", err)
	}
	filePath := filepath.Join(directory, id+extension)
	if err := os.WriteFile(filePath, data, 0o640); err != nil {
		return "", "", 0, "", fmt.Errorf("save image: %w", err)
	}
	hash := sha256.Sum256(data)
	return filePath, contentType, int64(len(data)), hex.EncodeToString(hash[:]), nil
}

func zipDirectory(writer *zip.Writer, root, archiveRoot string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(filepath.Join(archiveRoot, rel))
		info, err := entry.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = name
		header.Method = zip.Deflate
		target, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(target, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

func safeArchivePath(name string) (string, bool) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", false
	}
	return clean, true
}

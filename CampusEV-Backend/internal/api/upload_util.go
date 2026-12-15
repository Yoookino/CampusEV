package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func saveUpload(filename string, r io.Reader) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		ext = ".jpg"
	}
	day := time.Now().Format("20060102")
	dir := filepath.Join("uploads", day)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	name := hex.EncodeToString(b[:]) + ext
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return "", err
	}
	return fmt.Sprintf("/uploads/%s/%s", day, name), nil
}
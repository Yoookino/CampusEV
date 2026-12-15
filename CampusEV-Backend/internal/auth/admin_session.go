package auth

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

const adminCookieName = "ev_admin_session"

type AdminSession struct {
	AdminID  int64
	Username string
	ExpireAt time.Time
}

type AdminStore struct {
	mu   sync.RWMutex
	data map[string]AdminSession
}

func NewAdminStore() *AdminStore {
	s := &AdminStore{data: make(map[string]AdminSession)}
	go s.gcLoop()
	return s
}

func (s *AdminStore) Create(adminID int64, username string) (token string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", err
	}
	token = hex.EncodeToString(b)
	s.mu.Lock()
	s.data[token] = AdminSession{
		AdminID:  adminID,
		Username: username,
		ExpireAt: time.Now().Add(8 * time.Hour),
	}
	s.mu.Unlock()
	return token, nil
}

func (s *AdminStore) Get(token string) (AdminSession, bool) {
	s.mu.RLock()
	sess, ok := s.data[token]
	s.mu.RUnlock()
	if !ok || time.Now().After(sess.ExpireAt) {
		return AdminSession{}, false
	}
	return sess, true
}

func (s *AdminStore) Delete(token string) {
	s.mu.Lock()
	delete(s.data, token)
	s.mu.Unlock()
}

func (s *AdminStore) gcLoop() {
	t := time.NewTicker(10 * time.Minute)
	for range t.C {
		now := time.Now()
		s.mu.Lock()
		for k, v := range s.data {
			if now.After(v.ExpireAt) {
				delete(s.data, k)
			}
		}
		s.mu.Unlock()
	}
}

func SetAdminCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookieName,
		Value:    token,
		Path:     "/admin",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   8 * 3600,
	})
}

func ClearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookieName,
		Value:    "",
		Path:     "/admin",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

func AdminTokenFromRequest(r *http.Request) string {
	c, err := r.Cookie(adminCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
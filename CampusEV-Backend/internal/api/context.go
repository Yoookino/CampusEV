package api

import (
	"campus-ev/internal/auth"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"net/http"
)

type API struct {
	DB        *store.DB
	JWTSecret string
}

func (a *API) userID(r *http.Request) (int64, bool) {
	uid, err := auth.BearerUserID(r, a.JWTSecret)
	if err != nil || uid == 0 {
		return 0, false
	}
	return uid, true
}

func (a *API) requireUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	uid, ok := a.userID(r)
	if !ok {
		response.Unauthorized(w)
		return 0, false
	}
	return uid, true
}
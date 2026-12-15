package response

import (
	"encoding/json"
	"net/http"
)

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func OK(w http.ResponseWriter, msg string, data any) {
	if msg == "" {
		msg = "接口调用成功"
	}
	JSON(w, http.StatusOK, map[string]any{"code": 200, "msg": msg, "data": data})
}

func OKMsg(w http.ResponseWriter, msg string) {
	JSON(w, http.StatusOK, map[string]any{"code": 200, "msg": msg})
}

func Page(w http.ResponseWriter, total int64, rows any) {
	JSON(w, http.StatusOK, map[string]any{
		"code": 200, "msg": "查询成功", "total": total, "rows": rows,
	})
}

func Err(w http.ResponseWriter, code int, msg string) {
	JSON(w, http.StatusOK, map[string]any{"code": code, "msg": msg})
}

func Unauthorized(w http.ResponseWriter) {
	Err(w, 401, "未登录或令牌已失效")
}

func BizErr(w http.ResponseWriter, msg string) {
	Err(w, 500, msg)
}

func TokenLogin(w http.ResponseWriter, token string) {
	JSON(w, http.StatusOK, map[string]any{"code": 200, "msg": "操作成功", "token": token})
}

func GetInfo(w http.ResponseWriter, user any) {
	JSON(w, http.StatusOK, map[string]any{
		"code":        200,
		"user":        user,
		"roles":       []string{"common"},
		"permissions": []string{"*:*:*"},
	})
}

func GetInfoExtended(w http.ResponseWriter, user any, extra map[string]any) {
	body := map[string]any{
		"code":        200,
		"user":        user,
		"roles":       []string{"common"},
		"permissions": []string{"*:*:*"},
	}
	for k, v := range extra {
		body[k] = v
	}
	JSON(w, http.StatusOK, body)
}
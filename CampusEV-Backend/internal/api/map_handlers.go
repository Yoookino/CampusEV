package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/response"
	"net/http"
	"os"
	"strings"
)

func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func (a *API) AMapConfig(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	token := bearerToken(r)
	payload, err := biz.EncryptAMapConfig(token, biz.AMapSecrets{
		JSKey:          strings.TrimSpace(os.Getenv("AMAP_JS_KEY")),
		SecurityJsCode: strings.TrimSpace(os.Getenv("AMAP_SECURITY_JS_CODE")),
	})
	if err != nil {
		response.BizErr(w, "地图服务未配置")
		return
	}
	response.OK(w, "", payload)
}

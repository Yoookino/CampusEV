package localguard

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"go.mongodb.org/mongo-driver/mongo/options"
)

// IsLoopbackHost 判断主机是否为本机回环地址。
func IsLoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// MongoURIHosts 解析 Mongo 连接串中的主机。解析失败时返回错误，调用方应视为非本机。
func MongoURIHosts(uri string) ([]string, error) {
	if strings.TrimSpace(uri) == "" {
		return nil, fmt.Errorf("缺少 MongoDB 连接串")
	}
	opts := options.Client().ApplyURI(uri)
	if err := opts.Validate(); err != nil {
		return mongoHostsFallback(uri)
	}
	if len(opts.Hosts) == 0 {
		return mongoHostsFallback(uri)
	}
	return opts.Hosts, nil
}

func mongoHostsFallback(uri string) ([]string, error) {
	raw := uri
	if i := strings.Index(raw, "://"); i >= 0 {
		raw = raw[i+3:]
	}
	if i := strings.Index(raw, "@"); i >= 0 {
		raw = raw[i+1:]
	}
	if i := strings.IndexAny(raw, "/?"); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" {
		return nil, fmt.Errorf("无法解析 MongoDB 主机")
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("无法解析 MongoDB 主机")
	}
	return out, nil
}

// RequireLocalMongo 发现非本机 Mongo 地址时立即失败。
func RequireLocalMongo(uri string) error {
	hosts, err := MongoURIHosts(uri)
	if err != nil {
		return err
	}
	for _, h := range hosts {
		if !IsLoopbackHost(h) {
			return fmt.Errorf("MongoDB 地址不是本机: %s", h)
		}
	}
	return nil
}

// RequireLocalRedis 发现非本机 Redis 地址时立即失败。空地址直接失败，不回落默认值。
func RequireLocalRedis(addr string) error {
	if strings.TrimSpace(addr) == "" {
		return fmt.Errorf("缺少 Redis 地址")
	}
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	if !IsLoopbackHost(host) {
		return fmt.Errorf("Redis 地址不是本机: %s", addr)
	}
	return nil
}

// RequireLocalTargets 同时检查 Mongo 与 Redis。
func RequireLocalTargets(mongoURI, redisAddr string) error {
	if err := RequireLocalMongo(mongoURI); err != nil {
		return err
	}
	return RequireLocalRedis(redisAddr)
}

// IsLocalTestDB 判断库名是否为本地测试库。campus_ev 视为本机开发库。
func IsLocalTestDB(name string) bool {
	name = strings.TrimSpace(name)
	if name == "campus_ev" || name == "campus_ev_it" {
		return true
	}
	return strings.HasPrefix(name, "campus_ev_it_")
}

// AllowWrite 在目标不是本地测试库且没有显式授权时拒绝写入。
func AllowWrite(mongoURI, dbName string, authorized bool) error {
	if err := RequireLocalMongo(mongoURI); err != nil {
		if authorized {
			return nil
		}
		return fmt.Errorf("拒绝写入非本地库: %w", err)
	}
	if IsLocalTestDB(dbName) {
		return nil
	}
	if authorized {
		return nil
	}
	return fmt.Errorf("目标库 %s 不是本地测试库，且没有显式授权标记", dbName)
}

// RedactURI 去掉连接串中的用户信息，避免日志带出密钥。
func RedactURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Host == "" {
		return "mongodb://<redacted>"
	}
	u.User = nil
	return u.Redacted()
}

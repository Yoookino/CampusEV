package localguard

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/mongo/options"
)

// IsLoopbackHost 判断主机是否为本机回环地址。主机名会先解析，解析失败即拒绝。
func IsLoopbackHost(host string) bool {
	return CheckLoopbackHost(host) == nil
}

// CheckLoopbackHost 解析主机并要求全部地址都是回环地址。
func CheckLoopbackHost(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Errorf("缺少主机名")
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() {
			return nil
		}
		return fmt.Errorf("地址不是本机回环: %s", host)
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("无法解析主机 %s: %w", host, err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("主机 %s 没有解析结果", host)
	}
	for _, ip := range ips {
		if !ip.IsLoopback() {
			return fmt.Errorf("主机 %s 解析到非本机地址", host)
		}
	}
	return nil
}

// MongoURIHosts 解析 Mongo 连接串中的主机。解析失败时返回错误，不再手拆字符串。
func MongoURIHosts(uri string) ([]string, error) {
	if strings.TrimSpace(uri) == "" {
		return nil, fmt.Errorf("缺少 MongoDB 连接串")
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(uri)), "mongodb+srv://") {
		return nil, fmt.Errorf("写命令不接受 mongodb+srv 连接串")
	}
	opts := options.Client().ApplyURI(uri)
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("无法解析 MongoDB 连接串: %w", err)
	}
	if len(opts.Hosts) == 0 {
		return nil, fmt.Errorf("MongoDB 连接串没有主机")
	}
	return opts.Hosts, nil
}

// RequireLocalMongo 发现非本机 Mongo 地址时立即失败。
func RequireLocalMongo(uri string) error {
	hosts, err := MongoURIHosts(uri)
	if err != nil {
		return err
	}
	for _, h := range hosts {
		if err := CheckLoopbackHost(h); err != nil {
			return fmt.Errorf("MongoDB 地址不是本机: %w", err)
		}
	}
	return nil
}

// RequireLocalRedis 发现非本机 Redis 地址时立即失败。空地址直接失败，不回落默认值。
func RequireLocalRedis(addr string) error {
	if strings.TrimSpace(addr) == "" {
		return fmt.Errorf("缺少 Redis 地址")
	}
	if err := CheckLoopbackHost(addr); err != nil {
		return fmt.Errorf("Redis 地址不是本机: %w", err)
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

// IsLocalTestDB 判断库名是否为专用本地测试库。campus_ev 不是测试库。
func IsLocalTestDB(name string) bool {
	name = strings.TrimSpace(name)
	if name == "campus_ev_it" {
		return true
	}
	return strings.HasPrefix(name, "campus_ev_it_")
}

// AuthorizedValue 只接受显式授权值 1。
func AuthorizedValue(v string) bool {
	return strings.TrimSpace(v) == "1"
}

// AllowWrite 在目标不是专用测试库且没有显式授权时拒绝写入。
func AllowWrite(mongoURI, dbName string, authorized bool) error {
	dbName = strings.TrimSpace(dbName)
	if dbName == "" {
		return fmt.Errorf("缺少数据库名")
	}
	if err := RequireLocalMongo(mongoURI); err != nil {
		return fmt.Errorf("拒绝写入非本地库: %w", err)
	}
	if IsLocalTestDB(dbName) {
		return nil
	}
	if authorized {
		return nil
	}
	return fmt.Errorf("目标库 %s 不是专用本地测试库，且没有显式授权标记", dbName)
}

// CheckDiscoveredHosts 要求驱动发现的副本集成员全部在本机。
func CheckDiscoveredHosts(hosts []string) error {
	if len(hosts) == 0 {
		return fmt.Errorf("没有发现副本集成员")
	}
	for _, h := range hosts {
		if err := CheckLoopbackHost(h); err != nil {
			return fmt.Errorf("副本集成员不是本机: %w", err)
		}
	}
	return nil
}

// DialLoopback 只拨号到同一次解析并核准的本机回环地址。
func DialLoopback(ctx context.Context, network, address string) (net.Conn, error) {
	target, err := verifiedLoopbackTarget(address)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 8 * time.Second}
	return d.DialContext(ctx, network, target)
}

func verifiedLoopbackTarget(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		host = address
		port = ""
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		if !ip.IsLoopback() {
			return "", fmt.Errorf("地址不是本机回环: %s", host)
		}
		if port != "" {
			return net.JoinHostPort(ip.String(), port), nil
		}
		return ip.String(), nil
	}
	ips, lookErr := net.LookupIP(host)
	if lookErr != nil {
		return "", fmt.Errorf("无法解析主机 %s: %w", host, lookErr)
	}
	if len(ips) == 0 {
		return "", fmt.Errorf("主机 %s 没有解析结果", host)
	}
	for _, ip := range ips {
		if !ip.IsLoopback() {
			return "", fmt.Errorf("主机 %s 解析到非本机地址", host)
		}
	}
	chosen := ips[0]
	if !chosen.IsLoopback() {
		return "", fmt.Errorf("解析结果不是本机回环: %s", chosen)
	}
	if port != "" {
		return net.JoinHostPort(chosen.String(), port), nil
	}
	return chosen.String(), nil
}

// LoopbackDialer 供 Mongo 驱动在每次连接时绑定本机目标。
type LoopbackDialer struct{}

func (LoopbackDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return DialLoopback(ctx, network, address)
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

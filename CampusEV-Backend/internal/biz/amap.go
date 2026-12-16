package biz

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
)

const amapCipherAlg = "AES-256-GCM"

type AMapSecrets struct {
	JSKey          string `json:"jsKey"`
	SecurityJsCode string `json:"securityJsCode"`
}

type AMapCipher struct {
	Alg        string `json:"alg"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func AMapTransportKey(token string) []byte {
	sum := sha256.Sum256([]byte("CampusEV-AMap-v1|" + token))
	return sum[:]
}

func EncryptAMapConfig(token string, secrets AMapSecrets) (AMapCipher, error) {
	if token == "" {
		return AMapCipher{}, errors.New("缺少登录凭证")
	}
	if secrets.JSKey == "" || secrets.SecurityJsCode == "" {
		return AMapCipher{}, errors.New("地图服务未配置")
	}
	plain, err := json.Marshal(secrets)
	if err != nil {
		return AMapCipher{}, err
	}
	block, err := aes.NewCipher(AMapTransportKey(token))
	if err != nil {
		return AMapCipher{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return AMapCipher{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return AMapCipher{}, err
	}
	sealed := gcm.Seal(nil, nonce, plain, nil)
	return AMapCipher{
		Alg:        amapCipherAlg,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(sealed),
	}, nil
}

func DecryptAMapConfig(token string, payload AMapCipher) (AMapSecrets, error) {
	if payload.Alg != "" && payload.Alg != amapCipherAlg {
		return AMapSecrets{}, errors.New("不支持的地图配置加密算法")
	}
	nonce, err := base64.StdEncoding.DecodeString(payload.Nonce)
	if err != nil {
		return AMapSecrets{}, err
	}
	sealed, err := base64.StdEncoding.DecodeString(payload.Ciphertext)
	if err != nil {
		return AMapSecrets{}, err
	}
	block, err := aes.NewCipher(AMapTransportKey(token))
	if err != nil {
		return AMapSecrets{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return AMapSecrets{}, err
	}
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return AMapSecrets{}, err
	}
	var secrets AMapSecrets
	if err := json.Unmarshal(plain, &secrets); err != nil {
		return AMapSecrets{}, err
	}
	if secrets.JSKey == "" || secrets.SecurityJsCode == "" {
		return AMapSecrets{}, errors.New("地图配置不完整")
	}
	return secrets, nil
}

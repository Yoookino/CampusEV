package main

import (
	"campus-ev/internal/biz"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func main() {
	token := os.Getenv("TOKEN")
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read failed")
		os.Exit(1)
	}
	var body struct {
		Data biz.AMapCipher `json:"data"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		fmt.Fprintln(os.Stderr, "json failed")
		os.Exit(1)
	}
	secrets, err := biz.DecryptAMapConfig(token, body.Data)
	if err != nil || secrets.JSKey == "" || secrets.SecurityJsCode == "" {
		fmt.Fprintln(os.Stderr, "decrypt failed")
		os.Exit(1)
	}
}

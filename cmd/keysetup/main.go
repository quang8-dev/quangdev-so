// Command keysetup generates a new Ed25519 signing keypair for QuangDev Sớ.
//
// It writes:
//   - assets/public_key.txt      (pinned into the app at build time)
//   - assets/admin_key.enc.json  (private key encrypted with the admin password)
//
// Usage:
//
//	go run ./cmd/keysetup -password '<admin password>' -label PRODUCTION
//
// Run this once with the real admin password before selling/distributing,
// then rebuild the exe. Keys signed with an older keypair will stop
// verifying after rotation, so rotate before first sale, not after.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hLen := 32
	numBlocks := (keyLen + hLen - 1) / hLen
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func main() {
	password := flag.String("password", "", "admin password used to encrypt the private signing key (required)")
	label := flag.String("label", "PRODUCTION", "label stored in the encrypted blob, e.g. DEV or PRODUCTION")
	outDir := flag.String("out", "assets", "output directory")
	flag.Parse()
	if *password == "" {
		fmt.Fprintln(os.Stderr, "thiếu -password")
		os.Exit(2)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	const iterations = 210000
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key := pbkdf2SHA256([]byte(*password), salt, iterations, 32)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	ct := gcm.Seal(nil, nonce, []byte(priv), nil)
	blob := map[string]any{
		"v": 1, "label": *label,
		"salt": base64.StdEncoding.EncodeToString(salt), "nonce": base64.StdEncoding.EncodeToString(nonce),
		"ciphertext": base64.StdEncoding.EncodeToString(ct), "iterations": iterations,
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		panic(err)
	}
	blobJSON, _ := json.MarshalIndent(blob, "", "  ")
	if err := os.WriteFile(filepath.Join(*outDir, "admin_key.enc.json"), blobJSON, 0o644); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(*outDir, "public_key.txt"), []byte(hex.EncodeToString(pub)+"\n"), 0o644); err != nil {
		panic(err)
	}
	fmt.Println("Đã tạo cặp khóa mới (" + *label + ") trong " + *outDir + "/")
	fmt.Println("Public key:", hex.EncodeToString(pub))
	fmt.Println("Hãy build lại exe để ghim public key mới. Key cũ (nếu có) sẽ không còn hiệu lực.")
}

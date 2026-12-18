package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type signer struct {
	key    *ecdsa.PrivateKey
	device string
}

func proof(key *ecdsa.PrivateKey, statement string) (string, error) {
	digest := sha256.Sum256([]byte(statement))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	return base64.StdEncoding.EncodeToString(raw), nil
}
func (c *storeClient) sign(req *http.Request, path, bodyHash string) error {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	nonceText := hex.EncodeToString(nonce)
	issued := strconv.FormatInt(time.Now().Unix(), 10)
	method := "F3-PUBLISH-1"
	if id := c.signing.device; id != "" {
		method = "F3-DEVICE-1:" + id
		req.Header.Set("X-F3-Device", id)
	}
	statement := strings.Join([]string{method, c.origin, "POST", path, c.user, issued, nonceText, bodyHash, ""}, "\n")
	sig, err := proof(c.signing.key, statement)
	if err != nil {
		return err
	}
	req.Header.Set("X-F3-Publisher", c.user)
	req.Header.Set("X-F3-Time", issued)
	req.Header.Set("X-F3-Nonce", nonceText)
	req.Header.Set("X-F3-Content", bodyHash)
	req.Header.Set("X-F3-Proof", sig)
	return nil
}

// Use the existing site's normal password login and a temporary device.
// Only the initial binding request is signed with the publisher key.
func (c *storeClient) hostedLogin(password []byte) error {
	const prefix = "/api/publisher/"
	salt, err := c.json(prefix+"salt", map[string]string{"name": c.user})
	if err != nil {
		return err
	}
	b64 := base64.StdEncoding
	if b, err := b64.DecodeString(salt.Salt); err != nil || len(b) != 16 {
		return fmt.Errorf("invalid store login parameters")
	}
	key, err := pbkdf2.Key(sha256.New, string(password), []byte("Fres3Party\n"+c.user+"\n"+salt.Salt), 600000, 64)
	if err != nil {
		return err
	}
	defer clear(key)
	env, err := c.json(prefix+"open", map[string]string{"name": c.user, "unlock": hex.EncodeToString(key[32:])})
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key[:32])
	if err != nil {
		return err
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	iv, err1 := b64.DecodeString(env.IV)
	sealed, err2 := b64.DecodeString(env.Sealed)
	if err1 != nil || err2 != nil || len(iv) != box.NonceSize() || len(sealed) > 400 {
		return fmt.Errorf("malformed publisher response")
	}
	private, err := box.Open(nil, iv, sealed, []byte(c.user))
	if err != nil {
		return fmt.Errorf("publisher sign-in failed")
	}
	defer clear(private)
	parsed, err := x509.ParsePKCS8PrivateKey(private)
	publisher, ok := parsed.(*ecdsa.PrivateKey)
	if err != nil || !ok || publisher.Curve != elliptic.P256() {
		return fmt.Errorf("expected a P-256 publisher account")
	}
	temp, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	pub, err := temp.PublicKey.ECDH()
	if err != nil {
		return err
	}
	text := b64.EncodeToString(pub.Bytes())
	signature, err := proof(temp, "F3-DEVICE-BIND-1\n"+text+"\ntab")
	if err != nil {
		return err
	}
	c.signing = &signer{key: publisher}
	state, err := c.json(prefix+"remember", map[string]any{"pub": text, "proof": signature, "remember": false})
	c.signing = nil
	if err != nil {
		return err
	}
	if state.Username != c.user || len(state.Device) != 36 || state.Expires <= time.Now().Unix() {
		return fmt.Errorf("invalid temporary sign-in")
	}
	c.signing = &signer{temp, state.Device}
	return nil
}

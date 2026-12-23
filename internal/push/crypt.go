package push

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// The two standards behind a web push, with what the Go library has: RFC 8291, which
// encrypts a message so that only the browser it is for can read it, and RFC 8292 (VAPID),
// which signs the request so that a push service knows it comes from whoever the browser
// gave its address to.

var b64 = base64.RawURLEncoding

const (
	// padTo is how long every message is made, so that its size says nothing about it.
	padTo      = 1024
	recordSize = 4096
)

// encrypt makes the body of a push (RFC 8291 section 3, one record of RFC 8188).
func encrypt(message, theirs, auth []byte) ([]byte, error) {
	ours, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("push: making a key: %w", err)
	}
	salt := make([]byte, 16)
	rand.Read(salt) // never fails; see crypto/rand
	return seal(message, theirs, auth, ours, salt, padTo)
}

func seal(message, theirs, auth []byte, ours *ecdh.PrivateKey, salt []byte, size int) ([]byte, error) {
	key, err := ecdh.P256().NewPublicKey(theirs)
	if err != nil || len(auth) != 16 {
		return nil, errors.New("push: the browser's key is not one")
	}
	shared, err := ours.ECDH(key)
	if err != nil {
		return nil, errors.New("push: the browser's key does not fit")
	}
	mine := ours.PublicKey().Bytes()
	secret, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(theirs)+string(mine), 32)
	if err != nil {
		return nil, fmt.Errorf("push: deriving a key: %w", err)
	}
	cek, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, fmt.Errorf("push: deriving a key: %w", err)
	}
	nonce, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, fmt.Errorf("push: deriving a key: %w", err)
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, fmt.Errorf("push: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("push: %w", err)
	}
	plain := append(append([]byte{}, message...), 2) // 2 ends the last record; what follows is padding
	if len(plain)+gcm.Overhead() > recordSize {
		return nil, errors.New("push: the message is too long")
	}
	if len(plain) < size {
		plain = append(plain, make([]byte, size-len(plain))...)
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(append(out, byte(len(mine))), mine...)
	return gcm.Seal(out, nonce, plain, nil), nil
}

// signer is the house's own key pair. Browsers are given the public half and tell their
// push service to take messages from nobody else.
type signer struct {
	key    *ecdsa.PrivateKey
	public string
}

func newSigner() (secret string, err error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", fmt.Errorf("push: making the house's key: %w", err)
	}
	return b64.EncodeToString(k.Bytes()), nil
}

func openSigner(secret string) (*signer, error) {
	raw, err := b64.DecodeString(secret)
	if err != nil {
		return nil, errors.New("push: the house's key is damaged")
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, errors.New("push: the house's key is damaged")
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, fmt.Errorf("push: the house's key: %w", err)
	}
	return &signer{key: key, public: b64.EncodeToString(public)}, nil
}

// contact is who a push service can turn to when a sender misbehaves. It asks for an
// address; the project's page is one that says nothing about the house.
const contact = "https://github.com/Exploitacious/tallylamp"

// authorize is the Authorization header for one push service.
func (s *signer) authorize(origin string, now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{"aud": origin, "exp": now.Add(12 * time.Hour).Unix(), "sub": contact})
	if err != nil {
		return "", fmt.Errorf("push: %w", err)
	}
	head := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(head))
	r, sg, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", fmt.Errorf("push: signing: %w", err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sg.FillBytes(sig[32:])
	return "vapid t=" + head + "." + b64.EncodeToString(sig) + ", k=" + s.public, nil
}

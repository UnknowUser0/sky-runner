// Package secretbox mengenkripsi nilai kecil (private key, webhook secret) sebelum
// masuk Postgres. AES-256-GCM; kunci diturunkan dari master key di file secret.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

type Box struct{ aead cipher.AEAD }

// New menurunkan kunci 32 byte dari master key (string acak panjang dari init).
func New(master string) (*Box, error) {
	if len(master) < 16 {
		return nil, errors.New("secretbox: master key terlalu pendek")
	}
	k := sha256.Sum256([]byte("sky-runner/secretbox/v1\x00" + master))
	b, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	return &Box{g}, nil
}

// Seal mengembalikan nonce||ciphertext. aad mengikat nilai ke nama pengaturannya,
// jadi baris yang dipindah ke kunci lain gagal dibuka.
func (b *Box) Seal(plain []byte, aad string) ([]byte, error) {
	n := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(n); err != nil {
		return nil, err
	}
	return b.aead.Seal(n, n, plain, []byte(aad)), nil
}

func (b *Box) Open(sealed []byte, aad string) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(sealed) < ns {
		return nil, errors.New("secretbox: data terlalu pendek")
	}
	return b.aead.Open(nil, sealed[:ns], sealed[ns:], []byte(aad))
}

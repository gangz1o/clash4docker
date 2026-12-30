package webdav

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
)

const (
	envelopeVersion  byte  = 1
	saltLen                = 16
	nonceLen               = 12
	pbkdf2Iterations       = 200_000
	aes256KeyLen           = 32
	maxPlaintextSize int64 = 32 * 1024 * 1024
)

var (
	envelopeMagic = []byte("GLASHENC")

	// ErrPassphraseRequired indicates the remote payload is end-to-end encrypted and needs a passphrase.
	ErrPassphraseRequired = errors.New("该云端文件已启用端到端加密，请填写加密口令后重试")
	// ErrInvalidPassphrase indicates decryption failed due to wrong passphrase or tampered ciphertext.
	ErrInvalidPassphrase = errors.New("解密失败：加密口令不正确或文件已损坏")
)

// IsEncrypted reports whether raw starts with the Glash E2EE envelope header.
func IsEncrypted(raw []byte) bool {
	return len(raw) >= len(envelopeMagic)+1+saltLen+nonceLen && bytes.Equal(raw[:len(envelopeMagic)], envelopeMagic)
}

// Seal compresses plainJSON with gzip and optionally encrypts it with AES-256-GCM using PBKDF2-SHA256.
func Seal(plainJSON []byte, passphrase string) ([]byte, bool, error) {
	var gzBuf bytes.Buffer
	gzw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
	if err != nil {
		return nil, false, fmt.Errorf("gzip init: %w", err)
	}
	if _, err := gzw.Write(plainJSON); err != nil {
		_ = gzw.Close()
		return nil, false, fmt.Errorf("gzip write: %w", err)
	}
	if err := gzw.Close(); err != nil {
		return nil, false, fmt.Errorf("gzip close: %w", err)
	}
	compressed := gzBuf.Bytes()

	if passphrase == "" {
		return compressed, false, nil
	}

	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, false, fmt.Errorf("generate salt: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, pbkdf2Iterations, aes256KeyLen)
	if err != nil {
		return nil, false, fmt.Errorf("derive key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, false, fmt.Errorf("init aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, false, fmt.Errorf("init gcm: %w", err)
	}
	nonce := make([]byte, nonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, false, fmt.Errorf("generate nonce: %w", err)
	}

	header := make([]byte, 0, len(envelopeMagic)+1+saltLen+nonceLen)
	header = append(header, envelopeMagic...)
	header = append(header, envelopeVersion)
	header = append(header, salt...)
	header = append(header, nonce...)

	ciphertext := gcm.Seal(nil, nonce, compressed, header)
	out := make([]byte, 0, len(header)+len(ciphertext))
	out = append(out, header...)
	out = append(out, ciphertext...)
	return out, true, nil
}

// Open decrypts (if encrypted) and decompresses (if gzipped) a payload produced by Seal or plain JSON.
func Open(raw []byte, passphrase string) ([]byte, bool, error) {
	if len(raw) == 0 {
		return nil, false, errors.New("云端文件内容为空")
	}

	encrypted := false
	payload := raw
	if bytes.HasPrefix(raw, envelopeMagic) {
		encrypted = true
		minLen := len(envelopeMagic) + 1 + saltLen + nonceLen + 16
		if len(raw) < minLen {
			return nil, true, errors.New("加密文件头不完整或已损坏")
		}
		ver := raw[len(envelopeMagic)]
		if ver != envelopeVersion {
			return nil, true, fmt.Errorf("不支持的加密格式版本: v%d", ver)
		}
		if passphrase == "" {
			return nil, true, ErrPassphraseRequired
		}
		headerLen := len(envelopeMagic) + 1 + saltLen + nonceLen
		header := raw[:headerLen]
		saltStart := len(envelopeMagic) + 1
		salt := raw[saltStart : saltStart+saltLen]
		nonce := raw[saltStart+saltLen : headerLen]
		ciphertext := raw[headerLen:]

		key, err := pbkdf2.Key(sha256.New, passphrase, salt, pbkdf2Iterations, aes256KeyLen)
		if err != nil {
			return nil, true, fmt.Errorf("派生解密密钥失败: %w", err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, true, fmt.Errorf("初始化 AES 失败: %w", err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, true, fmt.Errorf("初始化 GCM 失败: %w", err)
		}
		plain, err := gcm.Open(nil, nonce, ciphertext, header)
		if err != nil {
			return nil, true, ErrInvalidPassphrase
		}
		payload = plain
	}

	// Decompress if gzip magic header (0x1f 0x8b) is present; otherwise treat as plain JSON.
	if len(payload) >= 2 && payload[0] == 0x1f && payload[1] == 0x8b {
		gzr, err := gzip.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, encrypted, fmt.Errorf("解压备份数据失败: %w", err)
		}
		defer gzr.Close()
		out, err := io.ReadAll(io.LimitReader(gzr, maxPlaintextSize+1))
		if err != nil {
			return nil, encrypted, fmt.Errorf("读取解压数据失败: %w", err)
		}
		if int64(len(out)) > maxPlaintextSize {
			return nil, encrypted, fmt.Errorf("解压后数据超过大小上限 (%d MiB)", maxPlaintextSize/(1024*1024))
		}
		return out, encrypted, nil
	}

	if int64(len(payload)) > maxPlaintextSize {
		return nil, encrypted, fmt.Errorf("数据超过大小上限 (%d MiB)", maxPlaintextSize/(1024*1024))
	}
	return payload, encrypted, nil
}

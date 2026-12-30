package config

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strings"
	"time"
)

func GenerateHomeSecret(numBytes int) string {
	if numBytes < 12 {
		numBytes = 16
	}
	buf := make([]byte, numBytes)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func GenerateSS2022Key(cipher string) string {
	n := 16
	if strings.Contains(cipher, "256") || strings.Contains(cipher, "chacha20") {
		n = 32
	}
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return base64.StdEncoding.EncodeToString(buf)
}

func GenerateUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func GenerateRealityKeypair() (privB64, pubB64 string, err error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("生成 X25519 密钥对失败: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.Bytes()),
		base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

func DeriveRealityPublicKey(privB64 string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(privB64))
	if err != nil {
		raw, err = base64.StdEncoding.DecodeString(strings.TrimSpace(privB64))
	}
	if err != nil || len(raw) != 32 {
		return "", errors.New("REALITY 私钥必须为有效的 32 字节 Base64 编码")
	}
	priv, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", fmt.Errorf("无效的 REALITY 私钥: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

func GenerateRealityShortID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// GenerateSelfSignedECDSACert creates a 10-year ECDSA P-256 self-signed TLS cert+key pair and SHA-256 fingerprint.
func GenerateSelfSignedECDSACert(sni string) (certPEM, keyPEM, sha256Hex string, err error) {
	sni = strings.TrimSpace(sni)
	if sni == "" {
		sni = DefaultHy2SNI
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", fmt.Errorf("生成 ECDSA 私钥失败: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return "", "", "", err
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   sni,
			Organization: []string{"glash-home"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	if ip := net.ParseIP(sni); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{sni}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", "", fmt.Errorf("签发自签名证书失败: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", "", err
	}
	certBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	sum := sha256.Sum256(der)
	return string(certBytes), string(keyBytes), FormatCertFingerprint(sum[:]), nil
}

func FormatCertFingerprint(sum []byte) string {
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

func NormalizeCertFingerprint(raw string) (string, error) {
	cleaned := strings.ToUpper(strings.NewReplacer(":", "", "-", "", " ", "").Replace(strings.TrimSpace(raw)))
	if cleaned == "" {
		return "", nil
	}
	decoded, err := hex.DecodeString(cleaned)
	if err != nil || len(decoded) != 32 {
		return "", errors.New("证书指纹必须为 64 位 SHA-256 十六进制字符串")
	}
	return FormatCertFingerprint(decoded), nil
}

// RotateHomeEndpointCredentials regenerates secret credentials/keys/certs for ep according to its protocol.
func RotateHomeEndpointCredentials(ep *HomeEndpoint) error {
	switch ep.Protocol {
	case HomeProtocolSnell:
		ep.PSK = GenerateHomeSecret(24)
	case HomeProtocolShadowsocks:
		if ep.Cipher == "" {
			ep.Cipher = DefaultSSCipher
		}
		if strings.HasPrefix(ep.Cipher, "2022-") {
			ep.Password = GenerateSS2022Key(ep.Cipher)
		} else {
			ep.Password = GenerateHomeSecret(18)
		}
	case HomeProtocolVLESS:
		ep.UUID = GenerateUUIDv4()
		priv, pub, err := GenerateRealityKeypair()
		if err != nil {
			return err
		}
		ep.RealityPrivKey = priv
		ep.RealityPubKey = pub
		ep.RealityShortID = GenerateRealityShortID()
	case HomeProtocolHysteria2:
		ep.Hy2Password = GenerateHomeSecret(18)
		if ep.Hy2Obfs == "salamander" {
			ep.Hy2ObfsPass = GenerateHomeSecret(16)
		}
		sni := strings.TrimSpace(ep.Hy2SNI)
		if sni == "" {
			sni = DefaultHy2SNI
			ep.Hy2SNI = sni
		}
		certPEM, keyPEM, fp, err := GenerateSelfSignedECDSACert(sni)
		if err != nil {
			return err
		}
		ep.Hy2CertPEM = certPEM
		ep.Hy2KeyPEM = keyPEM
		ep.Hy2CertSHA256 = fp
	default:
		return fmt.Errorf("不支持的回家协议: %q", ep.Protocol)
	}
	return nil
}

// Package tlsutil предоставляет утилиты для загрузки или генерации TLS-конфигурации в памяти.
package tlsutil

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"time"
)

// LoadOrGenerateConfig загружает TLS-сертификат из файлов, если заданы certPath и keyPath,
// либо генерирует самоподписанный сертификат TLS 1.3 в оперативной памяти для переданных адресов.
func LoadOrGenerateConfig(certPath, keyPath string, listenAddrs ...string) (*tls.Config, error) {
	if certPath != "" && keyPath != "" {
		cert, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			return nil, fmt.Errorf("load tls key pair: %w", err)
		}
		return &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS13,
		}, nil
	}

	return NewSelfSignedConfig(listenAddrs...)
}

// NewSelfSignedConfig генерирует самоподписанный TLS 1.3 сертификат в памяти
// с учётом хостов и IP-адресов, переданных в параметрах запуска.
func NewSelfSignedConfig(addrs ...string) (*tls.Config, error) {
	ips, dnsNames := extractHosts(addrs...)

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, fmt.Errorf("generate serial number: %w", err)
	}

	certTemplate := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"GophKeeper"},
			CommonName:   "localhost",
		},
		IPAddresses: ips,
		DNSNames:    dnsNames,
		NotBefore:   time.Now().Add(-1 * time.Minute),
		NotAfter:    time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:    x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate rsa key: %w", err)
	}

	certDER, err := x509.CreateCertificate(rand.Reader, certTemplate, certTemplate, &privateKey.PublicKey, privateKey)
	if err != nil {
		return nil, fmt.Errorf("create certificate: %w", err)
	}

	var certPEM, keyPEM bytes.Buffer
	if err = pem.Encode(&certPEM, &pem.Block{Type: "CERTIFICATE", Bytes: certDER}); err != nil {
		return nil, fmt.Errorf("encode cert pem: %w", err)
	}
	if err = pem.Encode(&keyPEM, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)}); err != nil {
		return nil, fmt.Errorf("encode key pem: %w", err)
	}

	tlsCert, err := tls.X509KeyPair(certPEM.Bytes(), keyPEM.Bytes())
	if err != nil {
		return nil, fmt.Errorf("create x509 key pair: %w", err)
	}

	return &tls.Config{
		Certificates: []tls.Certificate{tlsCert},
		MinVersion:   tls.VersionTLS13,
	}, nil
}

func extractHosts(addrs ...string) ([]net.IP, []string) {
	ipSet := map[string]net.IP{
		"127.0.0.1": net.IPv4(127, 0, 0, 1),
		"::1":       net.IPv6loopback,
	}
	dnsSet := map[string]struct{}{
		"localhost": {},
	}

	addHost := func(h string) {
		if h == "" || h == "0.0.0.0" || h == "::" {
			return
		}
		if ip := net.ParseIP(h); ip != nil {
			ipSet[ip.String()] = ip
		} else {
			dnsSet[h] = struct{}{}
		}
	}

	for _, addr := range addrs {
		if host, _, err := net.SplitHostPort(addr); err == nil {
			addHost(host)
		} else {
			addHost(addr)
		}
	}

	ips := make([]net.IP, 0, len(ipSet))
	for _, ip := range ipSet {
		ips = append(ips, ip)
	}

	dnsNames := make([]string, 0, len(dnsSet))
	for dns := range dnsSet {
		dnsNames = append(dnsNames, dns)
	}

	return ips, dnsNames
}

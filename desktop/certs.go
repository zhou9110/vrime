package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// HTTPS for the local network.
//
// A browser only treats a page as a secure context (voice input, service
// worker / PWA install) when it is served over HTTPS with a trusted
// certificate. We generate a small private CA once, keep it in the user's
// config directory, and sign a short-lived server certificate for this
// computer's current addresses. The user installs the CA on their devices
// once (it is downloadable from the app), after which all later server
// certificates are trusted automatically.
//
// The CA carries critical name constraints: even if its key were stolen it
// can only vouch for loopback / private-network addresses and localhost /
// *.local names, never for real websites.

var permittedNets = mustCIDRs(
	"127.0.0.0/8", "::1/128",
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
	"100.64.0.0/10", // CGNAT, used by Tailscale and some ISPs
)

type certSet struct {
	config *tls.Config
	caPEM  []byte
	dir    string // where the CA lives; empty if it could not be persisted
}

func mustCIDRs(cidrs ...string) []*net.IPNet {
	var nets []*net.IPNet
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		nets = append(nets, n)
	}
	return nets
}

func permitted(ip net.IP) bool {
	for _, n := range permittedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func configDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "vrime")
}

// loadCerts returns a TLS config valid for the given LAN addresses.
func loadCerts(lan []net.IP) (*certSet, error) {
	dir := configDir()
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			dir = ""
		}
	}

	ca, caKey, caPEM, err := loadOrCreateCA(dir)
	if err != nil {
		return nil, err
	}

	ips := []net.IP{net.ParseIP("127.0.0.1"), net.IPv6loopback}
	for _, ip := range lan {
		if permitted(ip) {
			ips = append(ips, ip)
		}
	}
	names := []string{"localhost"}
	if h, err := os.Hostname(); err == nil {
		h = strings.TrimSuffix(strings.ToLower(h), ".local")
		if h != "" && !strings.ContainsAny(h, ". ") {
			names = append(names, h+".local")
		}
	}

	leaf, err := loadOrCreateLeaf(dir, ca, caKey, ips, names)
	if err != nil {
		return nil, err
	}
	return &certSet{
		config: &tls.Config{Certificates: []tls.Certificate{leaf}, MinVersion: tls.VersionTLS12},
		caPEM:  caPEM,
		dir:    dir,
	}, nil
}

func loadOrCreateCA(dir string) (*x509.Certificate, *ecdsa.PrivateKey, []byte, error) {
	if dir != "" {
		certPEM, err1 := os.ReadFile(filepath.Join(dir, "ca.pem"))
		keyPEM, err2 := os.ReadFile(filepath.Join(dir, "ca-key.pem"))
		if err1 == nil && err2 == nil {
			if cert, key, err := parsePair(certPEM, keyPEM); err == nil && time.Now().Before(cert.NotAfter.AddDate(0, -1, 0)) {
				return cert, key, certPEM, nil
			}
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "VRIME local CA", Organization: []string{"VRIME"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,

		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         []string{"localhost", "local"},
		PermittedIPRanges:           permittedNets,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if dir != "" {
		keyPEM, err := encodeKey(key)
		if err == nil {
			_ = os.WriteFile(filepath.Join(dir, "ca.pem"), certPEM, 0o644)
			_ = os.WriteFile(filepath.Join(dir, "ca-key.pem"), keyPEM, 0o600)
			// The old server certificate was signed by the previous CA.
			_ = os.Remove(filepath.Join(dir, "server.pem"))
		}
	}
	return cert, key, certPEM, nil
}

func loadOrCreateLeaf(dir string, ca *x509.Certificate, caKey *ecdsa.PrivateKey, ips []net.IP, names []string) (tls.Certificate, error) {
	if dir != "" {
		certPEM, err1 := os.ReadFile(filepath.Join(dir, "server.pem"))
		keyPEM, err2 := os.ReadFile(filepath.Join(dir, "server-key.pem"))
		if err1 == nil && err2 == nil {
			if pair, err := tls.X509KeyPair(certPEM, keyPEM); err == nil {
				if leaf, err := x509.ParseCertificate(pair.Certificate[0]); err == nil && leafUsable(leaf, ca, ips, names) {
					return pair, nil
				}
			}
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: "VRIME", Organization: []string{"VRIME"}},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(0, 0, 365),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     names,
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM, err := encodeKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	if dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "server.pem"), certPEM, 0o644)
		_ = os.WriteFile(filepath.Join(dir, "server-key.pem"), keyPEM, 0o600)
	}
	return tls.X509KeyPair(certPEM, keyPEM)
}

// leafUsable reports whether a stored server certificate can be reused: it
// must be signed by the current CA, not about to expire, and already cover
// every address and name we want to serve.
func leafUsable(leaf, ca *x509.Certificate, ips []net.IP, names []string) bool {
	if time.Now().After(leaf.NotAfter.AddDate(0, 0, -30)) || leaf.CheckSignatureFrom(ca) != nil {
		return false
	}
	for _, ip := range ips {
		if leaf.VerifyHostname(ip.String()) != nil {
			return false
		}
	}
	for _, n := range names {
		if leaf.VerifyHostname(n) != nil {
			return false
		}
	}
	return true
}

func parsePair(certPEM, keyPEM []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, nil, fmt.Errorf("invalid certificate PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, err
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return nil, nil, fmt.Errorf("invalid key PEM")
	}
	key, err := x509.ParseECPrivateKey(kb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func encodeKey(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), nil
}

func serial() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return n
}

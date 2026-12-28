package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func startDSM(dir string, handler http.Handler) {
	path := filepath.Join(dir, "podarr-tls.pem")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			log.Fatal(err)
		}
		serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if err != nil {
			log.Fatal(err)
		}
		host, _ := os.Hostname()
		cert := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "PodArr"}, DNSNames: []string{host, "localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(2, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		addrs, _ := net.InterfaceAddrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && (n.IP.IsPrivate() || n.IP.IsLoopback()) {
				cert.IPAddresses = append(cert.IPAddresses, n.IP)
			}
		}
		der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
		if err != nil {
			log.Fatal(err)
		}
		priv, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			log.Fatal(err)
		}
		data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
		data = append(data, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: priv})...)
		if err = writePrivateBytes(path, data); err != nil {
			log.Fatal(err)
		}
	}
	port := "18474"
	if data, err := os.ReadFile(filepath.Join(dir, "https-port")); err == nil {
		if n, e := strconv.Atoi(strings.TrimSpace(string(data))); e == nil && n > 1023 && n < 65536 {
			port = strconv.Itoa(n)
		}
	}
	srv := http.Server{Addr: ":" + port, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			ip := net.ParseIP(host)
			if !ip.IsPrivate() && !ip.IsLoopback() {
				http.Error(w, "Private network only", 403)
				return
			}
			handler.ServeHTTP(w, r)
		})}
	log.Fatal(srv.ListenAndServeTLS(path, path))
}

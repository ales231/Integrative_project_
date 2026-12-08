// Comando certificado: crea una CA de laboratorio y un certificado TLS para el
// equipo servidor (lo usan el chat y FastAPI). Ejemplo:
//
//	go run ./cmd/certificado -hosts localhost,127.0.0.1,192.168.1.10 -dir certs
//
// Copie solo certs/ca.pem al equipo cliente. Las claves privadas no se suben.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	hosts := flag.String("hosts", "", "nombres o IP del servidor, separados por comas")
	dir := flag.String("dir", "certs", "carpeta de salida")
	dias := flag.Int("dias", 90, "días de validez")
	flag.Parse()
	if err := crear(*hosts, *dir, *dias); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		os.Exit(1)
	}
}

func escribirPEM(ruta, tipo string, datos []byte, permiso os.FileMode) error {
	return os.WriteFile(ruta, pem.EncodeToMemory(&pem.Block{Type: tipo, Bytes: datos}), permiso)
}

func crear(hosts, dir string, dias int) error {
	if strings.TrimSpace(hosts) == "" {
		return errors.New("indique -hosts, por ejemplo -hosts localhost,127.0.0.1,192.168.1.10")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "ca.pem")); err == nil {
		return fmt.Errorf("ya existe %s/ca.pem: no se sobrescribe; use otra carpeta", dir)
	}
	inicio := time.Now().Add(-time.Minute)
	fin := inicio.Add(time.Duration(dias) * 24 * time.Hour)
	claveCA, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return err
	}
	plantillaCA := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{CommonName: "CA de laboratorio - Chat Grupo 10"}, NotBefore: inicio, NotAfter: fin,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	derCA, err := x509.CreateCertificate(rand.Reader, plantillaCA, plantillaCA, &claveCA.PublicKey, claveCA)
	if err != nil {
		return err
	}
	ca, _ := x509.ParseCertificate(derCA)
	claveSrv, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return err
	}
	plantilla := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano() + 1),
		Subject: pkix.Name{CommonName: "servidor del chat"}, NotBefore: inicio, NotAfter: fin,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	for _, h := range strings.Split(hosts, ",") {
		h = strings.TrimSpace(h)
		if ip := net.ParseIP(h); ip != nil {
			plantilla.IPAddresses = append(plantilla.IPAddresses, ip)
		} else if h != "" {
			plantilla.DNSNames = append(plantilla.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, plantilla, ca, &claveSrv.PublicKey, claveCA)
	if err != nil {
		return err
	}
	privCA, _ := x509.MarshalPKCS8PrivateKey(claveCA)
	privSrv, _ := x509.MarshalPKCS8PrivateKey(claveSrv)
	pasos := []error{
		escribirPEM(filepath.Join(dir, "ca.pem"), "CERTIFICATE", derCA, 0o644),
		escribirPEM(filepath.Join(dir, "ca-key.pem"), "PRIVATE KEY", privCA, 0o600),
		escribirPEM(filepath.Join(dir, "servidor.pem"), "CERTIFICATE", der, 0o644),
		escribirPEM(filepath.Join(dir, "servidor-key.pem"), "PRIVATE KEY", privSrv, 0o600),
	}
	if err := errors.Join(pasos...); err != nil {
		return err
	}
	fmt.Printf("Certificados creados en %s para: %s\n", dir, hosts)
	fmt.Println("Copie solo ca.pem al equipo cliente. No suba las claves (*-key.pem) a Git.")
	return nil
}

package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	if caFile := os.Getenv("AGORA_TLS_CA_FILE"); caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "healthcheck: CA unavailable")
			os.Exit(1)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			fmt.Fprintln(os.Stderr, "healthcheck: CA invalid")
			os.Exit(1)
		}
		transport.TLSClientConfig.RootCAs = pool
	} else {
		fmt.Fprintln(os.Stderr, "healthcheck: AGORA_TLS_CA_FILE required")
		os.Exit(1)
	}

	client := &http.Client{Transport: transport, Timeout: 4 * time.Second}
	response, err := client.Get("https://127.0.0.1:8443/v1/health")
	if err != nil {
		os.Exit(1)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}

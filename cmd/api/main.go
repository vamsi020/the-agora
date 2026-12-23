package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
)

var required = []string{
	"AGORA_API_DB_DSN",
	"AGORA_HMAC_SECRET",
	"AGORA_PAYLOAD_HMAC_SECRET",
	"AGORA_TLS_CERT_FILE",
	"AGORA_TLS_KEY_FILE",
}

func safeRequiredEnvironment(getenv func(string) string) []string {
	missing := make([]string, 0)
	for _, name := range required {
		value := strings.TrimSpace(getenv(name))
		if value == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

func main() {
	missing := safeRequiredEnvironment(os.Getenv)
	if len(missing) > 0 {
		log.Print("api configuration error: required environment variables missing")
		os.Exit(2)
	}
	for _, name := range []string{"AGORA_HMAC_SECRET", "AGORA_PAYLOAD_HMAC_SECRET"} {
		if len([]byte(strings.TrimSpace(os.Getenv(name)))) < 32 {
			log.Print("api configuration error: required secret is weak")
			os.Exit(2)
		}
	}
	certFile := os.Getenv("AGORA_TLS_CERT_FILE")
	keyFile := os.Getenv("AGORA_TLS_KEY_FILE")
	if _, err := os.Stat(certFile); err != nil {
		log.Print("api configuration error: TLS certificate file unavailable")
		os.Exit(2)
	}
	if _, err := os.Stat(keyFile); err != nil {
		log.Print("api configuration error: TLS key file unavailable")
		os.Exit(2)
	}
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Print("api configuration error: TLS certificate and key invalid")
		os.Exit(2)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "method_not_allowed"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"service":"api","status":"healthy"}`)
	})
	server := &http.Server{Addr: ":8443", Handler: mux, TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}}
	log.Print("api HTTPS listener starting")
	if err := server.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
		log.Print("api HTTPS listener stopped")
		os.Exit(1)
	}
}

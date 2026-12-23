package main

import (
	"log"
	"os"
	"strings"
	"time"
)

var required = []string{
	"AGORA_WORKER_DB_DSN",
	"AGORA_AI_BASE_URL",
	"AGORA_AI_API_KEY",
	"AGORA_AI_MODEL",
}

func missingRequired(getenv func(string) string) []string {
	missing := make([]string, 0)
	for _, name := range required {
		if strings.TrimSpace(getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

func main() {
	if missing := missingRequired(os.Getenv); len(missing) > 0 {
		log.Print("worker configuration error: required environment variables missing")
		os.Exit(2)
	}
	for _, name := range []string{"AGORA_AI_API_KEY", "AGORA_AI_MODEL", "AGORA_AI_BASE_URL", "AGORA_WORKER_DB_DSN"} {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			log.Print("worker configuration error: required value is empty")
			os.Exit(2)
		}
	}

	marker := "/tmp/agora-worker-live"
	if err := os.WriteFile(marker, []byte("scheduler-live\n"), 0o600); err != nil {
		log.Print("worker scheduler liveness marker unavailable")
		os.Exit(1)
	}
	log.Print("worker scheduler initialized: minute 0 of every UTC hour")
	for {
		now := time.Now().UTC()
		next := now.Truncate(time.Hour).Add(time.Hour)
		time.Sleep(time.Until(next))
		_ = os.WriteFile(marker, []byte("scheduler-live\n"), 0o600)
	}
}

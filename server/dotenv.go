package main

import (
	"bufio"
	"log"
	"os"
	"strings"
)

// loadDotEnv reads simple KEY=VALUE pairs from path (default ".env") into the
// process environment without overriding variables already set. Only the keys
// the server actually consumes are applied; VENICE_API_KEY stays here so the
// panel never has to store it.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		switch key {
		case "PUBLIC_URL", "LISTEN", "DEV_AUTO_LOGIN", "OWNER_PASSWORD", "VENICE_API_KEY":
			if _, exists := os.LookupEnv(key); !exists && val != "" {
				_ = os.Setenv(key, val)
			}
		}
	}
	if err := sc.Err(); err != nil {
		log.Printf(".env: %v", err)
	}
}

// applyEnvConfig makes PUBLIC_URL and LISTEN from the environment authoritative
// over config.json. The panel still edits the same fields; the env only wins on
// the next start, which is what deployment environments expect.
func applyEnvConfig(store *ConfigStore) {
	c := store.Get()
	changed := false
	if v := strings.TrimSpace(os.Getenv("PUBLIC_URL")); v != "" && v != c.PublicURL {
		c.PublicURL = v
		changed = true
	}
	listen := strings.TrimSpace(os.Getenv("LISTEN"))
	if listen != "" && listen != c.Listen {
		if err := store.SetListen(listen); err != nil {
			log.Printf("LISTEN from environment ignored: %v", err)
		}
	}
	if !changed {
		return
	}
	if err := store.Update(c); err != nil {
		log.Printf("PUBLIC_URL from environment ignored: %v", err)
		return
	}
	log.Printf("config from environment: public_url=%s", c.PublicURL)
}

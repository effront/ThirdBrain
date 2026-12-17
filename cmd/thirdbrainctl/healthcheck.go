package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

func runHealthcheck(addr string) {
	if addr == "" {
		addr = "http://localhost:8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(addr + "/livez")
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck failed: status %d\n", resp.StatusCode)
		os.Exit(1)
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"os"
	"strings"
	"time"
)

const STATE_FILE = "/var/log/waf/.go_last_ts"

type Header struct {
	Name  string `json:"Name"`
	Value string `json:"Value"`
}

type Request struct {
	ClientIP    string   `json:"ClientIP"`
	Country     string   `json:"Country"`
	URI         string   `json:"URI"`
	Method      string   `json:"Method"`
	HTTPVersion string   `json:"HTTPVersion"`
	Headers     []Header `json:"Headers"`
}

type SampleRequest struct {
	Request   Request   `json:"Request"`
	Weight    int       `json:"Weight"`
	Timestamp time.Time `json:"Timestamp"`
	Action    string    `json:"Action"`
	RuleName  string    `json:"RuleNameWithinRuleGroup"`
}

func loadState() time.Time {
	data, err := os.ReadFile(STATE_FILE)
	if err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(data)))
	return t
}

func saveState(t time.Time) {
	os.WriteFile(STATE_FILE, []byte(t.Format(time.RFC3339Nano)), 0644)
}

func getHeader(headers []Header, name string) string {
	for _, h := range headers {
		if strings.EqualFold(h.Name, name) { // case-insensitive
			return h.Value
		}
	}
	return "-"
}

func main() {
	jsonFile, err := os.Open("/var/log/waf/waf.json")
	if err != nil {
		log.Fatal(err)
	}
	defer jsonFile.Close()

	logfile, err := os.OpenFile("/var/log/waf/waf_requests.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0664)
	if err != nil {
		log.Fatal(err)
	}
	defer logfile.Close()

	lastTS := loadState()
	var latestTS time.Time

	decoder := json.NewDecoder(jsonFile)
	multi := io.MultiWriter(os.Stdout, logfile)

	for {
		// Generate request ID
		reqID := rand.Intn(99999)

		var sr SampleRequest
		err := decoder.Decode(&sr)
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println("Error: ", err)
			continue
		}

		if !sr.Timestamp.After(lastTS) {
			continue
		}

		// fmt.Fprintf(multi, "\n[%05d] Time: %s\n", reqID, sr.Timestamp)
		// fmt.Fprintf(multi, "[%05d] Source IP: %s | Country: %s | Action: %s\n", reqID, sr.Request.ClientIP, sr.Request.Country, sr.Action)
		// fmt.Fprintf(multi, "[%05d] Method: %s\t URI: %-20s\n", reqID, sr.Request.Method, sr.Request.URI)
		// fmt.Fprintf(multi, "[%05d] RuleName: %s\n", reqID, sr.RuleName)

		ua := getHeader(sr.Request.Headers, "User-Agent")
		host := getHeader(sr.Request.Headers, "Host")

		fmt.Fprintf(multi, "\n[%05d] Time: %s\n", reqID, sr.Timestamp)
		fmt.Fprintf(multi, "[%05d] Source IP: %s | Country: %s | Action: %s\n", reqID, sr.Request.ClientIP, sr.Request.Country, sr.Action)
		fmt.Fprintf(multi, "[%05d] Host: %s | Method: %s | URI: %s\n", reqID, host, sr.Request.Method, sr.Request.URI)
		fmt.Fprintf(multi, "[%05d] User-Agent: %s\n", reqID, ua)
		fmt.Fprintf(multi, "[%05d] RuleName: %s\n", reqID, sr.RuleName)

		if sr.Timestamp.After(latestTS) {
			latestTS = sr.Timestamp
		}
	}

	if !latestTS.IsZero() {
		saveState(latestTS)
	}
}

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/fiatjaf/khatru"
	"github.com/nbd-wtf/go-nostr"
	"github.com/spf13/afero"
)

var (
	pool   = nostr.NewSimplePool(context.Background(), nostr.WithPenaltyBox())
	config = loadConfig()
	fs     afero.Fs
)

func main() {
	importFlag := flag.Bool("import", false, "Run the importNotes function after initializing relays")
	flag.Parse()

	nostr.InfoLogger = log.New(io.Discard, "", 0)
	slog.SetLogLoggerLevel(getLogLevelFromConfig())
	green := "\033[32m"
	reset := "\033[0m"
	fmt.Println(green + art + reset)
	log.Println("🚀 HAVEN", config.RelayVersion, "is booting up")
	fs = afero.NewOsFs()
	if err := fs.MkdirAll(config.BlossomPath, 0755); err != nil {
		log.Fatal("🚫 error creating blossom path:", err)
	}

	initRelays()

	go func() {
		ensureImportRelays()
		refreshTrustNetwork()

		if *importFlag {
			log.Println("📦 importing notes")
			importOwnerNotes()
			importTaggedNotes()
			return
		}

		go subscribeInboxAndChat()
		go backupDatabase()
	}()

	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("templates/static"))))
	http.HandleFunc("/api/stats", handleStats)
	http.HandleFunc("/api/events/", handleEvents)
	http.HandleFunc("/dashboard", handleDashboard)
	http.HandleFunc("/", dynamicRelayHandler)

	addr := fmt.Sprintf("%s:%d", config.RelayBindAddress, config.RelayPort)

	log.Printf("🔗 listening at %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal("🚫 error starting server:", err)
	}
}

func dynamicRelayHandler(w http.ResponseWriter, r *http.Request) {
	var relay *khatru.Relay
	relayType := r.URL.Path

	if relayType == "" {
		relay = outboxRelay
	} else if relayType == "/private" {
		relay = privateRelay
	} else if relayType == "/chat" {
		relay = chatRelay
	} else if relayType == "/inbox" {
		relay = inboxRelay
	} else {
		relay = outboxRelay
	}

	relay.ServeHTTP(w, r)
}

func handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	tmpl, err := template.ParseFiles("templates/dashboard.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	err = tmpl.Execute(w, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func getLogLevelFromConfig() slog.Level {
	switch config.LogLevel {
	case "DEBUG":
		return slog.LevelDebug
	case "INFO":
		return slog.LevelInfo
	case "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo // Default level
	}
}

type KindStats struct {
	Kind  int    `json:"kind"`
	Count int64  `json:"count"`
	DB    string `json:"db"`
}

type StatsResponse struct {
	Stats []KindStats `json:"stats"`
	Total int64       `json:"total"`
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ctx := context.Background()
	var allStats []KindStats
	var total int64

	databases := map[string]DBBackend{
		"private": privateDB,
		"chat":    chatDB,
		"outbox":  outboxDB,
		"inbox":   inboxDB,
	}

	kindMap := make(map[int]map[string]int64)

	for dbName, db := range databases {
		events, err := db.QueryEvents(ctx, nostr.Filter{})
		if err != nil {
			slog.Error("Error querying events", "db", dbName, "error", err)
			continue
		}

		for event := range events {
			if _, exists := kindMap[event.Kind]; !exists {
				kindMap[event.Kind] = make(map[string]int64)
			}
			kindMap[event.Kind][dbName]++
			total++
		}
	}

	for kind, dbCounts := range kindMap {
		for dbName, count := range dbCounts {
			allStats = append(allStats, KindStats{
				Kind:  kind,
				Count: count,
				DB:    dbName,
			})
		}
	}

	response := StatsResponse{
		Stats: allStats,
		Total: total,
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		slog.Error("Error encoding stats response", "error", err)
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func handleEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 4 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}

	kindStr := pathParts[3]
	dbName := r.URL.Query().Get("db")

	kind, err := strconv.Atoi(kindStr)
	if err != nil {
		http.Error(w, "Invalid kind", http.StatusBadRequest)
		return
	}

	ctx := context.Background()
	var db DBBackend

	switch dbName {
	case "private":
		db = privateDB
	case "chat":
		db = chatDB
	case "outbox":
		db = outboxDB
	case "inbox":
		db = inboxDB
	default:
		http.Error(w, "Invalid db parameter", http.StatusBadRequest)
		return
	}

	filter := nostr.Filter{
		Kinds: []int{kind},
	}

	events, err := db.QueryEvents(ctx, filter)
	if err != nil {
		slog.Error("Error querying events", "error", err)
		http.Error(w, "Failed to query events", http.StatusInternalServerError)
		return
	}

	var eventList []*nostr.Event
	for event := range events {
		eventList = append(eventList, event)
	}

	if err := json.NewEncoder(w).Encode(eventList); err != nil {
		slog.Error("Error encoding events response", "error", err)
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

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
	InitBlastrTransport()

	go func() {
		ensureImportRelays(*importFlag)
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
	http.HandleFunc("/api/media", handleMediaList)
	http.HandleFunc("/api/media/", handleMediaDelete)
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
	} else if relayType == "/groups" {
		relay = groupsRelay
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
		"groups":  groupsDB,
		"outbox":  outboxDB,
		"inbox":   inboxDB,
	}

	kindMap := make(map[int]map[string]int64)

	for dbName, db := range databases {
		dbTotal, countErr := db.CountEvents(ctx, nostr.Filter{})
		if countErr != nil {
			slog.Error("Error counting events", "db", dbName, "error", countErr)
		} else {
			total += dbTotal
		}

		events, err := db.QueryEvents(ctx, nostr.Filter{})
		if err != nil {
			slog.Error("Error querying events", "db", dbName, "error", err)
			continue
		}

		var queriedCount int64
		for event := range events {
			if _, exists := kindMap[event.Kind]; !exists {
				kindMap[event.Kind] = make(map[string]int64)
			}
			kindMap[event.Kind][dbName]++
			queriedCount++
		}

		// QueryEvents() is backend-limited by default for empty filters; keep a
		// query-based fallback only when CountEvents() fails.
		if countErr != nil {
			total += queriedCount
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
	case "groups":
		db = groupsDB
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

type MediaFile struct {
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	Uploaded  int64  `json:"uploaded"`
	PubKey    string `json:"pubkey"`
}

type MediaListResponse struct {
	Files []MediaFile `json:"files"`
	Total int         `json:"total"`
}

func handleMediaList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ctx := context.Background()
	
	// Query all blossom metadata events (kind 24242)
	filter := nostr.Filter{
		Kinds: []int{24242},
	}

	events, err := blossomDB.QueryEvents(ctx, filter)
	if err != nil {
		slog.Error("Error querying blossom events", "error", err)
		http.Error(w, "Failed to query media files", http.StatusInternalServerError)
		return
	}

	var mediaFiles []MediaFile
	for event := range events {
		sha256Tag := event.Tags.GetFirst([]string{"x", ""})
		if sha256Tag == nil || len(*sha256Tag) < 2 {
			continue
		}

		var size int64
		sizeTag := event.Tags.GetFirst([]string{"size", ""})
		if sizeTag != nil && len(*sizeTag) > 1 {
			size, _ = strconv.ParseInt((*sizeTag)[1], 10, 64)
		}

		mediaType := "application/octet-stream"
		typeTag := event.Tags.GetFirst([]string{"m", ""})
		if typeTag != nil && len(*typeTag) > 1 {
			mediaType = (*typeTag)[1]
		}

		url := ""
		urlTag := event.Tags.GetFirst([]string{"url", ""})
		if urlTag != nil && len(*urlTag) > 1 {
			url = (*urlTag)[1]
		}

		mediaFiles = append(mediaFiles, MediaFile{
			SHA256:   (*sha256Tag)[1],
			Size:     size,
			Type:     mediaType,
			URL:      url,
			Uploaded: int64(event.CreatedAt),
			PubKey:   event.PubKey,
		})
	}

	response := MediaListResponse{
		Files: mediaFiles,
		Total: len(mediaFiles),
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		slog.Error("Error encoding media list response", "error", err)
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

func handleMediaDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "DELETE")

	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 4 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}

	sha256 := pathParts[3]

	// Delete the file from filesystem
	err := fs.Remove(config.BlossomPath + "/" + sha256)
	if err != nil {
		slog.Error("Failed to delete blob file", "sha256", sha256, "error", err)
		http.Error(w, "Failed to delete file", http.StatusInternalServerError)
		return
	}

	// Delete metadata events from blossomDB
	ctx := context.Background()
	filter := nostr.Filter{
		Kinds: []int{24242},
		Tags: nostr.TagMap{
			"x": []string{sha256},
		},
	}

	events, err := blossomDB.QueryEvents(ctx, filter)
	if err != nil {
		slog.Error("Error querying blossom events for deletion", "error", err)
	} else {
		for event := range events {
			if err := blossomDB.DeleteEvent(ctx, event); err != nil {
				slog.Error("Failed to delete blossom metadata event", "error", err)
			}
		}
	}

	slog.Info("Media file deleted successfully", "sha256", sha256)
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "sha256": sha256})
}

package main

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// RelayIPInfo caches DNS lookup results for relays
type RelayIPInfo struct {
	IsIPv6Only bool
	HasIPv4    bool
	HasIPv6    bool
	LastCheck  time.Time
}

var (
	// Cache for relay IP information (avoid repeated DNS lookups)
	relayIPCache     = make(map[string]*RelayIPInfo)
	relayIPCacheLock sync.RWMutex
	// Cache TTL: 1 hour
	relayIPCacheTTL = time.Hour

	// Cache for relay connections with custom TLS settings
	blastrRelayCache     = make(map[string]*nostr.Relay)
	blastrRelayCacheLock sync.RWMutex

	// Global TLS config for blastr connections
	blastrTLSConfig *tls.Config
)

// InitBlastrTransport initializes the blastr transport with custom settings
// This should be called after config is loaded
func InitBlastrTransport() {
	blastrTLSConfig = &tls.Config{
		InsecureSkipVerify: config.BlastrInsecureSkipVerify,
	}

	// Log configuration
	log.Println("========================================")
	log.Println("  Blastr Configuration")
	log.Println("========================================")
	
	if config.UseNativeTorProxy {
		log.Println("🧅 Blastr: Using Start9 Native Tor SOCKS proxy for outbound")
		if config.TorProxyAddress != "" {
			log.Printf("🧅 Blastr: Proxy address: %s", config.TorProxyAddress)
		}
	} else {
		log.Println("🧅 Blastr: Using Haven's built-in Tor for outbound")
	}
	
	if config.BlastrInsecureSkipVerify {
		log.Println("⚠️  Blastr: TLS certificate verification DISABLED (insecure)")
	}
	if config.BlastrForceIPv6 {
		log.Println("🌐 Blastr: IPv6-only mode ENABLED")
	}
	log.Printf("📡 Blastr: Timeout %ds (IPv4), %ds (IPv6), Max retries: %d",
		config.BlastrTimeoutSeconds, config.BlastrIPv6TimeoutSeconds, config.BlastrMaxRetries)
	log.Printf("📡 Blastr: %d relays configured", len(config.BlastrRelays))
	log.Println("========================================")
}

// extractHost extracts hostname from relay URL
func extractHost(relayURL string) string {
	parsed, err := url.Parse(relayURL)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

// lookupRelayIP performs DNS lookup and caches results
func lookupRelayIP(relayURL string) *RelayIPInfo {
	host := extractHost(relayURL)
	if host == "" {
		return nil
	}

	// Check cache first
	relayIPCacheLock.RLock()
	if cached, exists := relayIPCache[host]; exists {
		if time.Since(cached.LastCheck) < relayIPCacheTTL {
			relayIPCacheLock.RUnlock()
			return cached
		}
	}
	relayIPCacheLock.RUnlock()

	// Perform DNS lookup
	ips, err := net.LookupIP(host)
	if err != nil {
		log.Printf("⚠️  DNS lookup failed for %s: %v", host, err)
		return nil
	}

	info := &RelayIPInfo{
		LastCheck: time.Now(),
	}

	for _, ip := range ips {
		if ip.To4() != nil {
			info.HasIPv4 = true
		} else if ip.To16() != nil {
			info.HasIPv6 = true
		}
	}

	info.IsIPv6Only = info.HasIPv6 && !info.HasIPv4

	// Update cache
	relayIPCacheLock.Lock()
	relayIPCache[host] = info
	relayIPCacheLock.Unlock()

	// Log relay type
	if info.IsIPv6Only {
		log.Printf("📡 Relay %s: IPv6-only", relayURL)
	} else if info.HasIPv6 && info.HasIPv4 {
		log.Printf("📡 Relay %s: Dual-stack (IPv4+IPv6)", relayURL)
	} else if info.HasIPv4 {
		log.Printf("📡 Relay %s: IPv4-only", relayURL)
	}

	return info
}

// isIPv6OnlyRelay checks if a relay URL resolves to IPv6 only
func isIPv6OnlyRelay(relayURL string) bool {
	info := lookupRelayIP(relayURL)
	if info == nil {
		return false
	}
	return info.IsIPv6Only
}

// getTimeoutForRelay returns appropriate timeout based on relay type
func getTimeoutForRelay(relayURL string) time.Duration {
	if config.BlastrForceIPv6 || isIPv6OnlyRelay(relayURL) {
		return time.Duration(config.BlastrIPv6TimeoutSeconds) * time.Second
	}
	return time.Duration(config.BlastrTimeoutSeconds) * time.Second
}

// getBlastrRelay gets or creates a relay connection with custom TLS settings
func getBlastrRelay(ctx context.Context, relayURL string) (*nostr.Relay, error) {
	normalizedURL := nostr.NormalizeURL(relayURL)

	// Check cache first
	blastrRelayCacheLock.RLock()
	if relay, exists := blastrRelayCache[normalizedURL]; exists && relay.IsConnected() {
		blastrRelayCacheLock.RUnlock()
		return relay, nil
	}
	blastrRelayCacheLock.RUnlock()

	// Create new relay with custom TLS config
	blastrRelayCacheLock.Lock()
	defer blastrRelayCacheLock.Unlock()

	// Double-check after acquiring write lock
	if relay, exists := blastrRelayCache[normalizedURL]; exists && relay.IsConnected() {
		return relay, nil
	}

	// Create new relay
	relay := nostr.NewRelay(context.Background(), relayURL)
	
	// Connect with custom TLS config
	err := relay.ConnectWithTLS(ctx, blastrTLSConfig)
	if err != nil {
		return nil, err
	}

	// Log connection info
	logConnectionType(relayURL)

	// Cache the relay
	blastrRelayCache[normalizedURL] = relay

	return relay, nil
}

// logConnectionType logs the connection protocol for debugging
func logConnectionType(relayURL string) {
	info := lookupRelayIP(relayURL)
	if info == nil {
		return
	}

	if config.BlastrForceIPv6 {
		log.Printf("🌐 [IPv6-forced] Connected to %s", relayURL)
	} else if info.IsIPv6Only {
		log.Printf("🌐 [IPv6] Connected to %s (IPv6-only relay)", relayURL)
	} else if info.HasIPv6 && info.HasIPv4 {
		log.Printf("🌐 [Dual-stack] Connected to %s", relayURL)
	} else {
		log.Printf("🌐 [IPv4] Connected to %s", relayURL)
	}
}

// publishToRelay attempts to publish an event to a single relay with retries
func publishToRelay(ev *nostr.Event, relayURL string, maxRetries int) bool {
	baseTimeout := getTimeoutForRelay(relayURL)

	for attempt := 1; attempt <= maxRetries; attempt++ {
		// Progressive timeout: multiply by attempt number
		timeout := baseTimeout * time.Duration(attempt)
		ctx, cancel := context.WithTimeout(context.Background(), timeout)

		// Use custom relay connection with TLS settings
		relay, err := getBlastrRelay(ctx, relayURL)
		if err != nil {
			cancel()

			// Invalidate cache on connection failure
			blastrRelayCacheLock.Lock()
			delete(blastrRelayCache, nostr.NormalizeURL(relayURL))
			blastrRelayCacheLock.Unlock()

			if attempt < maxRetries {
				log.Printf("⏳ [%s] retry %d/%d - connection failed: %v",
					relayURL, attempt, maxRetries, err)
				// Exponential backoff: 1s, 2s, 4s...
				time.Sleep(time.Second * time.Duration(1<<(attempt-1)))
				continue
			}
			log.Printf("🚫 [%s] failed to connect after %d attempts: %v",
				relayURL, maxRetries, err)
			return false
		}

		if err := relay.Publish(ctx, *ev); err != nil {
			cancel()
			if attempt < maxRetries {
				log.Printf("⏳ [%s] retry %d/%d - publish failed: %v",
					relayURL, attempt, maxRetries, err)
				time.Sleep(time.Second * time.Duration(1<<(attempt-1)))
				continue
			}
			log.Printf("🚫 [%s] failed to publish after %d attempts: %v",
				relayURL, maxRetries, err)
			return false
		}

		cancel()
		if attempt > 1 {
			log.Printf("✅ [%s] published successfully (attempt %d)", relayURL, attempt)
		}
		return true
	}

	return false
}

// blast publishes an event to all configured Blastr relays concurrently
func blast(ev *nostr.Event) {
	if len(config.BlastrRelays) == 0 {
		log.Println("⚠️  No Blastr relays configured, skipping broadcast")
		return
	}

	var wg sync.WaitGroup
	var successCount int64
	var failedRelays []string
	var failedRelaysMutex sync.Mutex

	startTime := time.Now()

	for _, relayURL := range config.BlastrRelays {
		wg.Add(1)
		go func(url string) {
			defer wg.Done()

			if publishToRelay(ev, url, config.BlastrMaxRetries) {
				atomic.AddInt64(&successCount, 1)
			} else {
				failedRelaysMutex.Lock()
				failedRelays = append(failedRelays, url)
				failedRelaysMutex.Unlock()
			}
		}(relayURL)
	}

	wg.Wait()
	elapsed := time.Since(startTime)

	// Log results
	total := len(config.BlastrRelays)
	success := int(successCount)

	if success == total {
		log.Printf("🔫 blasted %s to %d/%d relays (%.2fs)",
			ev.ID[:8], success, total, elapsed.Seconds())
	} else if success > 0 {
		log.Printf("🔫 blasted %s to %d/%d relays (%.2fs) - failed: %v",
			ev.ID[:8], success, total, elapsed.Seconds(), failedRelays)
	} else {
		log.Printf("🚫 failed to blast %s to any relay (%.2fs) - all failed: %v",
			ev.ID[:8], elapsed.Seconds(), failedRelays)
	}
}

// CloseBlastrRelays closes all cached blastr relay connections
func CloseBlastrRelays() {
	blastrRelayCacheLock.Lock()
	defer blastrRelayCacheLock.Unlock()

	for url, relay := range blastrRelayCache {
		if relay != nil {
			relay.Close()
			log.Printf("🔌 Closed blastr relay connection: %s", url)
		}
	}
	blastrRelayCache = make(map[string]*nostr.Relay)
}

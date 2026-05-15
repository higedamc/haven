package main

import (
	"encoding/json"
	"log"
)

var (
	privateRelayLimits PrivateRelayLimits
	chatRelayLimits    ChatRelayLimits
	groupsRelayLimits  GroupsRelayLimits
	inboxRelayLimits   InboxRelayLimits
	outboxRelayLimits  OutboxRelayLimits
)

type PrivateRelayLimits struct {
	EventIPLimiterTokensPerInterval        int
	EventIPLimiterInterval                 int
	EventIPLimiterMaxTokens                int
	AllowEmptyFilters                      bool
	AllowComplexFilters                    bool
	ConnectionRateLimiterTokensPerInterval int
	ConnectionRateLimiterInterval          int
	ConnectionRateLimiterMaxTokens         int
	MaxEventSize                           int
	MaxLongFormContentSize                 int
	EnableKindSpecificLimits               bool
}

type ChatRelayLimits struct {
	EventIPLimiterTokensPerInterval        int
	EventIPLimiterInterval                 int
	EventIPLimiterMaxTokens                int
	AllowEmptyFilters                      bool
	AllowComplexFilters                    bool
	ConnectionRateLimiterTokensPerInterval int
	ConnectionRateLimiterInterval          int
	ConnectionRateLimiterMaxTokens         int
	MaxEventSize                           int
	MaxLongFormContentSize                 int
	EnableKindSpecificLimits               bool
}

type GroupsRelayLimits struct {
	EventIPLimiterTokensPerInterval        int
	EventIPLimiterInterval                 int
	EventIPLimiterMaxTokens                int
	AllowEmptyFilters                      bool
	AllowComplexFilters                    bool
	ConnectionRateLimiterTokensPerInterval int
	ConnectionRateLimiterInterval          int
	ConnectionRateLimiterMaxTokens         int
	MaxEventSize                           int
	MaxLongFormContentSize                 int
	EnableKindSpecificLimits               bool
}

type InboxRelayLimits struct {
	EventIPLimiterTokensPerInterval        int
	EventIPLimiterInterval                 int
	EventIPLimiterMaxTokens                int
	AllowEmptyFilters                      bool
	AllowComplexFilters                    bool
	ConnectionRateLimiterTokensPerInterval int
	ConnectionRateLimiterInterval          int
	ConnectionRateLimiterMaxTokens         int
	MaxEventSize                           int
	MaxLongFormContentSize                 int
	EnableKindSpecificLimits               bool
}

type OutboxRelayLimits struct {
	EventIPLimiterTokensPerInterval        int
	EventIPLimiterInterval                 int
	EventIPLimiterMaxTokens                int
	AllowEmptyFilters                      bool
	AllowComplexFilters                    bool
	ConnectionRateLimiterTokensPerInterval int
	ConnectionRateLimiterInterval          int
	ConnectionRateLimiterMaxTokens         int
	MaxEventSize                           int
	MaxLongFormContentSize                 int
	EnableKindSpecificLimits               bool
}

func initRelayLimits() {
	privateRelayLimits = PrivateRelayLimits{
		EventIPLimiterTokensPerInterval:        getEnvInt("PRIVATE_RELAY_EVENT_IP_LIMITER_TOKENS_PER_INTERVAL", 50),
		EventIPLimiterInterval:                 getEnvInt("PRIVATE_RELAY_EVENT_IP_LIMITER_INTERVAL", 1),
		EventIPLimiterMaxTokens:                getEnvInt("PRIVATE_RELAY_EVENT_IP_LIMITER_MAX_TOKENS", 100),
		AllowEmptyFilters:                      getEnvBool("PRIVATE_RELAY_ALLOW_EMPTY_FILTERS", true),
		AllowComplexFilters:                    getEnvBool("PRIVATE_RELAY_ALLOW_COMPLEX_FILTERS", true),
		ConnectionRateLimiterTokensPerInterval: getEnvInt("PRIVATE_RELAY_CONNECTION_RATE_LIMITER_TOKENS_PER_INTERVAL", 3),
		ConnectionRateLimiterInterval:          getEnvInt("PRIVATE_RELAY_CONNECTION_RATE_LIMITER_INTERVAL", 5),
		ConnectionRateLimiterMaxTokens:         getEnvInt("PRIVATE_RELAY_CONNECTION_RATE_LIMITER_MAX_TOKENS", 9),
		MaxEventSize:                           getEnvInt("PRIVATE_RELAY_MAX_EVENT_SIZE", 131072),            // 128KB
		MaxLongFormContentSize:                 getEnvInt("PRIVATE_RELAY_MAX_LONG_FORM_SIZE", 1048576),       // 1MB
		EnableKindSpecificLimits:               getEnvBool("PRIVATE_RELAY_ENABLE_KIND_SPECIFIC_LIMITS", true),
	}

	chatRelayLimits = ChatRelayLimits{
		EventIPLimiterTokensPerInterval:        getEnvInt("CHAT_RELAY_EVENT_IP_LIMITER_TOKENS_PER_INTERVAL", 50),
		EventIPLimiterInterval:                 getEnvInt("CHAT_RELAY_EVENT_IP_LIMITER_INTERVAL", 1),
		EventIPLimiterMaxTokens:                getEnvInt("CHAT_RELAY_EVENT_IP_LIMITER_MAX_TOKENS", 100),
		AllowEmptyFilters:                      getEnvBool("CHAT_RELAY_ALLOW_EMPTY_FILTERS", false),
		AllowComplexFilters:                    getEnvBool("CHAT_RELAY_ALLOW_COMPLEX_FILTERS", false),
		ConnectionRateLimiterTokensPerInterval: getEnvInt("CHAT_RELAY_CONNECTION_RATE_LIMITER_TOKENS_PER_INTERVAL", 3),
		ConnectionRateLimiterInterval:          getEnvInt("CHAT_RELAY_CONNECTION_RATE_LIMITER_INTERVAL", 3),
		ConnectionRateLimiterMaxTokens:         getEnvInt("CHAT_RELAY_CONNECTION_RATE_LIMITER_MAX_TOKENS", 9),
		MaxEventSize:                           getEnvInt("CHAT_RELAY_MAX_EVENT_SIZE", 131072),            // 128KB
		MaxLongFormContentSize:                 getEnvInt("CHAT_RELAY_MAX_LONG_FORM_SIZE", 1048576),       // 1MB
		EnableKindSpecificLimits:               getEnvBool("CHAT_RELAY_ENABLE_KIND_SPECIFIC_LIMITS", false), // Chat doesn't need long-form
	}

	groupsRelayLimits = GroupsRelayLimits{
		EventIPLimiterTokensPerInterval:        getEnvInt("GROUPS_RELAY_EVENT_IP_LIMITER_TOKENS_PER_INTERVAL", 50),
		EventIPLimiterInterval:                 getEnvInt("GROUPS_RELAY_EVENT_IP_LIMITER_INTERVAL", 1),
		EventIPLimiterMaxTokens:                getEnvInt("GROUPS_RELAY_EVENT_IP_LIMITER_MAX_TOKENS", 100),
		AllowEmptyFilters:                      getEnvBool("GROUPS_RELAY_ALLOW_EMPTY_FILTERS", false),
		AllowComplexFilters:                    getEnvBool("GROUPS_RELAY_ALLOW_COMPLEX_FILTERS", false),
		ConnectionRateLimiterTokensPerInterval: getEnvInt("GROUPS_RELAY_CONNECTION_RATE_LIMITER_TOKENS_PER_INTERVAL", 3),
		ConnectionRateLimiterInterval:          getEnvInt("GROUPS_RELAY_CONNECTION_RATE_LIMITER_INTERVAL", 3),
		ConnectionRateLimiterMaxTokens:         getEnvInt("GROUPS_RELAY_CONNECTION_RATE_LIMITER_MAX_TOKENS", 9),
		MaxEventSize:                           getEnvInt("GROUPS_RELAY_MAX_EVENT_SIZE", 131072),
		MaxLongFormContentSize:                 getEnvInt("GROUPS_RELAY_MAX_LONG_FORM_SIZE", 1048576),
		EnableKindSpecificLimits:               getEnvBool("GROUPS_RELAY_ENABLE_KIND_SPECIFIC_LIMITS", true),
	}

	inboxRelayLimits = InboxRelayLimits{
		EventIPLimiterTokensPerInterval:        getEnvInt("INBOX_RELAY_EVENT_IP_LIMITER_TOKENS_PER_INTERVAL", 10),
		EventIPLimiterInterval:                 getEnvInt("INBOX_RELAY_EVENT_IP_LIMITER_INTERVAL", 1),
		EventIPLimiterMaxTokens:                getEnvInt("INBOX_RELAY_EVENT_IP_LIMITER_MAX_TOKENS", 20),
		AllowEmptyFilters:                      getEnvBool("INBOX_RELAY_ALLOW_EMPTY_FILTERS", false),
		AllowComplexFilters:                    getEnvBool("INBOX_RELAY_ALLOW_COMPLEX_FILTERS", false),
		ConnectionRateLimiterTokensPerInterval: getEnvInt("INBOX_RELAY_CONNECTION_RATE_LIMITER_TOKENS_PER_INTERVAL", 3),
		ConnectionRateLimiterInterval:          getEnvInt("INBOX_RELAY_CONNECTION_RATE_LIMITER_INTERVAL", 1),
		ConnectionRateLimiterMaxTokens:         getEnvInt("INBOX_RELAY_CONNECTION_RATE_LIMITER_MAX_TOKENS", 9),
		MaxEventSize:                           getEnvInt("INBOX_RELAY_MAX_EVENT_SIZE", 131072),            // 128KB
		MaxLongFormContentSize:                 getEnvInt("INBOX_RELAY_MAX_LONG_FORM_SIZE", 1048576),       // 1MB
		EnableKindSpecificLimits:               getEnvBool("INBOX_RELAY_ENABLE_KIND_SPECIFIC_LIMITS", true),
	}

	outboxRelayLimits = OutboxRelayLimits{
		EventIPLimiterTokensPerInterval:        getEnvInt("OUTBOX_RELAY_EVENT_IP_LIMITER_TOKENS_PER_INTERVAL", 10),
		EventIPLimiterInterval:                 getEnvInt("OUTBOX_RELAY_EVENT_IP_LIMITER_INTERVAL", 60),
		EventIPLimiterMaxTokens:                getEnvInt("OUTBOX_RELAY_EVENT_IP_LIMITER_MAX_TOKENS", 100),
		AllowEmptyFilters:                      getEnvBool("OUTBOX_RELAY_ALLOW_EMPTY_FILTERS", false),
		AllowComplexFilters:                    getEnvBool("OUTBOX_RELAY_ALLOW_COMPLEX_FILTERS", false),
		ConnectionRateLimiterTokensPerInterval: getEnvInt("OUTBOX_RELAY_CONNECTION_RATE_LIMITER_TOKENS_PER_INTERVAL", 3),
		ConnectionRateLimiterInterval:          getEnvInt("OUTBOX_RELAY_CONNECTION_RATE_LIMITER_INTERVAL", 1),
		ConnectionRateLimiterMaxTokens:         getEnvInt("OUTBOX_RELAY_CONNECTION_RATE_LIMITER_MAX_TOKENS", 9),
		MaxEventSize:                           getEnvInt("OUTBOX_RELAY_MAX_EVENT_SIZE", 131072),            // 128KB
		MaxLongFormContentSize:                 getEnvInt("OUTBOX_RELAY_MAX_LONG_FORM_SIZE", 1048576),       // 1MB
		EnableKindSpecificLimits:               getEnvBool("OUTBOX_RELAY_ENABLE_KIND_SPECIFIC_LIMITS", true),
	}

	prettyPrintLimits("Private relay limits", privateRelayLimits)
	prettyPrintLimits("Chat relay limits", chatRelayLimits)
	prettyPrintLimits("Groups relay limits", groupsRelayLimits)
	prettyPrintLimits("Inbox relay limits", inboxRelayLimits)
	prettyPrintLimits("Outbox relay limits", outboxRelayLimits)
}

func prettyPrintLimits(label string, value interface{}) {
	b, _ := json.MarshalIndent(value, "", "  ")
	log.Printf("🚧 %s:\n%s\n", label, string(b))
}

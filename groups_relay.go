package main

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fiatjaf/khatru"
	"github.com/fiatjaf/khatru/policies"
	"github.com/fiatjaf/relay29"
	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
	"github.com/nbd-wtf/go-nostr/nip29"
)

var (
	groupsRelay      *khatru.Relay
	groupsRelayState *relay29.State
	groupsDB         = newDBBackend("db/groups")
)

var (
	groupsRelayAdminRole     = &nip29.Role{Name: "admin", Description: "group administrator"}
	groupsRelayModeratorRole = &nip29.Role{Name: "moderator", Description: "moderator"}
)

type groupsKhatruRelayAdapter struct {
	inner *khatru.Relay
}

func (a *groupsKhatruRelayAdapter) BroadcastEvent(ev *nostr.Event) {
	a.inner.BroadcastEvent(ev)
}

func (a *groupsKhatruRelayAdapter) AddEvent(ctx context.Context, ev *nostr.Event) (bool, error) {
	return a.inner.AddEvent(ctx, ev)
}

func parseGroupsRelaySecretKey(s string) (string, error) {
	s = strings.TrimSpace(s)
	if nostr.IsValid32ByteHex(s) {
		return s, nil
	}
	prefix, val, err := nip19.Decode(s)
	if err != nil {
		return "", err
	}
	if prefix != "nsec" {
		return "", fmt.Errorf("expected nsec bech32")
	}
	sk, ok := val.(string)
	if !ok || !nostr.IsValid32ByteHex(sk) {
		return "", fmt.Errorf("invalid nsec payload")
	}
	return sk, nil
}

func loadGroupsRelaySecretKey() string {
	if env := strings.TrimSpace(os.Getenv("GROUPS_RELAY_NSEC")); env != "" {
		sk, err := parseGroupsRelaySecretKey(env)
		if err != nil {
			log.Fatal("invalid GROUPS_RELAY_NSEC: ", err)
		}
		return sk
	}

	path := getEnvString("GROUPS_RELAY_SECRET_PATH", filepath.Join("db", "groups_relay_secret.hex"))
	if data, err := os.ReadFile(path); err == nil {
		sk, err := parseGroupsRelaySecretKey(string(data))
		if err != nil {
			log.Fatal("invalid groups relay secret file ", path, ": ", err)
		}
		return sk
	}

	sk := nostr.GeneratePrivateKey()
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte(sk+"\n"), 0600); err != nil {
		log.Fatal(err)
	}
	slog.Info("generated NIP-29 groups relay signing key", "path", path)
	return sk
}

func havenGroupsAllowAction(_ context.Context, _ nip29.Group, role *nip29.Role, action relay29.Action) bool {
	if role == nil {
		return false
	}
	switch role.Name {
	case groupsRelayAdminRole.Name:
		return true
	case groupsRelayModeratorRole.Name:
		switch action.(type) {
		case relay29.RemoveUser, relay29.DeleteEvent:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func groupsRelayRejectEventSize(ctx context.Context, event *nostr.Event) (bool, string) {
	eventJSON, _ := event.MarshalJSON()
	eventSize := len(eventJSON)
	maxSize := getMaxEventSizeForKind(
		event.Kind,
		groupsRelayLimits.MaxEventSize,
		groupsRelayLimits.MaxLongFormContentSize,
		groupsRelayLimits.EnableKindSpecificLimits,
	)
	if eventSize > maxSize {
		return true, fmt.Sprintf("error: content is too large: %d, max is %d (kind %d)", eventSize, maxSize, event.Kind)
	}
	return false, ""
}

func groupsRelayRejectCreateGroupPolicy(ctx context.Context, event *nostr.Event) (bool, string) {
	if event.Kind != nostr.KindSimpleGroupCreateGroup {
		return false, ""
	}
	ownerPk := nPubToPubkey(config.OwnerNpub)
	if event.PubKey == ownerPk {
		return false, ""
	}
	if config.GroupsRelayAllowOpenCreation {
		return false, ""
	}
	if wotMap != nil && wotMap[event.PubKey] {
		return false, ""
	}
	return true, "only the relay owner or web-of-trust members may create groups"
}

func groupsRelayRejectJoinPolicy(ctx context.Context, event *nostr.Event) (bool, string) {
	if event.Kind != nostr.KindSimpleGroupJoinRequest {
		return false, ""
	}
	if !config.GroupsRelayRequireWotForJoin {
		return false, ""
	}
	ownerPk := nPubToPubkey(config.OwnerNpub)
	if event.PubKey == ownerPk {
		return false, ""
	}
	if wotMap != nil && wotMap[event.PubKey] {
		return false, ""
	}
	return true, "join requests require web-of-trust membership on this relay"
}

func initGroupsRelay() {
	sk := loadGroupsRelaySecretKey()

	r, state := initKhatru29GroupsRelay(relay29.Options{
		Domain:                  config.RelayURL,
		DB:                      groupsDB,
		SecretKey:               sk,
		DefaultRoles:            []*nip29.Role{groupsRelayAdminRole, groupsRelayModeratorRole},
		GroupCreatorDefaultRole: groupsRelayAdminRole,
	})
	groupsRelay = r
	groupsRelayState = state
	groupsRelayState.AllowAction = havenGroupsAllowAction

	baseReject := make([]func(context.Context, *nostr.Event) (bool, string), len(groupsRelay.RejectEvent))
	copy(baseReject, groupsRelay.RejectEvent)
	groupsRelay.RejectEvent = nil

	prepended := []func(context.Context, *nostr.Event) (bool, string){
		groupsRelayRejectEventSize,
		groupsRelayRejectCreateGroupPolicy,
		groupsRelayRejectJoinPolicy,
		policies.PreventLargeTags(64),
		policies.PreventTooManyIndexableTags(6, []int{nostr.KindSimpleGroupDeleteEvent}, nil),
		policies.RestrictToSpecifiedKinds(false,
			uint16(nostr.KindSimpleGroupChatMessage),
			uint16(nostr.KindSimpleGroupThreadedReply),
			uint16(nostr.KindSimpleGroupThread),
			uint16(nostr.KindSimpleGroupReply),
			uint16(30023), uint16(31922), uint16(31923), uint16(9802),
			uint16(nostr.KindSimpleGroupPutUser),
			uint16(nostr.KindSimpleGroupRemoveUser),
			uint16(nostr.KindSimpleGroupEditMetadata),
			uint16(nostr.KindSimpleGroupDeleteEvent),
			uint16(nostr.KindSimpleGroupCreateGroup),
			uint16(nostr.KindSimpleGroupDeleteGroup),
			uint16(nostr.KindSimpleGroupJoinRequest),
			uint16(nostr.KindSimpleGroupLeaveRequest),
		),
		policies.PreventTimestampsInThePast(120*time.Second),
		policies.PreventTimestampsInTheFuture(90*time.Second),
	}
	groupsRelay.RejectEvent = append(groupsRelay.RejectEvent, prepended...)
	groupsRelay.RejectEvent = append(groupsRelay.RejectEvent, baseReject...)

	if !groupsRelayLimits.AllowEmptyFilters {
		groupsRelay.RejectFilter = append(groupsRelay.RejectFilter, policies.NoEmptyFilters)
	}
	if !groupsRelayLimits.AllowComplexFilters {
		groupsRelay.RejectFilter = append(groupsRelay.RejectFilter, policies.NoComplexFilters)
	}

	groupsRelay.RejectConnection = append(groupsRelay.RejectConnection,
		policies.ConnectionRateLimiter(
			groupsRelayLimits.ConnectionRateLimiterTokensPerInterval,
			time.Minute*time.Duration(groupsRelayLimits.ConnectionRateLimiterInterval),
			groupsRelayLimits.ConnectionRateLimiterMaxTokens,
		),
	)

	groupsRelay.ReplaceEvent = append(groupsRelay.ReplaceEvent, groupsDB.ReplaceEvent)
	groupsRelay.CountEvents = append(groupsRelay.CountEvents, groupsDB.CountEvents)

	groupsRelay.RejectEvent = append(groupsRelay.RejectEvent,
		policies.RejectEventsWithBase64Media,
		policies.EventIPRateLimiter(
			groupsRelayLimits.EventIPLimiterTokensPerInterval,
			time.Minute*time.Duration(groupsRelayLimits.EventIPLimiterInterval),
			groupsRelayLimits.EventIPLimiterMaxTokens,
		),
	)

	pubkey, _ := nostr.GetPublicKey(sk)
	groupsRelay.Info.Name = config.GroupsRelayName
	groupsRelay.Info.Description = config.GroupsRelayDescription
	groupsRelay.Info.Icon = config.GroupsRelayIcon
	groupsRelay.Info.Version = config.RelayVersion
	groupsRelay.Info.Software = config.RelaySoftware
	groupsRelay.ServiceURL = "http://" + config.RelayURL + "/groups"

	mux := groupsRelay.Router()
	mux.HandleFunc("GET /groups", func(w http.ResponseWriter, r *http.Request) {
		tmpl := template.Must(template.ParseFiles("templates/index.html"))
		data := struct {
			RelayName        string
			RelayPubkey      string
			RelayDescription string
			RelayURL         string
		}{
			RelayName:        config.GroupsRelayName,
			RelayPubkey:      pubkey,
			RelayDescription: config.GroupsRelayDescription,
			RelayURL:         "ws://" + config.RelayURL + "/groups",
		}
		if err := tmpl.Execute(w, data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	slog.Info("NIP-29 groups relay initialized", "websocket", "ws://"+config.RelayURL+"/groups")
}

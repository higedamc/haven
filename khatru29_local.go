package main

import (
	"github.com/fiatjaf/khatru"
	"github.com/fiatjaf/relay29"
	"github.com/nbd-wtf/go-nostr"
)

// initKhatru29GroupsRelay mirrors github.com/fiatjaf/relay29/khatru29.Init but assigns
// relay29.State.Relay to an adapter: khatru v0.19's BroadcastEvent returns int, while
// relay29 expects a void-return interface (see relay29/khatru29 compatibility).
func initKhatru29GroupsRelay(opts relay29.Options) (*khatru.Relay, *relay29.State) {
	pubkey, _ := nostr.GetPublicKey(opts.SecretKey)

	state := relay29.New(opts)

	relay := khatru.NewRelay()
	relay.Info.PubKey = pubkey
	relay.Info.SupportedNIPs = append(relay.Info.SupportedNIPs, 29)

	state.Relay = &groupsKhatruRelayAdapter{inner: relay}

	state.GetAuthed = khatru.GetAuthed

	relay.StoreEvent = append(relay.StoreEvent, state.DB.SaveEvent)
	relay.QueryEvents = append(relay.QueryEvents,
		state.NormalEventQuery,
		state.MetadataQueryHandler,
		state.AdminsQueryHandler,
		state.MembersQueryHandler,
		state.RolesQueryHandler,
	)
	relay.DeleteEvent = append(relay.DeleteEvent, state.DB.DeleteEvent)
	relay.RejectFilter = append(relay.RejectFilter,
		state.RequireKindAndSingleGroupIDOrSpecificEventReference,
	)
	relay.RejectEvent = append(relay.RejectEvent,
		state.RequireHTagForExistingGroup,
		state.RequireModerationEventsToBeRecent,
		state.RestrictWritesBasedOnGroupRules,
		state.RestrictInvalidModerationActions,
		state.PreventWritingOfEventsJustDeleted,
		state.CheckPreviousTag,
	)
	relay.OnEventSaved = append(relay.OnEventSaved,
		state.ApplyModerationAction,
		state.ReactToJoinRequest,
		state.ReactToLeaveRequest,
		state.AddToPreviousChecking,
	)
	relay.OnConnect = append(relay.OnConnect, khatru.RequestAuth)

	return relay, state
}

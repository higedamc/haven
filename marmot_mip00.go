package main

import "github.com/nbd-wtf/go-nostr"

const (
	kindMarmotKeyPackageLegacy    = 443
	kindMarmotKeyPackageCurrent   = 30443
	kindMarmotKeyPackageRelayList = 10051
	maxMarmotMIP00EventSizeBytes  = 524288 // 512KB absolute hard cap
)

// marmotMIP00Kinds returns all kinds needed for compatibility-first MIP-00 interop.
func marmotMIP00Kinds() []int {
	return []int{
		kindMarmotKeyPackageRelayList,
		kindMarmotKeyPackageCurrent,
		kindMarmotKeyPackageLegacy,
	}
}

func isMarmotMIP00Kind(kind int) bool {
	switch kind {
	case kindMarmotKeyPackageRelayList, kindMarmotKeyPackageCurrent, kindMarmotKeyPackageLegacy:
		return true
	default:
		return false
	}
}

func chatAcceptedKinds() []int {
	kinds := []int{
		// Regular kinds
		nostr.KindSimpleGroupChatMessage,
		nostr.KindSimpleGroupThreadedReply,
		nostr.KindSimpleGroupThread,
		nostr.KindSimpleGroupReply,
		nostr.KindChannelMessage,
		nostr.KindChannelHideMessage,
		nostr.KindGiftWrap,

		nostr.KindSimpleGroupPutUser,
		nostr.KindSimpleGroupRemoveUser,
		nostr.KindSimpleGroupEditMetadata,
		nostr.KindSimpleGroupDeleteEvent,
		nostr.KindSimpleGroupCreateGroup,
		nostr.KindSimpleGroupDeleteGroup,
		nostr.KindSimpleGroupCreateInvite,
		nostr.KindSimpleGroupJoinRequest,
		nostr.KindSimpleGroupLeaveRequest,

		// Addressable kinds
		nostr.KindSimpleGroupMetadata,
		nostr.KindSimpleGroupAdmins,
		nostr.KindSimpleGroupMembers,
		nostr.KindSimpleGroupRoles,
	}

	if config.EnableMarmotMIP00 {
		kinds = append(kinds, marmotMIP00Kinds()...)
	}

	return kinds
}

func groupsAcceptedKinds() []uint16 {
	kinds := []uint16{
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
	}

	if config.EnableMarmotMIP00 {
		kinds = append(
			kinds,
			uint16(kindMarmotKeyPackageRelayList),
			uint16(kindMarmotKeyPackageCurrent),
			uint16(kindMarmotKeyPackageLegacy),
		)
	}

	return kinds
}

package mapper

import (
	"testing"

	"personae-fasti/internal/domain"
)

func TestEntityMappersExposePublicExt(t *testing.T) {
	const ext = "QRTWXY346789"

	tests := []struct {
		name string
		got  string
	}{
		{name: "char brief", got: CharToCharBrief(domain.Char{ExtID: ext}, "game", nil).ExtID},
		{name: "char full", got: CharToCharFullInfo(&domain.Char{ExtID: ext}, "game", nil).ExtID},
		{name: "npc brief", got: NPCToNPCBrief(domain.NPC{ExtID: ext}, "game").ExtID},
		{name: "npc full", got: NPCToNPCFullInfo(&domain.NPC{ExtID: ext}, "game").ExtID},
		{name: "location brief", got: LocationToLocationBrief(domain.Location{ExtID: ext}, "game").ExtID},
		{name: "location full", got: LocationToLocationFullInfo(&domain.Location{ExtID: ext}, "game").ExtID},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != ext {
				t.Fatalf("got ext %q, want %q", test.got, ext)
			}
		})
	}
}

func TestCharMappersExposeOwnerExt(t *testing.T) {
	players := []domain.Player{
		{ID: 1, ExtID: "gm"},
		{ID: 2, ExtID: "owner"},
	}
	chars := []domain.Char{
		{ExtID: "player-char", PlayerID: 2},
		{ExtID: "gm-char", PlayerID: 1},
		{ExtID: "missing-owner-char", PlayerID: 3},
	}
	wantOwnerExts := []string{"owner", "gm", ""}
	briefs := CharToCharBriefArray(chars, "game", players)
	if len(briefs) != len(chars) {
		t.Fatalf("got %d characters, want %d", len(briefs), len(chars))
	}
	for i, char := range chars {
		if got := briefs[i].PlayerExtID; got != wantOwnerExts[i] {
			t.Errorf("brief %s player ext = %q, want %q", char.ExtID, got, wantOwnerExts[i])
		}
		if got := CharToCharFullInfo(&char, "game", players).PlayerExtID; got != wantOwnerExts[i] {
			t.Errorf("full %s player ext = %q, want %q", char.ExtID, got, wantOwnerExts[i])
		}
	}
}

func TestQuestMappersExposePublicExt(t *testing.T) {
	const ext = "QRTWXY346789"
	quest := domain.Quest{ExtID: ext}

	if got := QuestToQuestBrief(quest, "game").ExtID; got != ext {
		t.Fatalf("brief ext = %q, want %q", got, ext)
	}
	if got := QuestToQuestFullInfo(&quest, "game").ExtID; got != ext {
		t.Fatalf("full ext = %q, want %q", got, ext)
	}
}

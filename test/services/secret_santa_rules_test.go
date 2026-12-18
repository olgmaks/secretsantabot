package services_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/services"
)

func users(n int) []models.SecretSantaUser {
	us := make([]models.SecretSantaUser, n)
	for i := range us {
		us[i] = models.SecretSantaUser{ID: int64(i + 1), FirstName: fmt.Sprintf("U%d", i+1)}
	}
	return us
}

func TestAssignPairsNeedsTwoParticipants(t *testing.T) {
	for _, n := range []int{0, 1} {
		if pairs := services.AssignPairs(users(n)); pairs != nil {
			t.Errorf("%d participants: got %v, want no pairs", n, pairs)
		}
	}
	if services.AssignPairs(nil) != nil {
		t.Error("nil participants should give no pairs")
	}
}

func TestAssignPairsIsASingleGiftChain(t *testing.T) {
	for _, n := range []int{2, 3, 4, 5, 10, 50} {
		participants := users(n)
		for range 2000 {
			pairs := services.AssignPairs(participants)
			if len(pairs) != n {
				t.Fatalf("n=%d: %d pairs", n, len(pairs))
			}
			next := map[int64]int64{}
			received := map[int64]int{}
			for _, p := range pairs {
				if p.Giver.ID == p.Receiver.ID {
					t.Fatalf("n=%d: %d draws themselves", n, p.Giver.ID)
				}
				if _, dup := next[p.Giver.ID]; dup {
					t.Fatalf("n=%d: %d gives twice", n, p.Giver.ID)
				}
				next[p.Giver.ID] = p.Receiver.ID
				received[p.Receiver.ID]++
			}
			for _, u := range participants {
				if received[u.ID] != 1 {
					t.Fatalf("n=%d: %d receives %d gifts", n, u.ID, received[u.ID])
				}
			}
			// following the chain from anyone visits everyone exactly once
			start := pairs[0].Giver.ID
			cur, steps := start, 0
			for {
				cur = next[cur]
				steps++
				if cur == start || steps > n {
					break
				}
			}
			if steps != n {
				t.Fatalf("n=%d: chain of %d, want a single cycle", n, steps)
			}
		}
	}
}

func TestAssignPairsDoesNotModifyInput(t *testing.T) {
	participants := users(5)
	before := slices.Clone(participants)
	services.AssignPairs(participants)
	if !slices.Equal(before, participants) {
		t.Errorf("input changed: %v", participants)
	}
}

func TestDrawsAreRandom(t *testing.T) {
	distinct := map[string]bool{}
	for range 200 {
		pairs := services.AssignPairs(users(5))
		next := map[int64]int64{}
		for _, p := range pairs {
			next[p.Giver.ID] = p.Receiver.ID
		}
		distinct[fmt.Sprint(next)] = true // fmt prints maps sorted by key
	}
	// 5 people form 4! = 24 possible single cycles
	if len(distinct) <= 10 {
		t.Errorf("expected varied draws, got %d distinct", len(distinct))
	}
}

func TestNormalizeTitle(t *testing.T) {
	ok := map[string]string{
		"  Офіс   <2026> 🎄 ":           "Офіс <2026> 🎄",
		"Родина":                       "Родина",
		"a\tb\nc":                      "a b c",
		strings.Repeat("я", 60):        strings.Repeat("я", 60),
		strings.Repeat("🎄", 30):        strings.Repeat("🎄", 30), // 60 UTF-16 units
		"  " + strings.Repeat("x", 60): strings.Repeat("x", 60),
	}
	for in, want := range ok {
		if got, valid := services.NormalizeTitle(in); !valid || got != want {
			t.Errorf("NormalizeTitle(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	for _, in := range []string{"", "   ", "\n", "/start", " /draw now", strings.Repeat("я", 61), strings.Repeat("🎄", 31)} {
		if got, valid := services.NormalizeTitle(in); valid {
			t.Errorf("NormalizeTitle(%q) = %q, want rejected", in, got)
		}
	}
}

// Invite codes: 10 characters without look-alikes (0/O, 1/l/I), valid as event ids, unique.
func TestInviteCodes(t *testing.T) {
	svc := newService()
	re := regexp.MustCompile(`^[A-HJ-NP-Za-km-z2-9]{10}$`)
	seen := map[string]bool{}
	for range 1000 {
		c := create(t, svc, "Code", models.SecretSantaUser{ID: 1}).ID
		if !re.MatchString(c) || strings.ContainsAny(c, "0O1lI") || !models.ValidEventID(c) {
			t.Fatalf("bad code %q", c)
		}
		seen[c] = true
	}
	if len(seen) != 1000 {
		t.Errorf("duplicate codes: %d distinct of 1000", len(seen))
	}
}

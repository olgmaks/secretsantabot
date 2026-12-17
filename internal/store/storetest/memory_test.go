package storetest

import (
	"testing"

	"github.com/olgmaks/secretsantabot/internal/santa"
)

func TestMemory(t *testing.T) {
	TestStore(t, func(*testing.T) santa.Store { return NewMemory() })
}

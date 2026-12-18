package storetest_test

import (
	"testing"

	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/test/storetest"
)

func TestMemory(t *testing.T) {
	storetest.TestStore(t, func(*testing.T) santa.Store { return storetest.NewMemory() })
}

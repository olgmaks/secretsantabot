package storetest_test

import (
	"testing"

	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/test/storetest"
)

func TestMemory(t *testing.T) {
	storetest.TestRepository(t, func(*testing.T) services.Repository { return storetest.NewMemory() })
}

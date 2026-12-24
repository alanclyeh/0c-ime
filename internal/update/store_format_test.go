package update

import (
	"testing"

	"github.com/0c-biggo/0c-ime/core/personal"
)

func TestUserStoreFormatMatchesPersonal(t *testing.T) {
	if UserStoreFormat != personal.StoreFormat {
		t.Fatalf("UserStoreFormat=%d，personal.StoreFormat=%d", UserStoreFormat, personal.StoreFormat)
	}
}

package billet

import (
	"testing"

	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

func openCollectionOn(t *testing.T, origin string) *Store {
	t.Helper()
	st, err := OpenCollection(Machine(origin, unsigned, nil), storetest.CollectionOwner, wire.Kempt, StoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

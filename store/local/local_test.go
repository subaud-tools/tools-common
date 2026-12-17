package local_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/storetest"
	"github.com/subaud-tools/tools-common/store/wire"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) store.Store {
		st, err := local.Open(context.Background(), filepath.Join(t.TempDir(), "diazo.db"), wire.Diazo, local.Options{Now: storetest.Clock(t).Now})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	})
}

func TestCollectionConformance(t *testing.T) {
	storetest.RunCollection(t, func(t *testing.T) storetest.Collection {
		st, err := local.OpenCollection(context.Background(), filepath.Join(t.TempDir(), "kempt.db"), wire.Kempt, storetest.CollectionOwner,
			local.CollectionOptions{Options: local.Options{Now: storetest.Clock(t).Now}, Place: wire.Local, Create: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	})
}

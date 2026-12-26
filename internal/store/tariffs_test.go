package store

import (
	"path/filepath"
	"testing"

	"github.com/akyrey/solarino/internal/fronius"
)

func TestTariffs(t *testing.T) {
	s := newStore(t)
	first := day.AddDate(0, 0, -24)
	later := day.AddDate(1, 0, 0)

	must(t, s.SaveTariff(t.Context(), Tariff{first, 250_000}))
	must(t, s.SaveTariff(t.Context(), Tariff{later, 100_000}))
	must(t, s.SaveTariff(t.Context(), Tariff{later, 390_000}))

	got, err := s.Tariffs(t.Context(), day.Location())
	must(t, err)
	if len(got) != 2 || !got[0].ValidFrom.Equal(first) || got[0].MicroEuros != 250_000 || got[1].MicroEuros != 390_000 {
		t.Fatalf("got %+v", got)
	}
	if deleted, err := s.DeleteTariff(t.Context(), later); err != nil || !deleted {
		t.Errorf("deleted %v, error %v", deleted, err)
	}
	if deleted, err := s.DeleteTariff(t.Context(), later); err != nil || deleted {
		t.Errorf("deleted %v twice, error %v", deleted, err)
	}
}

// Databases made before tariffs existed must keep their data when the program is updated.
func TestUpgradeKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	s := open(t, path)
	must(t, s.SaveArchive(t.Context(), day, fronius.ArchiveDay{Readings: []fronius.Reading{{Time: noon}}}, DayState{}))
	_, err := s.db.ExecContext(t.Context(), "DROP TABLE tariffs; DROP TABLE alerts; PRAGMA user_version = 1")
	must(t, err)
	must(t, s.Close())

	upgraded := open(t, path)

	if count(t, upgraded, "readings") != 1 || count(t, upgraded, "tariffs") != 0 {
		t.Error("the upgrade lost data or did not add tariffs")
	}
}

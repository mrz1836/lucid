package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mrz1836/lucid/internal/contact"
)

// TestContactDailyReceiptRoundTrip: a daily note that has never fired reads
// (zero, false, nil) without creating anything; a written receipt round-trips
// whole at contacts/daily_receipt.json; the next day overwrites the last (it is
// not a history) and leaves no temp residue; and a corrupt body is a loud
// error, not an empty receipt.
func TestContactDailyReceiptRoundTrip(t *testing.T) {
	home := t.TempDir()
	a := New(home)

	_, ok, err := a.ReadContactDailyReceipt()
	require.NoError(t, err)
	assert.False(t, ok, "a never-fired note has no receipt")
	assert.NoDirExists(t, filepath.Join(home, "contacts"), "a read creates nothing")

	want := ContactDailyReceipt{
		Date:        "2026-11-04",
		MessageID:   "msg-123",
		ChannelID:   "user",
		Verified:    true,
		DeliveredAt: "2026-11-04T07:30:00-05:00",
	}
	require.NoError(t, a.WriteContactDailyReceipt(want), "a bare run creates contacts/ itself")
	assert.FileExists(t, filepath.Join(home, "contacts", "daily_receipt.json"))

	got, ok, err := a.ReadContactDailyReceipt()
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, want, got)

	require.NoError(t, a.WriteContactDailyReceipt(ContactDailyReceipt{Date: "2026-11-05", MessageID: "msg-456"}))
	got, ok, err = a.ReadContactDailyReceipt()
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "2026-11-05", got.Date, "the latest write wins")
	assert.Equal(t, "msg-456", got.MessageID)
	assert.False(t, got.Verified)

	entries, err := os.ReadDir(filepath.Join(home, "contacts"))
	require.NoError(t, err)
	require.Len(t, entries, 1, "the atomic write leaves no temp file behind")
	assert.Equal(t, "daily_receipt.json", entries[0].Name())

	weekly, ok, err := a.ReadContactWeeklyReceipt()
	require.NoError(t, err)
	assert.False(t, ok, "the daily receipt is its own file, never the Monday post's")
	assert.Empty(t, weekly.Week)

	require.NoError(t, os.WriteFile(filepath.Join(home, "contacts", "daily_receipt.json"), []byte("{not json"), 0o600))
	_, _, err = a.ReadContactDailyReceipt()
	require.Error(t, err, "a corrupt receipt surfaces, never reads as absent")
}

// TestContactReaders_IgnoreDailyReceipt: the day-shard readers walk only
// contacts/YYYY/MM/contact_*.jsonl, so the daily receipt at the tree root — like
// the weekly one beside it — is never read as a contact event, and a corrupt
// receipt never breaks a read of the event stream.
func TestContactReaders_IgnoreDailyReceipt(t *testing.T) {
	home := t.TempDir()
	a := New(home)
	require.NoError(t, a.ScaffoldContacts())

	stored, err := a.AppendContactEvent(contact.NewContact("person_s-rivera", "2026-11-04", "2026-11-04T08:00:00-05:00", contact.ViaCall, ""))
	require.NoError(t, err)

	require.NoError(t, a.WriteContactDailyReceipt(ContactDailyReceipt{
		Date: "2026-11-04", MessageID: "msg-123", ChannelID: "user", Verified: true,
	}))
	require.NoError(t, a.WriteContactWeeklyReceipt(ContactWeeklyReceipt{Week: "2026-W45", MessageID: "msg-9"}))

	events, err := a.ReadContactEvents()
	require.NoError(t, err)
	require.Len(t, events, 1, "only the contact event is read; the receipts are not events")
	assert.Equal(t, stored.ID, events[0].ID)

	require.NoError(t, os.WriteFile(filepath.Join(home, "contacts", "daily_receipt.json"), []byte("{not json"), 0o600))
	events, err = a.ReadContactEvents()
	require.NoError(t, err, "a corrupt receipt never breaks the event stream")
	require.Len(t, events, 1)

	day, skipped, err := a.ReadContactDay("2026-11-04")
	require.NoError(t, err)
	assert.Zero(t, skipped)
	require.Len(t, day, 1)
}

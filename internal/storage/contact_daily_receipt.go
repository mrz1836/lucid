package storage

import "path/filepath"

// contactDailyReceiptFile is the daily contact note's delivery receipt at the
// root of the contacts/ tree (ADR-0017 §3), beside the Monday post's. It is
// operational state, not Ledger truth: a single file overwritten each day,
// keyed on the logical date it delivered, so the tree never grows a history of
// sends. The day-shard readers skip it — it is not a contact_*.jsonl file.
const contactDailyReceiptFile = "daily_receipt.json"

// ContactDailyReceipt is the record of the last daily contact note delivery
// (contacts/daily_receipt.json). It is written ONLY through the binary — never
// hand-edited — and read on the next fire so a retry for the same occurrence is
// an idempotent skip rather than a double-post. Date is the logical date
// (YYYY-MM-DD) of the occurrence the note belongs to, MessageID is the message
// id the notifier returned, ChannelID names where it landed (always the user
// channel), Verified records that a read-back confirmed the id, and DeliveredAt
// is the send timestamp. It mirrors the weekly [ContactWeeklyReceipt], keyed on
// a day instead of an ISO week.
type ContactDailyReceipt struct {
	Date        string `json:"date"`
	MessageID   string `json:"message_id"`
	ChannelID   string `json:"channel_id"`
	Verified    bool   `json:"verified"`
	DeliveredAt string `json:"delivered_at"`
}

// contactDailyReceiptPath resolves the single daily-note receipt file.
func (a *Adapter) contactDailyReceiptPath() string {
	return filepath.Join(a.contactDir(), contactDailyReceiptFile)
}

// ReadContactDailyReceipt reads the last daily-note delivery receipt. A missing
// file is not an error — a note that has never fired simply has no receipt — so
// it returns (zero, false, nil), letting the caller fire fresh. A corrupt body
// still surfaces a parse error. It never creates anything.
func (a *Adapter) ReadContactDailyReceipt() (ContactDailyReceipt, bool, error) {
	return readJSONOptional[ContactDailyReceipt](a.contactDailyReceiptPath(), "contact daily receipt")
}

// WriteContactDailyReceipt writes (overwrites) the daily-note delivery receipt,
// creating contacts/ if a bare run reaches it before a scaffold. The receipt is
// the idempotency guard the daily node reads on its next fire; it is written
// only here, through the binary, never by hand. The write is atomic, so a crash
// mid-write leaves the previous receipt intact.
func (a *Adapter) WriteContactDailyReceipt(r ContactDailyReceipt) error {
	content, err := marshalJSON(r)
	if err != nil {
		return err
	}
	if err := ensureDir(a.contactDir(), "contacts"); err != nil {
		return err
	}
	return writeFileAtomic(a.contactDailyReceiptPath(), content, "contact daily receipt")
}

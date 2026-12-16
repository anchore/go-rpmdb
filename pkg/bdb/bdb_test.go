package bdb

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// damagedFixture copies a Packages file, damages the first page that matches, and returns the copy's path.
func damagedFixture(t *testing.T, match func(*HashPage) bool, damage func(h *HashPage, page []byte, order binary.ByteOrder)) string {
	t.Helper()
	data, err := os.ReadFile("../testdata/libuuid/Packages")
	require.NoError(t, err)
	meta, err := ParseHashMetadataPage(data)
	require.NoError(t, err)
	order := byteOrder(meta.Swapped)
	pageSize := int(meta.PageSize)

	for start := 0; start+pageSize <= len(data); start += pageSize {
		page := data[start : start+pageSize]
		h, err := ParseHashPage(page, meta.Swapped)
		require.NoError(t, err)
		if !match(h) {
			continue
		}

		damage(h, page, order)
		var header bytes.Buffer
		require.NoError(t, binary.Write(&header, order, h))
		copy(page, header.Bytes())

		path := filepath.Join(t.TempDir(), "Packages")
		require.NoError(t, os.WriteFile(path, data, 0o600))
		return path
	}
	t.Fatal("no page in the fixture matches")
	return ""
}

func TestBerkeleyDB_Read_damagedPages(t *testing.T) {
	overflow := func(h *HashPage) bool { return h.PageType == OverflowPageType }
	lastOverflow := func(h *HashPage) bool { return h.PageType == OverflowPageType && h.NextPageNo == 0 }
	hashPage := func(h *HashPage) bool { return h.PageType == HashPageType && h.NumEntries >= 2 }
	// index entries come in key/value pairs, this is the first value
	firstValue := PageHeaderSize + HashIndexEntrySize

	tests := []struct {
		name        string
		match       func(*HashPage) bool
		damage      func(h *HashPage, page []byte, order binary.ByteOrder)
		errContains string
	}{
		{
			// the chain stopped advancing on a non-overflow page and re-read it forever
			name:  "zeroed overflow page",
			match: overflow,
			damage: func(h *HashPage, page []byte, _ binary.ByteOrder) {
				*h = HashPage{}
				clear(page)
			},
			errContains: "unexpected page type in overflow chain",
		},
		{
			// the chain was followed, and the value grown, without end
			name:        "overflow page pointing back at itself",
			match:       overflow,
			damage:      func(h *HashPage, _ []byte, _ binary.ByteOrder) { h.NextPageNo = h.PageNo },
			errContains: "overflow page chain loops",
		},
		{
			name:        "last overflow page claiming more data than the page holds",
			match:       lastOverflow,
			damage:      func(h *HashPage, _ []byte, _ binary.ByteOrder) { h.FreeAreaOffset = 0xffff },
			errContains: "overflow page data out of range",
		},
		{
			name:  "hash page claiming more entries than fit",
			match: hashPage,
			damage: func(h *HashPage, page []byte, _ binary.ByteOrder) {
				h.NumEntries = uint16(len(page) / HashIndexEntrySize)
			},
			errContains: "entries do not fit in the page",
		},
		{
			name:  "hash index entry past the end of the page",
			match: hashPage,
			damage: func(_ *HashPage, page []byte, order binary.ByteOrder) {
				order.PutUint16(page[firstValue:], uint16(len(page)))
			},
			errContains: "hash page index out of range",
		},
		{
			name:  "overflow entry cut off by the end of the page",
			match: hashPage,
			damage: func(_ *HashPage, page []byte, order binary.ByteOrder) {
				idx := len(page) - HashOffPageSize/2
				page[idx] = HashOffIndexPageType
				order.PutUint16(page[firstValue:], uint16(idx))
			},
			errContains: "HOFFPAGE entry out of range",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := Open(damagedFixture(t, tt.match, tt.damage))
			require.NoError(t, err)
			defer db.Close()

			// each of these used to panic on the reader goroutine or never close the channel
			var readErr error
			for entry := range db.Read() {
				if entry.Err != nil {
					readErr = entry.Err
				}
			}
			require.ErrorContains(t, readErr, tt.errContains)
		})
	}
}

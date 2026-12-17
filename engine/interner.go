package engine

import (
	"math/bits"

	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

// SetMaxInternedBytes configures the string interner byte ceiling.
func (wb *Workbook) SetMaxInternedBytes(limit int64) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.in.SetMaxBytes(limit)
}

// InternedBytes reports the total byte length of live interned strings.
func (wb *Workbook) InternedBytes() int64 {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.in.Bytes()
}

// SweepInterner reclaims interned strings not referenced by live workbook
// state or any snapshot still held by a reader. It returns the number of
// strings freed.
func (wb *Workbook) SweepInterner() int {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.sweepInternerLocked(wb.epoch)
}

// sweepInternerLocked marks strings reachable from current cells, formulas,
// and every still-live published snapshot, then sweeps the rest.
func (wb *Workbook) sweepInternerLocked(epoch uint64) int {
	live := make(map[uint32]bool, len(wb.formulas))
	markTiles := func(tiles map[storage.TileKey]*storage.Tile) {
		for _, t := range tiles {
			for w := range t.PopulatedMask {
				mask := t.PopulatedMask[w]
				for mask != 0 {
					b := bits.TrailingZeros64(mask)
					mask &^= 1 << uint(b)
					cv := t.Cells[w*64+b]
					if cv.Type == cell.TypeString {
						live[cv.Handle] = true
					}
				}
			}
		}
	}
	markTiles(wb.tiles)
	for _, id := range wb.formulas {
		live[id] = true
	}

	// Pin strings reachable from snapshots that are still referenced.
	wb.compactSnapsLocked()
	for _, wp := range wb.snaps {
		s := wp.Value()
		if s == nil {
			continue
		}
		markTiles(s.Tiles)
		for _, id := range s.Formulas {
			live[id] = true
		}
	}

	freed := wb.in.SweepEpoch(epoch, func(id uint32) bool { return live[id] })

	// Drop compiled programs for formula texts that are no longer attached to
	// any cell.
	active := make(map[progKey]bool, len(wb.formulas))
	for c, id := range wb.formulas {
		active[progKey{id: id, sheet: c.Sheet()}] = true
	}
	for k := range wb.programs {
		if !active[k] {
			delete(wb.programs, k)
		}
	}
	return freed
}

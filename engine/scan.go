package engine

import (
	"github.com/The-A-Suite/calc-go-engine/cell"
	"github.com/The-A-Suite/calc-go-engine/formula"
	"github.com/The-A-Suite/calc-go-engine/storage"
)

type formulaRangeStats = formula.RangeStats

// ScanRange implements formula.RangeScanner for the live workbook source.
func (s liveSource) ScanRange(sheet uint16, r1, c1, r2, c2 uint32, visit func(cell.CellValue)) {
	scanTiles(s.wb.tiles, sheet, r1, c1, r2, c2, visit)
}

// ScanRange implements formula.RangeScanner for immutable snapshots.
func (s *Snapshot) ScanRange(sheet uint16, r1, c1, r2, c2 uint32, visit func(cell.CellValue)) {
	scanTiles(s.Tiles, sheet, r1, c1, r2, c2, visit)
}

// RangeStats implements formula.RangeStatsSource for the live source.
func (s liveSource) RangeStats(sheet uint16, r1, c1, r2, c2 uint32) formulaRangeStats {
	return scanRangeStats(s.wb.tiles, sheet, r1, c1, r2, c2)
}

// RangeStats implements formula.RangeStatsSource for snapshots.
func (s *Snapshot) RangeStats(sheet uint16, r1, c1, r2, c2 uint32) formulaRangeStats {
	return scanRangeStats(s.Tiles, sheet, r1, c1, r2, c2)
}

// scanRangeStats aggregates numeric cells and records the first error in
// row-major order, skipping tile-level empty regions.
func scanRangeStats(tiles map[storage.TileKey]*storage.Tile, sheet uint16, r1, c1, r2, c2 uint32) formulaRangeStats {
	var st formulaRangeStats
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	acc := func(v cell.CellValue) {
		switch v.Type {
		case cell.TypeNumber:
			if st.Count == 0 || v.Num < st.Min {
				st.Min = v.Num
			}
			if st.Count == 0 || v.Num > st.Max {
				st.Max = v.Num
			}
			st.Sum += v.Num
			st.Count++
		case cell.TypeError:
			if !st.HasErr {
				st.HasErr = true
				st.Err = v
			}
		}
	}
	if c1 == c2 {
		off := int(c1 & (storage.TileSize - 1))
		for tr := r1 >> 6; tr <= r2>>6; tr++ {
			tileRowStart := tr << 6
			rStart := tileRowStart
			if rStart < r1 {
				rStart = r1
			}
			rEnd := tileRowStart + storage.TileSize - 1
			if rEnd > r2 {
				rEnd = r2
			}
			t := tiles[storage.MakeTileKey(sheet, tileRowStart, c1&^uint32(storage.TileSize-1))]
			if t == nil {
				continue
			}
			for r := rStart; r <= rEnd; r++ {
				acc(t.Cells[int((r&(storage.TileSize-1))<<6)+off])
			}
		}
		return st
	}
	for tr := r1 >> 6; tr <= r2>>6; tr++ {
		tileRowStart := tr << 6
		rStart := tileRowStart
		if rStart < r1 {
			rStart = r1
		}
		rEnd := tileRowStart + storage.TileSize - 1
		if rEnd > r2 {
			rEnd = r2
		}
		for tc := c1 >> 6; tc <= c2>>6; tc++ {
			tileColStart := tc << 6
			cStart := tileColStart
			if cStart < c1 {
				cStart = c1
			}
			cEnd := tileColStart + storage.TileSize - 1
			if cEnd > c2 {
				cEnd = c2
			}
			t := tiles[storage.MakeTileKey(sheet, tileRowStart, tileColStart)]
			if t == nil {
				continue
			}
			for r := rStart; r <= rEnd; r++ {
				base := int((r & (storage.TileSize - 1)) << 6)
				for c := cStart; c <= cEnd; c++ {
					acc(t.Cells[base+int(c&(storage.TileSize-1))])
				}
			}
		}
	}
	return st
}

// scanTiles visits every cell in the rectangle row-major, grouping work by
// 64x64 tiles to avoid per-cell map lookups.
func scanTiles(tiles map[storage.TileKey]*storage.Tile, sheet uint16, r1, c1, r2, c2 uint32, visit func(cell.CellValue)) {
	if r1 > r2 {
		r1, r2 = r2, r1
	}
	if c1 > c2 {
		c1, c2 = c2, c1
	}
	empty := cell.NewEmpty()
	for tr := r1 >> 6; tr <= r2>>6; tr++ {
		tileRowStart := tr << 6
		rStart := tileRowStart
		if rStart < r1 {
			rStart = r1
		}
		rEnd := tileRowStart + storage.TileSize - 1
		if rEnd > r2 {
			rEnd = r2
		}
		for tc := c1 >> 6; tc <= c2>>6; tc++ {
			tileColStart := tc << 6
			cStart := tileColStart
			if cStart < c1 {
				cStart = c1
			}
			cEnd := tileColStart + storage.TileSize - 1
			if cEnd > c2 {
				cEnd = c2
			}
			t := tiles[storage.MakeTileKey(sheet, tileRowStart, tileColStart)]
			if t == nil {
				for r := rStart; r <= rEnd; r++ {
					for c := cStart; c <= cEnd; c++ {
						visit(empty)
					}
				}
				continue
			}
			for r := rStart; r <= rEnd; r++ {
				base := int((r & (storage.TileSize - 1)) << 6)
				for c := cStart; c <= cEnd; c++ {
					visit(t.Cells[base+int(c&(storage.TileSize-1))])
				}
			}
		}
	}
}

package formula

import (
	"strings"
	"unicode"

	"github.com/The-A-Suite/calc-go-engine/cell"
)

// RangeVersionSource is implemented by cell sources that can report a
// mutation version for a rectangle. When present, exact-match lookup hash
// indices are cached per (range, version); when absent, lookups stay linear.
type RangeVersionSource interface {
	RangeVersion(sheet uint16, r1, c1, r2, c2 uint32) uint64
}

type lookupCacheKey struct {
	rect    RangeRect
	version uint64
}

type lookupValueKey struct {
	typ cell.ValueType
	num float64
	b   bool
	str string
}

type lookupIndex struct {
	first    map[lookupValueKey]int32
	last     map[lookupValueKey]int32
	hasEmpty bool
	hasError bool
}

const maxLookupCacheEntries = 64

// lookupIndexFor returns a cached exact-match index for a 1-D rectangle, or nil
// when the source has no versions or the rectangle is not one-dimensional.
func (vm *VM) lookupIndexFor(rect RangeRect) *lookupIndex {
	src, ok := vm.src.(RangeVersionSource)
	if !ok {
		return nil
	}
	version := src.RangeVersion(rect.Sheet, rect.R1, rect.C1, rect.R2, rect.C2)
	key := lookupCacheKey{rect: rect, version: version}
	if vm.lookupCache != nil {
		if idx := vm.lookupCache[key]; idx != nil {
			vm.lookupHits++
			return idx
		}
	}
	idx := vm.buildLookupIndex(rect)
	if idx == nil {
		return nil
	}
	if vm.lookupCache == nil || len(vm.lookupCache) >= maxLookupCacheEntries {
		vm.lookupCache = make(map[lookupCacheKey]*lookupIndex)
	}
	vm.lookupCache[key] = idx
	return idx
}

func (vm *VM) buildLookupIndex(rect RangeRect) *lookupIndex {
	rows := int(rect.R2-rect.R1) + 1
	cols := int(rect.C2-rect.C1) + 1
	if (rows != 1 && cols != 1) || rows <= 0 || cols <= 0 {
		return nil
	}
	idx := &lookupIndex{
		first: make(map[lookupValueKey]int32),
		last:  make(map[lookupValueKey]int32),
	}
	n := rows
	if cols > n {
		n = cols
	}
	for i := 0; i < n; i++ {
		var c cell.Coord
		if rows == 1 {
			c = cell.MakeCoord(rect.Sheet, rect.R1, rect.C1+uint32(i))
		} else {
			c = cell.MakeCoord(rect.Sheet, rect.R1+uint32(i), rect.C1)
		}
		cv := vm.src.CellAt(c)
		switch cv.Type {
		case cell.TypeEmpty:
			idx.hasEmpty = true
		case cell.TypeError:
			idx.hasError = true
		default:
			k, ok := lookupKeyOf(cv, vm.resolve)
			if !ok {
				idx.hasError = true
				continue
			}
			if _, exists := idx.first[k]; !exists {
				idx.first[k] = int32(i)
			}
			idx.last[k] = int32(i)
		}
	}
	return idx
}

// lookupKeyOf maps a non-error, non-empty value to a comparable lookup key
// whose equality matches cell.Equal (case-insensitive text, same-type values).
func lookupKeyOf(c cell.CellValue, res cell.StringResolver) (lookupValueKey, bool) {
	switch c.Type {
	case cell.TypeNumber:
		if c.Num == 0 {
			c.Num = 0 // normalize -0.0
		}
		return lookupValueKey{typ: cell.TypeNumber, num: c.Num}, true
	case cell.TypeBool:
		return lookupValueKey{typ: cell.TypeBool, b: c.Bool}, true
	case cell.TypeString:
		return lookupValueKey{typ: cell.TypeString, str: foldLookupString(res(c.Handle))}, true
	}
	return lookupValueKey{}, false
}

// foldLookupString maps each rune to the minimum member of its Unicode
// simple-fold cycle, so equal keys exist iff strings.EqualFold would match.
func foldLookupString(s string) string {
	if isASCII(s) {
		lower := make([]byte, len(s))
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			lower[i] = c
		}
		return string(lower)
	}
	var b strings.Builder
	for _, r := range s {
		min := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < min {
				min = f
			}
		}
		b.WriteRune(min)
	}
	return b.String()
}

// lookupWildcardPattern reports whether a lookup text needs linear wildcard
// matching rather than the exact-match hash index.
func lookupWildcardPattern(lookup cell.CellValue, res cell.StringResolver) bool {
	if lookup.Type != cell.TypeString {
		return false
	}
	pat := res(lookup.Handle)
	return containsWildcard(pat) || strings.IndexByte(pat, '~') >= 0
}

// lookupEmptyUnsafe reports whether indexing could diverge from Excel's
// non-transitive empty equality (empty matches 0, "", and FALSE).
func lookupEmptyUnsafe(lookup cell.CellValue, idx *lookupIndex, res cell.StringResolver) bool {
	if lookup.Type == cell.TypeEmpty {
		return true
	}
	if !idx.hasEmpty {
		return false
	}
	eq, _, hasErr := cell.Equal(lookup, cell.NewEmpty(), res)
	return hasErr || eq
}

// lookupIndexLookup finds the first/last offset for lookup, returning found
// and whether the cache is applicable. ok is false when the caller must fall
// back to its linear scan to preserve exact semantics.
func (vm *VM) lookupIndexFind(idx *lookupIndex, lookup cell.CellValue, reverse bool) (offset int, found bool, ok bool) {
	if idx == nil || lookup.Type == cell.TypeError || lookupWildcardPattern(lookup, vm.resolve) {
		return 0, false, false
	}
	if lookupEmptyUnsafe(lookup, idx, vm.resolve) {
		return 0, false, false
	}
	key, serializable := lookupKeyOf(lookup, vm.resolve)
	if !serializable {
		return 0, false, false
	}
	table := idx.first
	if reverse {
		table = idx.last
	}
	if off, hit := table[key]; hit {
		return int(off), true, true
	}
	return 0, false, true
}

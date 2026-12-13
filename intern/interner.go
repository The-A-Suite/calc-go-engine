// Package intern provides a concurrent string interner.
//
// IDs are stable for the lifetime of the interner. ID 0 is permanently
// reserved for the empty string, so CellValue{Type: TypeString, Handle: 0}
// unambiguously represents "" (distinct from TypeEmpty).
package intern

import "sync"

// Interner is a bidirectional string<->uint32 pool safe for concurrent use.
type Interner struct {
	mu   sync.RWMutex
	strs []string
	ids  map[string]uint32
}

// New returns an interner with slot 0 reserved for "".
func New() *Interner {
	return &Interner{
		strs: make([]string, 1),
		ids:  make(map[string]uint32),
	}
}

// Intern returns the stable ID for s, allocating one if needed.
func (in *Interner) Intern(s string) uint32 {
	if s == "" {
		return 0
	}

	in.mu.RLock()
	id, ok := in.ids[s]
	in.mu.RUnlock()
	if ok {
		return id
	}

	in.mu.Lock()
	defer in.mu.Unlock()
	if id, ok = in.ids[s]; ok {
		return id
	}
	id = uint32(len(in.strs))
	in.strs = append(in.strs, s)
	in.ids[s] = id
	return id
}

// Get resolves id back to its string; unknown IDs resolve to "".
func (in *Interner) Get(id uint32) string {
	in.mu.RLock()
	defer in.mu.RUnlock()
	if int(id) >= len(in.strs) {
		return ""
	}
	return in.strs[id]
}

// Len reports the number of interned strings, including the reserved slot.
func (in *Interner) Len() int {
	in.mu.RLock()
	defer in.mu.RUnlock()
	return len(in.strs)
}

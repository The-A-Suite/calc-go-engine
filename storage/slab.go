package storage

import "fmt"

// Handle is a packed slab reference: bits 31..8 = SlotIndex, bits 7..0 =
// Generation. NullHandle (0) is the reserved invalid handle.
type Handle uint32

// NullHandle is the reserved invalid handle (slot 0).
const NullHandle Handle = 0

// MakeHandle packs a slot and generation.
func MakeHandle(slot uint32, gen uint8) Handle {
	if slot == 0 || slot > 0xFFFFFF {
		panic("storage: slot index out of range")
	}
	return Handle(slot<<8 | uint32(gen))
}

// Slot returns the 24-bit slot index.
func (h Handle) Slot() uint32 { return uint32(h) >> 8 }

// Gen returns the 8-bit generation counter.
func (h Handle) Gen() uint8 { return uint8(h) }

// Slab is a generational object slab. v1 uses this single-tier form; the
// two-tier Transient/Durable split is introduced in v4 behind the same API.
type Slab struct {
	slots []any
	gens  []uint8
	free  []uint32
}

// NewSlab returns a slab with slot 0 reserved.
func NewSlab() *Slab {
	return &Slab{
		slots: make([]any, 1),
		gens:  make([]uint8, 1),
	}
}

// Alloc stores obj and returns its handle.
func (s *Slab) Alloc(obj any) Handle {
	if n := len(s.free); n > 0 {
		slot := s.free[n-1]
		s.free = s.free[:n-1]
		s.slots[slot] = obj
		return MakeHandle(slot, s.gens[slot])
	}
	slot := uint32(len(s.slots))
	s.slots = append(s.slots, obj)
	s.gens = append(s.gens, 0)
	return MakeHandle(slot, s.gens[slot])
}

// Get returns the object for h, panicking on a stale generation (an engine
// invariant violation, never a spreadsheet error).
func (s *Slab) Get(h Handle) any {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) {
		panic(fmt.Sprintf("storage: slab handle %#x has invalid slot", uint32(h)))
	}
	if s.gens[slot] != h.Gen() {
		panic(fmt.Sprintf("storage: stale slab handle %#x (slot gen %d, handle gen %d)",
			uint32(h), s.gens[slot], h.Gen()))
	}
	return s.slots[slot]
}

// Free releases h, bumping the slot generation so stale handles are detected.
func (s *Slab) Free(h Handle) {
	slot := h.Slot()
	if slot == 0 || int(slot) >= len(s.slots) {
		panic(fmt.Sprintf("storage: free of invalid slab handle %#x", uint32(h)))
	}
	if s.gens[slot] != h.Gen() {
		panic(fmt.Sprintf("storage: free of stale slab handle %#x", uint32(h)))
	}
	s.slots[slot] = nil
	s.gens[slot]++
	s.free = append(s.free, slot)
}

// Live reports the number of currently allocated slots.
func (s *Slab) Live() int { return len(s.slots) - 1 - len(s.free) }

package flash

import (
	"sync"

	"micoff/internal/icon"
)

var (
	badgeMu sync.Mutex
	badges  = map[[2]int][]byte{} // by size and state: premultiplied BGRA, top-down
)

// Compose fills dst (size x size premultiplied BGRA, top-down: the layout
// Windows layered windows take) with the badge for the given state. mask,
// when it has size*size bytes, is the caption's coverage per pixel (0-255)
// and is painted in white over the badge; anything else draws no caption.
func Compose(dst []byte, size int, muted bool, mask []byte) {
	copy(dst, badge(size, muted))
	if len(mask) != size*size {
		return
	}
	for i, c := range mask {
		if c == 0 {
			continue
		}
		p := dst[4*i : 4*i+4]
		keep := 255 - uint32(c)
		for ch := range p { // white, premultiplied by c, over what is there
			p[ch] = uint8(uint32(c) + uint32(p[ch])*keep/255)
		}
	}
}

// badge returns the cached pixels of icon.Badge in layered-window layout.
func badge(size int, muted bool) []byte {
	key := [2]int{size, 0}
	if muted {
		key[1] = 1
	}
	badgeMu.Lock()
	defer badgeMu.Unlock()
	if pix, ok := badges[key]; ok {
		return pix
	}
	img := icon.Badge(size, muted)
	pix := make([]byte, 4*size*size)
	for i := 0; i < size*size; i++ {
		s := img.Pix[4*i : 4*i+4] // R G B A, not premultiplied
		a := uint32(s[3])
		pix[4*i+0] = uint8(uint32(s[2]) * a / 255)
		pix[4*i+1] = uint8(uint32(s[1]) * a / 255)
		pix[4*i+2] = uint8(uint32(s[0]) * a / 255)
		pix[4*i+3] = s[3]
	}
	badges[key] = pix
	return pix
}

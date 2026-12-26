package netprobe

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net/netip"
	"os"
	"sync"
	"time"
)

var mmdbMetadataMarker = []byte("\xab\xcd\xefMaxMind.com")

type mmdbMeta struct {
	nodeCount  uint64
	recordSize uint64
	ipVersion  uint64
	treeSize   uint64
	dataStart  uint64
}

type mmdbRecord struct {
	countryCode string
	countryName string
	cityName    string
	lat         float64
	lon         float64
	hasCoords   bool
}

// mmdbReader performs zero-heap-buffer IP lookups against MaxMind DB (.mmdb) files
// using os.File.ReadAt so even large databases consume negligible RSS.
type mmdbReader struct {
	mu      sync.Mutex
	paths   []string
	active  string
	modTime time.Time
	file    *os.File
	fileLen int64
	meta    mmdbMeta
	ipv4Ptr uint64
	hasV4   bool
}

func (r *mmdbReader) SetPaths(paths []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paths = append([]string(nil), paths...)
	r.closeLocked()
}

func (r *mmdbReader) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closeLocked()
}

func (r *mmdbReader) closeLocked() {
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
	r.active = ""
	r.modTime = time.Time{}
	r.hasV4 = false
}

func (r *mmdbReader) Lookup(addr netip.Addr) (mmdbRecord, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.ensureOpenLocked() {
		return mmdbRecord{}, false
	}
	addr = addr.Unmap()
	var (
		ipBytes []byte
		node    uint64
	)
	if addr.Is4() {
		a4 := addr.As4()
		ipBytes = a4[:]
		if r.meta.ipVersion == 6 {
			if !r.hasV4 {
				return mmdbRecord{}, false
			}
			node = r.ipv4Ptr
		}
	} else {
		if r.meta.ipVersion != 6 {
			return mmdbRecord{}, false
		}
		a16 := addr.As16()
		ipBytes = a16[:]
	}

	ptr, ok := r.walkTreeLocked(node, ipBytes)
	if !ok {
		return mmdbRecord{}, false
	}
	dataOffset := int64(r.meta.dataStart) + int64(ptr-r.meta.nodeCount-16)
	if dataOffset < int64(r.meta.dataStart) || dataOffset >= r.fileLen {
		return mmdbRecord{}, false
	}
	val, _, err := r.decodeAtLocked(dataOffset, 0)
	if err != nil {
		return mmdbRecord{}, false
	}
	return extractMMDBRecord(val)
}

func (r *mmdbReader) ensureOpenLocked() bool {
	var chosen string
	var chosenInfo os.FileInfo
	for _, p := range r.paths {
		if p == "" {
			continue
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Size() > 64 {
			chosen = p
			chosenInfo = fi
			break
		}
	}
	if chosen == "" {
		r.closeLocked()
		return false
	}
	if r.file != nil && r.active == chosen && r.modTime.Equal(chosenInfo.ModTime()) && r.fileLen == chosenInfo.Size() {
		return true
	}
	r.closeLocked()
	f, err := os.Open(chosen)
	if err != nil {
		return false
	}
	meta, err := parseMMDBMetadata(f, chosenInfo.Size())
	if err != nil {
		_ = f.Close()
		return false
	}
	r.file = f
	r.active = chosen
	r.modTime = chosenInfo.ModTime()
	r.fileLen = chosenInfo.Size()
	r.meta = meta
	if meta.ipVersion == 6 {
		// Walk 96 zero bits to locate the IPv4-in-IPv6 subtree entry point.
		node := uint64(0)
		ok := true
		for i := 0; i < 96; i++ {
			next, err := r.readNodeLocked(node, 0)
			if err != nil || next >= meta.nodeCount {
				ok = false
				break
			}
			node = next
		}
		r.ipv4Ptr = node
		r.hasV4 = ok
	} else {
		r.ipv4Ptr = 0
		r.hasV4 = true
	}
	return true
}

func parseMMDBMetadata(f *os.File, size int64) (mmdbMeta, error) {
	tailLen := int64(128 * 1024)
	if size < tailLen {
		tailLen = size
	}
	tail := make([]byte, tailLen)
	if _, err := f.ReadAt(tail, size-tailLen); err != nil && !errors.Is(err, io.EOF) {
		return mmdbMeta{}, err
	}
	idx := bytes.LastIndex(tail, mmdbMetadataMarker)
	if idx < 0 {
		return mmdbMeta{}, errors.New("mmdb metadata marker not found")
	}
	metaStart := (size - tailLen) + int64(idx+len(mmdbMetadataMarker))
	dec := &mmdbReader{file: f, fileLen: size, meta: mmdbMeta{dataStart: uint64(metaStart)}}
	val, _, err := dec.decodeAtLocked(metaStart, 0)
	if err != nil {
		return mmdbMeta{}, err
	}
	m, ok := val.(map[string]any)
	if !ok {
		return mmdbMeta{}, errors.New("mmdb metadata is not a map")
	}
	nodeCount, _ := asUint64(m["node_count"])
	recordSize, _ := asUint64(m["record_size"])
	ipVersion, _ := asUint64(m["ip_version"])
	if nodeCount == 0 || (recordSize != 24 && recordSize != 28 && recordSize != 32) || (ipVersion != 4 && ipVersion != 6) {
		return mmdbMeta{}, errors.New("unsupported mmdb metadata")
	}
	treeSize := (recordSize * 2 / 8) * nodeCount
	if int64(treeSize+16) >= size {
		return mmdbMeta{}, errors.New("corrupt mmdb tree size")
	}
	return mmdbMeta{
		nodeCount:  nodeCount,
		recordSize: recordSize,
		ipVersion:  ipVersion,
		treeSize:   treeSize,
		dataStart:  treeSize + 16,
	}, nil
}

func (r *mmdbReader) walkTreeLocked(startNode uint64, ip []byte) (uint64, bool) {
	node := startNode
	for _, b := range ip {
		for shift := 7; shift >= 0; shift-- {
			bit := int((b >> uint(shift)) & 1)
			next, err := r.readNodeLocked(node, bit)
			if err != nil {
				return 0, false
			}
			if next == r.meta.nodeCount {
				return 0, false
			}
			if next > r.meta.nodeCount {
				return next, true
			}
			node = next
		}
	}
	return 0, false
}

func (r *mmdbReader) readNodeLocked(node uint64, bit int) (uint64, error) {
	nodeBytes := r.meta.recordSize * 2 / 8
	off := int64(node * nodeBytes)
	var buf [8]byte
	if _, err := r.file.ReadAt(buf[:nodeBytes], off); err != nil {
		return 0, err
	}
	switch r.meta.recordSize {
	case 24:
		if bit == 0 {
			return uint64(buf[0])<<16 | uint64(buf[1])<<8 | uint64(buf[2]), nil
		}
		return uint64(buf[3])<<16 | uint64(buf[4])<<8 | uint64(buf[5]), nil
	case 28:
		if bit == 0 {
			return uint64(buf[3]&0xF0)<<20 | uint64(buf[0])<<16 | uint64(buf[1])<<8 | uint64(buf[2]), nil
		}
		return uint64(buf[3]&0x0F)<<24 | uint64(buf[4])<<16 | uint64(buf[5])<<8 | uint64(buf[6]), nil
	case 32:
		if bit == 0 {
			return uint64(binary.BigEndian.Uint32(buf[0:4])), nil
		}
		return uint64(binary.BigEndian.Uint32(buf[4:8])), nil
	default:
		return 0, errors.New("unsupported record size")
	}
}

func (r *mmdbReader) readByteAtLocked(off int64) (byte, error) {
	var b [1]byte
	if _, err := r.file.ReadAt(b[:], off); err != nil {
		return 0, err
	}
	return b[0], nil
}

func (r *mmdbReader) readBytesAtLocked(off int64, n int) ([]byte, error) {
	if n < 0 || n > 65536 || off+int64(n) > r.fileLen {
		return nil, errors.New("mmdb slice out of bounds")
	}
	buf := make([]byte, n)
	if n == 0 {
		return buf, nil
	}
	if _, err := r.file.ReadAt(buf, off); err != nil {
		return nil, err
	}
	return buf, nil
}

func (r *mmdbReader) decodeAtLocked(off int64, depth int) (any, int64, error) {
	if depth > 16 || off < 0 || off >= r.fileLen {
		return nil, off, errors.New("mmdb decode limit")
	}
	ctrl, err := r.readByteAtLocked(off)
	if err != nil {
		return nil, off, err
	}
	off++
	typ := int(ctrl >> 5)
	if typ == 1 {
		ptrOff, nextOff, err := r.decodePointerLocked(ctrl, off)
		if err != nil {
			return nil, off, err
		}
		val, _, err := r.decodeAtLocked(int64(r.meta.dataStart)+int64(ptrOff), depth+1)
		return val, nextOff, err
	}
	if typ == 0 {
		ext, err := r.readByteAtLocked(off)
		if err != nil {
			return nil, off, err
		}
		off++
		typ = int(ext) + 7
	}
	size, off, err := r.decodeSizeLocked(ctrl, off)
	if err != nil {
		return nil, off, err
	}
	switch typ {
	case 2: // UTF-8 string
		b, err := r.readBytesAtLocked(off, size)
		return string(b), off + int64(size), err
	case 3: // IEEE-754 double
		b, err := r.readBytesAtLocked(off, 8)
		if err != nil {
			return nil, off, err
		}
		return math.Float64frombits(binary.BigEndian.Uint64(b)), off + 8, nil
	case 4: // bytes
		b, err := r.readBytesAtLocked(off, size)
		return b, off + int64(size), err
	case 5, 6, 9, 10: // uint16 / uint32 / uint64 / uint128
		b, err := r.readBytesAtLocked(off, size)
		if err != nil {
			return nil, off, err
		}
		var v uint64
		for _, x := range b {
			v = (v << 8) | uint64(x)
		}
		return v, off + int64(size), nil
	case 7: // map
		m := make(map[string]any, size)
		for i := 0; i < size; i++ {
			kVal, nextOff, err := r.decodeAtLocked(off, depth+1)
			if err != nil {
				return nil, off, err
			}
			vVal, nextOff2, err := r.decodeAtLocked(nextOff, depth+1)
			if err != nil {
				return nil, nextOff, err
			}
			if ks, ok := kVal.(string); ok {
				m[ks] = vVal
			}
			off = nextOff2
		}
		return m, off, nil
	case 8: // int32
		b, err := r.readBytesAtLocked(off, size)
		if err != nil {
			return nil, off, err
		}
		var v int32
		for _, x := range b {
			v = (v << 8) | int32(x)
		}
		return v, off + int64(size), nil
	case 11: // array
		arr := make([]any, 0, size)
		for i := 0; i < size; i++ {
			elem, nextOff, err := r.decodeAtLocked(off, depth+1)
			if err != nil {
				return nil, off, err
			}
			arr = append(arr, elem)
			off = nextOff
		}
		return arr, off, nil
	case 14: // bool
		return size != 0, off, nil
	case 15: // float32
		b, err := r.readBytesAtLocked(off, 4)
		if err != nil {
			return nil, off, err
		}
		return float64(math.Float32frombits(binary.BigEndian.Uint32(b))), off + 4, nil
	default:
		return nil, off + int64(size), nil
	}
}

func (r *mmdbReader) decodePointerLocked(ctrl byte, off int64) (uint64, int64, error) {
	ptrSize := int((ctrl >> 3) & 0x03)
	valBits := uint64(ctrl & 0x07)
	switch ptrSize {
	case 0:
		b, err := r.readByteAtLocked(off)
		return (valBits << 8) | uint64(b), off + 1, err
	case 1:
		b, err := r.readBytesAtLocked(off, 2)
		if err != nil {
			return 0, off, err
		}
		return ((valBits << 16) | uint64(b[0])<<8 | uint64(b[1])) + 2048, off + 2, nil
	case 2:
		b, err := r.readBytesAtLocked(off, 3)
		if err != nil {
			return 0, off, err
		}
		return ((valBits << 24) | uint64(b[0])<<16 | uint64(b[1])<<8 | uint64(b[2])) + 526336, off + 3, nil
	default:
		b, err := r.readBytesAtLocked(off, 4)
		if err != nil {
			return 0, off, err
		}
		return uint64(binary.BigEndian.Uint32(b)), off + 4, nil
	}
}

func (r *mmdbReader) decodeSizeLocked(ctrl byte, off int64) (int, int64, error) {
	size := int(ctrl & 0x1F)
	switch {
	case size < 29:
		return size, off, nil
	case size == 29:
		b, err := r.readByteAtLocked(off)
		return 29 + int(b), off + 1, err
	case size == 30:
		b, err := r.readBytesAtLocked(off, 2)
		if err != nil {
			return 0, off, err
		}
		return 285 + int(b[0])<<8 + int(b[1]), off + 2, nil
	default:
		b, err := r.readBytesAtLocked(off, 3)
		if err != nil {
			return 0, off, err
		}
		return 65821 + int(b[0])<<16 + int(b[1])<<8 + int(b[2]), off + 3, nil
	}
}

func extractMMDBRecord(val any) (mmdbRecord, bool) {
	m, ok := val.(map[string]any)
	if !ok {
		return mmdbRecord{}, false
	}
	var rec mmdbRecord
	pickCountry := func(sub any) {
		cm, ok := sub.(map[string]any)
		if !ok {
			return
		}
		if rec.countryCode == "" {
			if code, ok := cm["iso_code"].(string); ok {
				rec.countryCode = normalizeCountryCode(code)
			}
		}
		if rec.countryName == "" {
			if names, ok := cm["names"].(map[string]any); ok {
				if zh, ok := names["zh-CN"].(string); ok && zh != "" {
					rec.countryName = zh
				} else if en, ok := names["en"].(string); ok {
					rec.countryName = en
				}
			}
		}
	}
	pickCountry(m["country"])
	pickCountry(m["registered_country"])
	if cityMap, ok := m["city"].(map[string]any); ok {
		if names, ok := cityMap["names"].(map[string]any); ok {
			if zh, ok := names["zh-CN"].(string); ok && zh != "" {
				rec.cityName = zh
			} else if en, ok := names["en"].(string); ok {
				rec.cityName = en
			}
		}
	}
	if locMap, ok := m["location"].(map[string]any); ok {
		lat, okLat := locMap["latitude"].(float64)
		lon, okLon := locMap["longitude"].(float64)
		if okLat && okLon && validCoords(lat, lon) {
			rec.lat = lat
			rec.lon = lon
			rec.hasCoords = true
		}
	}
	if rec.countryCode == "" && !rec.hasCoords {
		return mmdbRecord{}, false
	}
	return rec, true
}

func asUint64(v any) (uint64, bool) {
	u, ok := v.(uint64)
	return u, ok
}

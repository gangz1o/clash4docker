package compiler

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var mmdbMetadataMarker = []byte("\xab\xcd\xefMaxMind.com")

const (
	mmdbMetaFastTailBytes = 4 * 1024
	mmdbMetaMaxTailBytes  = 128 * 1024
	mmdbMaxNodeCount      = 1 << 28
	mmdbMaxContainerItems = 1024
	mmdbMaxStringBytes    = 64 * 1024
	mmdbMaxDecodeDepth    = 24
	mmdbWindowSize        = 256
)

// mmdbReader is a minimal, zero-dependency, low-memory MaxMind DB v2 reader backed by
// io.ReaderAt so SimulateRuleMatch evaluates ASN.mmdb and geoip.metadb/country.mmdb
// using ~8 KiB of heap instead of reading 10-18 MiB files into RAM.
type mmdbReader struct {
	r                io.ReaderAt
	size             int64
	nodeCount        uint32
	recordSize       uint16
	ipVersion        uint16
	nodeByteSize     int64
	searchTreeSize   int64
	dataSectionStart int64
}

type mmdbWindow struct {
	r     io.ReaderAt
	size  int64
	start int64
	end   int64
	buf   [mmdbWindowSize]byte
}

func (w *mmdbWindow) readByte(pos int64) (byte, error) {
	if pos < 0 || pos >= w.size {
		return 0, errors.New("mmdb read out of bounds")
	}
	if pos < w.start || pos >= w.end {
		if err := w.refill(pos); err != nil {
			return 0, err
		}
	}
	return w.buf[pos-w.start], nil
}

func (w *mmdbWindow) readFull(pos int64, dst []byte) error {
	if len(dst) == 0 {
		return nil
	}
	if pos < 0 || int64(len(dst)) > w.size-pos {
		return errors.New("mmdb read out of bounds")
	}
	if pos >= w.start && pos+int64(len(dst)) <= w.end {
		copy(dst, w.buf[pos-w.start:pos-w.start+int64(len(dst))])
		return nil
	}
	if len(dst) <= mmdbWindowSize/2 {
		if err := w.refill(pos); err != nil {
			return err
		}
		if pos+int64(len(dst)) <= w.end {
			copy(dst, w.buf[pos-w.start:pos-w.start+int64(len(dst))])
			return nil
		}
	}
	n, err := w.r.ReadAt(dst, pos)
	if n == len(dst) {
		return nil
	}
	if err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

func (w *mmdbWindow) refill(pos int64) error {
	toRead := w.size - pos
	if toRead <= 0 {
		return errors.New("mmdb read past EOF")
	}
	if toRead > mmdbWindowSize {
		toRead = mmdbWindowSize
	}
	n, err := w.r.ReadAt(w.buf[:toRead], pos)
	if n == 0 && err != nil {
		return err
	}
	w.start = pos
	w.end = pos + int64(n)
	return nil
}

func openMMDBFile(path string) (*mmdbReader, *os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() <= 0 {
		_ = f.Close()
		return nil, nil, errors.New("invalid mmdb file")
	}
	reader, err := newMMDBReader(f, info.Size())
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return reader, f, nil
}

func parseMMDB(raw []byte) (*mmdbReader, error) {
	return newMMDBReader(bytes.NewReader(raw), int64(len(raw)))
}

func newMMDBReader(r io.ReaderAt, fileSize int64) (*mmdbReader, error) {
	if fileSize <= int64(len(mmdbMetadataMarker)) {
		return nil, errors.New("mmdb file too small")
	}

	metaStart, err := findMMDBMetadataStart(r, fileSize)
	if err != nil {
		return nil, err
	}

	win := &mmdbWindow{r: r, size: fileSize}
	metaVal, _, err := decodeMMDBValue(win, metaStart, metaStart, 0)
	if err != nil {
		return nil, err
	}
	meta, ok := metaVal.(map[string]any)
	if !ok {
		return nil, errors.New("mmdb metadata is not a map")
	}

	nodeCountU64 := mmdbUint(meta["node_count"])
	recordSizeU64 := mmdbUint(meta["record_size"])
	ipVersionU64 := mmdbUint(meta["ip_version"])
	if nodeCountU64 == 0 || nodeCountU64 > mmdbMaxNodeCount {
		return nil, errors.New("invalid mmdb node_count")
	}
	if recordSizeU64 != 24 && recordSizeU64 != 28 && recordSizeU64 != 32 {
		return nil, errors.New("unsupported mmdb record_size")
	}
	if ipVersionU64 == 0 {
		ipVersionU64 = 6
	}
	if ipVersionU64 != 4 && ipVersionU64 != 6 {
		return nil, errors.New("unsupported mmdb ip_version")
	}

	nodeByteSize := int64(recordSizeU64) * 2 / 8
	// Guard against int64/uint32 multiplication overflow on corrupted MMDB metadata.
	if nodeCountU64 > uint64(fileSize)/uint64(nodeByteSize) {
		return nil, errors.New("mmdb search tree exceeds file size")
	}
	searchTreeSize := int64(nodeCountU64) * nodeByteSize
	if searchTreeSize > fileSize-16 {
		return nil, errors.New("mmdb file truncated")
	}
	dataSectionStart := searchTreeSize + 16

	return &mmdbReader{
		r:                r,
		size:             fileSize,
		nodeCount:        uint32(nodeCountU64),
		recordSize:       uint16(recordSizeU64),
		ipVersion:        uint16(ipVersionU64),
		nodeByteSize:     nodeByteSize,
		searchTreeSize:   searchTreeSize,
		dataSectionStart: dataSectionStart,
	}, nil
}

func findMMDBMetadataStart(r io.ReaderAt, fileSize int64) (int64, error) {
	// Fast path: metadata is usually < 1 KiB at the very tail of the file.
	for _, tailLimit := range []int64{mmdbMetaFastTailBytes, mmdbMetaMaxTailBytes} {
		readLen := tailLimit
		if readLen > fileSize {
			readLen = fileSize
		}
		start := fileSize - readLen
		buf := make([]byte, readLen)
		n, err := r.ReadAt(buf, start)
		if n == 0 && err != nil {
			return 0, err
		}
		if idx := bytes.LastIndex(buf[:n], mmdbMetadataMarker); idx >= 0 {
			return start + int64(idx) + int64(len(mmdbMetadataMarker)), nil
		}
		if readLen == fileSize {
			break
		}
	}
	return 0, errors.New("mmdb metadata marker not found")
}

func (r *mmdbReader) lookupRaw(ip netip.Addr) (any, bool) {
	if !ip.IsValid() {
		return nil, false
	}
	ip = ip.Unmap()
	var addrBuf [16]byte
	var bitCount int
	if r.ipVersion == 4 {
		if !ip.Is4() {
			return nil, false
		}
		v4 := ip.As4()
		copy(addrBuf[:4], v4[:])
		bitCount = 32
	} else {
		if ip.Is4() {
			// MaxMind DB v2 stores IPv4 addresses under ::/96 in IPv6 trees.
			v4 := ip.As4()
			copy(addrBuf[12:], v4[:])
		} else {
			addrBuf = ip.As16()
		}
		bitCount = 128
	}

	var node uint32
	var recBuf [8]byte
	for bit := 0; bit < bitCount; bit++ {
		if node >= r.nodeCount {
			break
		}
		bitVal := (addrBuf[bit>>3] >> uint(7-(bit&7))) & 1
		next, ok := r.readRecord(node, bitVal == 1, &recBuf)
		if !ok {
			return nil, false
		}
		node = next
	}
	if node <= r.nodeCount {
		return nil, false
	}
	offset := r.searchTreeSize + int64(node-r.nodeCount)
	if offset < r.dataSectionStart || offset >= r.size {
		return nil, false
	}
	win := &mmdbWindow{r: r.r, size: r.size}
	val, _, err := decodeMMDBValue(win, r.dataSectionStart, offset, 0)
	if err != nil {
		return nil, false
	}
	return val, true
}

func (r *mmdbReader) readRecord(node uint32, right bool, scratch *[8]byte) (uint32, bool) {
	off := int64(node) * r.nodeByteSize
	if off < 0 || off+r.nodeByteSize > r.searchTreeSize {
		return 0, false
	}
	b := scratch[:r.nodeByteSize]
	n, err := r.r.ReadAt(b, off)
	if n != len(b) || (err != nil && !errors.Is(err, io.EOF)) {
		return 0, false
	}
	switch r.recordSize {
	case 24:
		if !right {
			return uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2]), true
		}
		return uint32(b[3])<<16 | uint32(b[4])<<8 | uint32(b[5]), true
	case 28:
		mid := b[3]
		if !right {
			return uint32(mid>>4)<<24 | uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2]), true
		}
		return uint32(mid&0x0f)<<24 | uint32(b[4])<<16 | uint32(b[5])<<8 | uint32(b[6]), true
	case 32:
		if !right {
			return binary.BigEndian.Uint32(b[0:4]), true
		}
		return binary.BigEndian.Uint32(b[4:8]), true
	default:
		return 0, false
	}
}

func decodeMMDBValue(win *mmdbWindow, base, pos int64, depth int) (any, int64, error) {
	if depth > mmdbMaxDecodeDepth || pos < 0 || pos >= win.size {
		return nil, pos, errors.New("mmdb decode out of bounds")
	}
	ctrl, err := win.readByte(pos)
	if err != nil {
		return nil, pos, err
	}
	pos++
	typ := int(ctrl >> 5)
	size := int(ctrl & 0x1f)

	if typ == 1 { // Pointer
		ptrSize := (ctrl >> 3) & 0x03
		v := uint32(ctrl & 0x07)
		var b [4]byte
		var ptr uint32
		switch ptrSize {
		case 0:
			if err := win.readFull(pos, b[:1]); err != nil {
				return nil, pos, err
			}
			ptr = (v << 8) | uint32(b[0])
			pos++
		case 1:
			if err := win.readFull(pos, b[:2]); err != nil {
				return nil, pos, err
			}
			ptr = ((v << 16) | uint32(b[0])<<8 | uint32(b[1])) + 2048
			pos += 2
		case 2:
			if err := win.readFull(pos, b[:3]); err != nil {
				return nil, pos, err
			}
			ptr = ((v << 24) | uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])) + 526336
			pos += 3
		case 3:
			if err := win.readFull(pos, b[:4]); err != nil {
				return nil, pos, err
			}
			ptr = binary.BigEndian.Uint32(b[:4])
			pos += 4
		}
		target := base + int64(ptr)
		val, _, err := decodeMMDBValue(win, base, target, depth+1)
		return val, pos, err
	}

	if typ == 0 { // Extended type
		ext, err := win.readByte(pos)
		if err != nil {
			return nil, pos, err
		}
		typ = 7 + int(ext)
		pos++
	}

	var sb [3]byte
	switch size {
	case 29:
		if err := win.readFull(pos, sb[:1]); err != nil {
			return nil, pos, err
		}
		size = 29 + int(sb[0])
		pos++
	case 30:
		if err := win.readFull(pos, sb[:2]); err != nil {
			return nil, pos, err
		}
		size = 285 + int(binary.BigEndian.Uint16(sb[:2]))
		pos += 2
	case 31:
		if err := win.readFull(pos, sb[:3]); err != nil {
			return nil, pos, err
		}
		size = 65821 + (int(sb[0])<<16 | int(sb[1])<<8 | int(sb[2]))
		pos += 3
	}

	switch typ {
	case 2: // UTF-8 string
		if size > mmdbMaxStringBytes || int64(size) > win.size-pos {
			return nil, pos, errors.New("mmdb invalid string size")
		}
		buf := make([]byte, size)
		if err := win.readFull(pos, buf); err != nil {
			return nil, pos, err
		}
		return string(buf), pos + int64(size), nil
	case 3: // Double
		if 8 > win.size-pos {
			return nil, pos, errors.New("mmdb truncated double")
		}
		return nil, pos + 8, nil
	case 4: // Bytes
		if size > mmdbMaxStringBytes || int64(size) > win.size-pos {
			return nil, pos, errors.New("mmdb invalid bytes size")
		}
		buf := make([]byte, size)
		if err := win.readFull(pos, buf); err != nil {
			return nil, pos, err
		}
		return buf, pos + int64(size), nil
	case 5, 6, 9: // uint16, uint32, uint64
		if size > 8 || int64(size) > win.size-pos {
			return nil, pos, errors.New("mmdb invalid uint size")
		}
		var ubuf [8]byte
		if err := win.readFull(pos, ubuf[:size]); err != nil {
			return nil, pos, err
		}
		var v uint64
		for i := 0; i < size; i++ {
			v = (v << 8) | uint64(ubuf[i])
		}
		return v, pos + int64(size), nil
	case 7: // Map
		if size > mmdbMaxContainerItems {
			return nil, pos, errors.New("mmdb map exceeds item limit")
		}
		m := make(map[string]any, min(size, 16))
		for i := 0; i < size; i++ {
			kVal, nextPos, err := decodeMMDBValue(win, base, pos, depth+1)
			if err != nil {
				return nil, nextPos, err
			}
			vVal, nextPos2, err := decodeMMDBValue(win, base, nextPos, depth+1)
			if err != nil {
				return nil, nextPos2, err
			}
			if ks, ok := kVal.(string); ok {
				m[ks] = vVal
			}
			pos = nextPos2
		}
		return m, pos, nil
	case 8, 10, 15: // int32, uint128, float
		if size > 16 || int64(size) > win.size-pos {
			return nil, pos, errors.New("mmdb invalid scalar size")
		}
		return nil, pos + int64(size), nil
	case 11, 12: // Array / container
		if size > mmdbMaxContainerItems {
			return nil, pos, errors.New("mmdb array exceeds item limit")
		}
		arr := make([]any, 0, min(size, 16))
		for i := 0; i < size; i++ {
			el, nextPos, err := decodeMMDBValue(win, base, pos, depth+1)
			if err != nil {
				return nil, nextPos, err
			}
			arr = append(arr, el)
			pos = nextPos
		}
		return arr, pos, nil
	case 13: // End marker
		return nil, pos, nil
	case 14: // Boolean
		return size != 0, pos, nil
	default:
		return nil, pos, errors.New("mmdb unknown type")
	}
}

func mmdbUint(v any) uint64 {
	if u, ok := v.(uint64); ok {
		return u
	}
	return 0
}

// FindAssetCaseInsensitive locates a non-empty regular file (or symlink target) inside dir
// using case-insensitive filename matching (aligning with Mihomo's asset path resolution).
func FindAssetCaseInsensitive(dir, filename string) string {
	if strings.TrimSpace(dir) == "" || strings.TrimSpace(filename) == "" {
		return ""
	}
	direct := filepath.Join(dir, filename)
	if info, err := os.Stat(direct); err == nil && !info.IsDir() && info.Size() > 0 {
		return direct
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(entry.Name(), filename) {
			continue
		}
		p := filepath.Join(dir, entry.Name())
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Size() > 0 {
			return p
		}
	}
	return ""
}

// LookupASNInDir looks up an IP's ASN and organization using ASN.mmdb inside configDir.
func LookupASNInDir(configDir string, ip netip.Addr) (asn string, org string, ok bool) {
	path := FindAssetCaseInsensitive(configDir, "ASN.mmdb")
	if path == "" {
		return "", "", false
	}
	reader, f, err := openMMDBFile(path)
	if err != nil {
		return "", "", false
	}
	defer f.Close()
	return reader.LookupASN(ip)
}

func (r *mmdbReader) LookupASN(ip netip.Addr) (asn string, org string, ok bool) {
	val, found := r.lookupRaw(ip)
	if !found {
		return "", "", false
	}
	m, ok := val.(map[string]any)
	if !ok {
		return "", "", false
	}
	num := mmdbUint(m["autonomous_system_number"])
	if num == 0 {
		return "", "", false
	}
	orgStr, _ := m["autonomous_system_organization"].(string)
	return strconv.FormatUint(num, 10), strings.TrimSpace(orgStr), true
}

// LookupGeoIPCodesInDir looks up GeoIP tags/country codes using geoip.metadb or country.mmdb inside configDir.
func LookupGeoIPCodesInDir(configDir string, ip netip.Addr) (codes []string, ok bool) {
	for _, filename := range []string{"geoip.metadb", "country.mmdb"} {
		path := FindAssetCaseInsensitive(configDir, filename)
		if path == "" {
			continue
		}
		reader, f, err := openMMDBFile(path)
		if err != nil {
			continue
		}
		res, found := reader.LookupGeoIPCodes(ip)
		_ = f.Close()
		if found {
			return res, true
		}
	}
	return nil, false
}

func (r *mmdbReader) LookupGeoIPCodes(ip netip.Addr) (codes []string, ok bool) {
	val, found := r.lookupRaw(ip)
	if !found {
		return nil, false
	}
	switch v := val.(type) {
	case string:
		if s := strings.TrimSpace(v); s != "" {
			return []string{strings.ToUpper(s)}, true
		}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.ToUpper(strings.TrimSpace(s)))
			}
		}
		if len(out) > 0 {
			return out, true
		}
	case map[string]any:
		if c, ok := v["country"].(map[string]any); ok {
			if iso, ok := c["iso_code"].(string); ok && strings.TrimSpace(iso) != "" {
				return []string{strings.ToUpper(strings.TrimSpace(iso))}, true
			}
		}
		if rc, ok := v["registered_country"].(map[string]any); ok {
			if iso, ok := rc["iso_code"].(string); ok && strings.TrimSpace(iso) != "" {
				return []string{strings.ToUpper(strings.TrimSpace(iso))}, true
			}
		}
	}
	return nil, false
}

package diagnostics

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const capNetAdminBit = 12

type GeodataStatus struct {
	GeoIPMetaDB bool `json:"geoipMetadb"`
	GeoSiteDat  bool `json:"geositeDat"`
	CountryMMDB bool `json:"countryMmdb"`
	SmartModel  bool `json:"smartModel"`
}

type Report struct {
	ConfigDirWritable bool          `json:"configDirWritable"`
	TunDevicePresent  bool          `json:"tunDevicePresent"`
	HasNetAdmin       bool          `json:"hasNetAdmin"`
	TunReady          bool          `json:"tunReady"`
	Geodata           GeodataStatus `json:"geodata"`
	HooksCount        int           `json:"hooksCount"`
}

func Probe(configDir, hooksDir string, readOnly bool) Report {
	tunDev := fileExists("/dev/net/tun")
	netAdmin := hasCapNetAdmin()
	geodata := GeodataStatus{
		GeoIPMetaDB: fileExists(filepath.Join(configDir, "geoip.metadb")),
		GeoSiteDat:  fileExists(filepath.Join(configDir, "geosite.dat")),
		CountryMMDB: fileExists(filepath.Join(configDir, "country.mmdb")),
		SmartModel:  fileExists(filepath.Join(configDir, "Model.bin")),
	}
	return Report{
		ConfigDirWritable: !readOnly,
		TunDevicePresent:  tunDev,
		HasNetAdmin:       netAdmin,
		TunReady:          tunDev && netAdmin,
		Geodata:           geodata,
		HooksCount:        countExecutableHooks(hooksDir),
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func hasCapNetAdmin() bool {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "CapEff:") {
			continue
		}
		hexStr := strings.TrimSpace(strings.TrimPrefix(line, "CapEff:"))
		mask, err := strconv.ParseUint(hexStr, 16, 64)
		if err != nil {
			return false
		}
		return (mask & (1 << capNetAdminBit)) != 0
	}
	return false
}

func countExecutableHooks(dir string) int {
	if dir == "" {
		return 0
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.Mode()&0o111 != 0 {
			count++
		}
	}
	return count
}

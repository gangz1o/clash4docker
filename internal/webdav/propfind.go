package webdav

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

type davMultistatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href      string        `xml:"href"`
	Propstats []davPropstat `xml:"propstat"`
}

type davPropstat struct {
	Status string  `xml:"status"`
	Prop   davProp `xml:"prop"`
}

type davProp struct {
	ResourceType  davResourceType `xml:"resourcetype"`
	ContentLength string          `xml:"getcontentlength"`
	LastModified  string          `xml:"getlastmodified"`
	ETag          string          `xml:"getetag"`
}

type davResourceType struct {
	Collection *struct{} `xml:"collection"`
}

func parsePropfindXML(data []byte, selfPath, relDir string) ([]RemoteEntry, error) {
	var ms davMultistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("解析 WebDAV 目录列表失败: %w", err)
	}

	out := make([]RemoteEntry, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		hrefPath := extractHrefPath(r.Href)
		trimmed := strings.TrimRight(hrefPath, "/")
		if trimmed == "" || trimmed == selfPath {
			continue
		}
		name := path.Base(trimmed)
		if name == "" || name == "." || name == "/" {
			continue
		}

		var entry RemoteEntry
		entry.Name = name
		if relDir != "" {
			entry.Path = relDir + "/" + name
		} else {
			entry.Path = name
		}
		entry.IsDir = strings.HasSuffix(hrefPath, "/")

		for _, ps := range r.Propstats {
			if ps.Status != "" && !strings.Contains(ps.Status, " 200 ") {
				continue
			}
			if ps.Prop.ResourceType.Collection != nil {
				entry.IsDir = true
			}
			if sz := strings.TrimSpace(ps.Prop.ContentLength); sz != "" {
				if n, err := strconv.ParseInt(sz, 10, 64); err == nil && n >= 0 {
					entry.Size = n
				}
			}
			if lm := strings.TrimSpace(ps.Prop.LastModified); lm != "" {
				if t, ok := parseDAVTime(lm); ok {
					entry.LastModified = t.UTC()
				}
			}
			if etag := strings.TrimSpace(ps.Prop.ETag); etag != "" {
				entry.ETag = strings.Trim(etag, `"`)
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func extractHrefPath(href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}
	if u, err := url.Parse(href); err == nil && u.Path != "" {
		return u.Path
	}
	if unescaped, err := url.PathUnescape(href); err == nil {
		return unescaped
	}
	return href
}

func parseDAVTime(raw string) (time.Time, bool) {
	layouts := []string{
		http.TimeFormat,
		time.RFC1123,
		time.RFC1123Z,
		time.RFC3339,
		time.RFC3339Nano,
		"Mon, 2 Jan 2006 15:04:05 GMT",
		"Mon, 2 Jan 2006 15:04:05 -0700",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

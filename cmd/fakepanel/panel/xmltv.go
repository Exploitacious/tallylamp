package panel

import (
	"bufio"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a Builder never fails to write
	return b.String()
}

// xmltv streams the guide, gzipped when the client accepts it, or as a .gz
// body with gz=1, as some providers serve it.
func (p *Panel) xmltv(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if _, ok := p.account(q.Get("username"), q.Get("password")); !ok {
		http.Error(w, "not allowed", http.StatusUnauthorized)
		return
	}
	if refuse(w, p.fault("api")) {
		return
	}
	var out io.Writer = w
	w.Header().Set("Content-Type", "application/xml")
	encoded := strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
	if q.Get("gz") == "1" {
		w.Header().Set("Content-Type", "application/gzip")
		encoded = true
	} else if encoded {
		w.Header().Set("Content-Encoding", "gzip")
	}
	if encoded {
		zw, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
		if err != nil {
			http.Error(w, "compression failed", http.StatusInternalServerError)
			return
		}
		defer closeQuietly(zw)
		out = zw
	}
	bw := bufio.NewWriterSize(out, 64<<10)
	defer func() { _ = bw.Flush() }() // a client gone mid-answer is its own report

	root := base(r)
	bw.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<tv generator-info-name="Tallylamp fakepanel">` + "\n")
	for _, ch := range p.cat.Channels {
		icon := ""
		if !ch.NoIcon {
			icon = fmt.Sprintf("%s/api/channels/logos/%d/cache/", root, ch.Brand.LogoID)
		}
		fmt.Fprintf(bw, "  <channel id=\"%d\">\n    <display-name>%s</display-name>\n    <icon src=\"%s\" />\n  </channel>\n",
			ch.Num, escape(p.name(ch)), icon)
	}
	const layout = "20060102150405 -0700"
	from, to := p.cat.GuideWindow()
	for _, ch := range p.cat.Channels {
		if r.Context().Err() != nil {
			return
		}
		p.programmes(ch, from, to, func(e catalog.Programme) {
			fmt.Fprintf(bw, "  <programme start=\"%s\" stop=\"%s\" channel=\"%d\">\n    <title>%s</title>\n",
				e.Start.UTC().Format(layout), e.Stop.UTC().Format(layout), ch.Num, escape(e.Title))
			if e.Sub != "" {
				fmt.Fprintf(bw, "    <sub-title>%s</sub-title>\n", escape(e.Sub))
			}
			if e.Desc != "" {
				fmt.Fprintf(bw, "    <desc>%s</desc>\n", escape(e.Desc))
			}
			if e.Host != "" {
				fmt.Fprintf(bw, "    <credits>\n      <presenter>%s</presenter>\n    </credits>\n", escape(e.Host))
			}
			if e.Aired != "" {
				fmt.Fprintf(bw, "    <date>%s</date>\n", escape(e.Aired))
			}
			if e.Category != "" {
				fmt.Fprintf(bw, "    <category>%s</category>\n", escape(e.Category))
			}
			if e.Episode != "" {
				fmt.Fprintf(bw, "    <episode-num system=\"onscreen\">%s</episode-num>\n", escape(e.Episode))
			}
			if e.Repeat {
				bw.WriteString("    <previously-shown />\n")
			}
			if e.Premiere {
				bw.WriteString("    <premiere />\n")
			}
			if e.New {
				bw.WriteString("    <new />\n")
			}
			if e.Live {
				bw.WriteString("    <live />\n")
			}
			bw.WriteString("  </programme>\n")
		})
	}
	bw.WriteString("</tv>\n")
}

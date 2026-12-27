package panel

import (
	"bufio"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a Builder never fails to write
	return b.String()
}

// body is where a guide is written to: gzipped when the client accepts it, or as a .gz body with
// gz=1. done sends what is left.
func body(w http.ResponseWriter, r *http.Request) (out *bufio.Writer, done func()) {
	w.Header().Set("Content-Type", "application/xml")
	if r.URL.Query().Get("gz") == "1" {
		w.Header().Set("Content-Type", "application/gzip")
	} else if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
	} else {
		out = bufio.NewWriterSize(w, 64<<10)
		return out, func() { _ = out.Flush() } // a client gone mid-answer is its own report
	}
	zw, _ := gzip.NewWriterLevel(w, gzip.BestSpeed) // it refuses only a level there is not
	out = bufio.NewWriterSize(zw, 64<<10)
	return out, func() {
		_ = out.Flush()
		closeQuietly(zw)
	}
}

const xmltvTime = "20060102150405 -0700"

// programme writes one entry for the channel id.
func programme(bw *bufio.Writer, id string, e catalog.Programme) {
	fmt.Fprintf(bw, "  <programme start=\"%s\" stop=\"%s\" channel=\"%s\">\n    <title>%s</title>\n",
		e.Start.UTC().Format(xmltvTime), e.Stop.UTC().Format(xmltvTime), id, escape(e.Title))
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
}

// another is a guide by somebody else than the provider: its own numbers and plain names, and programs also for channels of
// which the provider lists nothing but their name. It reaches four days further, and takes no account.
func (p *Panel) another(w http.ResponseWriter, r *http.Request) {
	if refuse(w, p.fault("guide")) {
		return
	}
	bw, done := body(w, r)
	defer done()
	bw.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<tv generator-info-name="Meridian Listings">` + "\n")
	list := p.cat.Another()
	for _, c := range list {
		fmt.Fprintf(bw, "  <channel id=\"%s\">\n    <display-name>%s</display-name>\n  </channel>\n", c.ID, escape(c.Name))
	}
	from, to := p.cat.GuideWindow()
	for _, c := range list {
		if r.Context().Err() != nil {
			return
		}
		p.cat.AnotherDay(c, from, to.Add(4*24*time.Hour), func(e catalog.Programme) { programme(bw, c.ID, e) })
	}
	bw.WriteString("</tv>\n")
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
	bw, done := body(w, r)
	defer done()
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
	from, to := p.cat.GuideWindow()
	for _, ch := range p.cat.Channels {
		if r.Context().Err() != nil {
			return
		}
		p.programmes(ch, from, to, func(e catalog.Programme) {
			programme(bw, strconv.Itoa(ch.Num), e)
		})
	}
	bw.WriteString("</tv>\n")
}

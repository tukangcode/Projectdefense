package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

//go:embed templates/*.html templates/admin/*.html
var templateFS embed.FS

// radiusOptions are the search distances (miles) offered for a missing-child
// alert. Kept in the web package so the template and the validator agree.
var radiusOptions = []int{1, 2, 3, 5, 8, 10, 15, 20, 25, 30, 40, 50}

// kcdCustomIcons lists the names available in the custom sprite
// (web/static/img/kcd-icons.svg). A category or area type whose icon name
// appears here renders the custom line icon; anything else falls back to
// Bootstrap Icons, so existing DB values keep working.
var kcdCustomIcons = map[string]bool{
	"gang":              true,
	"risk":              true,
	"eco":               true,
	"fish":              true,
	"market":            true,
	"supermarket":       true,
	"tumpah":            true,
	"distributor":       true,
	"producer":          true,
	"shield-heart":      true,
	"report":            true,
	"power":             true,
	"water":             true,
	"fire":              true,
	"crash":             true,
	"riot":              true,
	"police":            true,
	"aparat":            true,
	"road":              true,
	"alert":             true,
	"theft":             true,
	"question":          true,
	"economic-activity": true,
	"demonstration":     true,
	"raid":              true,
	"gunfire":           true,
	"amber":             true,
	"robbery":           true,
	"mental-health":     true,
	"refugee":           true,
	"airstrike":         true,
	"infantry":          true,
	"military-vehicle":  true,
}

// kcdIconHTML renders an inline SVG <use> reference for custom icons, or a
// Bootstrap <i> for everything else. The name is whitelisted/normalized, so
// it is safe to interpolate.
func kcdIconHTML(icon string) template.HTML {
	icon = strings.TrimSpace(icon)
	icon = strings.TrimPrefix(icon, "bi-")
	icon = strings.TrimPrefix(icon, "bi")
	icon = strings.TrimPrefix(icon, "-")
	if icon == "" {
		icon = "geo-alt"
	}
	if kcdCustomIcons[icon] {
		return template.HTML(`<svg class="kcd-svg-icon" aria-hidden="true"><use href="` + template.HTMLEscapeString(assetURL("img/kcd-icons.svg")) + `#` + icon + `"></use></svg>`)
	}
	return template.HTML(`<i class="bi bi-` + template.HTMLEscapeString(icon) + `" aria-hidden="true"></i>`)
}

// AssetVersion is a content fingerprint of web/static, appended to asset URLs
// as ?v=... so a proxy that caches static files for hours does not keep serving
// an old script after a deploy. Set once at startup.
var AssetVersion string

// assetURL builds a cache-busted absolute path for a static asset, honouring the
// mount prefix: asset "js/main.js" → "/kcd/static/js/main.js?v=ab12cd34".
func assetURL(rel string) string {
	u := BasePath + "/static/" + strings.TrimPrefix(rel, "/")
	if AssetVersion != "" {
		u += "?v=" + AssetVersion
	}
	return u
}

var funcs = template.FuncMap{
	"asset":         assetURL,
	"radiusOptions": func() []int { return radiusOptions },
	// radiusLabel renders a *float64 radius as "15 mil" without exposing the
	// pointer to printf (which would print the address).
	"radiusLabel": func(p *float64) string {
		if p == nil {
			return ""
		}
		return strconv.FormatFloat(*p, 'f', 0, 64) + " mil"
	},
	// radiusSelected reports whether a stored radius matches an option value.
	"radiusSelected": func(p *float64, opt int) bool {
		return p != nil && int(*p+0.5) == opt
	},
	// radiusSelectedStr is radiusSelected for a form value kept as a string. It
	// accepts any because a template map lookup for a missing key yields an
	// invalid value, which cannot be passed to a string parameter.
	"radiusSelectedStr": func(v any, opt int) bool {
		s, ok := v.(string)
		if !ok {
			return false
		}
		return strings.TrimSpace(s) == strconv.Itoa(opt)
	},
	// radiusNum renders a *float64 radius as a bare number for JavaScript.
	"radiusNum": func(p *float64) string {
		if p == nil {
			return "0"
		}
		return strconv.FormatFloat(*p, 'f', 0, 64)
	},
	"dict": func(values ...any) map[string]any {
		m := make(map[string]any, len(values)/2)
		for i := 0; i+1 < len(values); i += 2 {
			k, _ := values[i].(string)
			m[k] = values[i+1]
		}
		return m
	},
	"statusLabel": func(s string) string {
		m := map[string]string{
			"belum_diverifikasi": "Belum Diverifikasi",
			"diverifikasi":       "Diverifikasi",
			"berlangsung":        "Berlangsung",
			"selesai":            "Selesai",
		}
		if v, ok := m[s]; ok {
			return v
		}
		return s
	},
	"statusBadge": func(s string) string {
		m := map[string]string{
			"belum_diverifikasi": "kcd-status--pending",
			"diverifikasi":       "kcd-status--verified",
			"berlangsung":        "kcd-status--ongoing",
			"selesai":            "kcd-status--done",
		}
		if v, ok := m[s]; ok {
			return v
		}
		return "kcd-status--pending"
	},
	// safeHTML renders stored CMS/area HTML. It is not a full sanitizer: it only
	// strips the constructs that execute script (see sanitizeRichHTML). Staff
	// still author the markup, but a moderator can no longer plant a script that
	// runs in a superadmin's browser.
	"safeHTML": func(s string) template.HTML {
		return template.HTML(SanitizeRichHTML(s))
	},
	"facilityLabel": func(t string) string {
		return strings.ReplaceAll(t, "_", " ")
	},
	"biIcon": func(icon string) string {
		icon = strings.TrimSpace(icon)
		icon = strings.TrimPrefix(icon, "bi-")
		icon = strings.TrimPrefix(icon, "bi")
		if icon == "" {
			return "geo-alt"
		}
		return strings.TrimPrefix(icon, "-")
	},
	"kcdIcon": kcdIconHTML,
	"formatDT": func(s string) string {
		layouts := []string{
			"2006-01-02 15:04:05",
			time.RFC3339,
			"2006-01-02T15:04",
			"2006-01-02 15:04",
		}
		for _, l := range layouts {
			if t, err := time.Parse(l, s); err == nil {
				return t.Format("02 Jan 2006 15:04")
			}
		}
		return s
	},
	"trunc": func(s string, n int) string {
		r := []rune(s)
		if len(r) <= n {
			return s
		}
		return string(r[:n]) + "..."
	},
	"querySet": func(q url.Values, key, val string) string {
		cp := make(url.Values, len(q)+1)
		for k, vs := range q {
			cp[k] = append([]string{}, vs...)
		}
		if val == "" {
			cp.Del(key)
		} else {
			cp.Set(key, val)
		}
		return cp.Encode()
	},
	"add":  func(a, b int) int { return a + b },
	"mult": func(a, b int) int { return a * b },
	"div": func(a, b int) int {
		if b == 0 {
			return 0
		}
		return a / b
	},
	"pageWindow": func(current, total int) []int {
		if total < 1 {
			return nil
		}
		start := current - 2
		if start < 1 {
			start = 1
		}
		end := start + 4
		if end > total {
			end = total
			start = end - 4
			if start < 1 {
				start = 1
			}
		}
		out := make([]int, 0, end-start+1)
		for i := start; i <= end; i++ {
			out = append(out, i)
		}
		return out
	},
	"sub": func(a, b int) int { return a - b },
	"seq": func(start, end int) []int {
		if end < start {
			return nil
		}
		out := make([]int, 0, end-start+1)
		for i := start; i <= end; i++ {
			out = append(out, i)
		}
		return out
	},
	"safeURL": func(s string) template.URL {
		return template.URL(s)
	},
	// jsVal marshals any value to a JSON literal that is safe to inline in a
	// <script> block. Strings get quoted and escaped — never emit a bare Go
	// string into JS, that produced `var x = gang;` and killed the page script.
	"jsVal": func(v any) template.JS {
		b, err := json.Marshal(v)
		if err != nil {
			return template.JS("null")
		}
		return template.JS(b)
	},
	// geoJSONJS inlines a stored GeoJSON string as a JS object (or null). It goes
	// through json.Marshal, like jsVal, so angle brackets become \u003c. json.Compact
	// leaves them literal, which let a "</script>" inside the GeoJSON break out
	// of the inline script block.
	"geoJSONJS": func(s string) template.JS {
		s = strings.TrimSpace(s)
		if len(s) < 3 {
			return template.JS("null")
		}
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			return template.JS("null")
		}
		b, err := json.Marshal(v)
		if err != nil {
			return template.JS("null")
		}
		return template.JS(b)
	},
	"hasGeo": func(s string) bool { return len(strings.TrimSpace(s)) > 2 },
	"intVal": func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	},
	"floatVal": func(p *float64) float64 {
		if p == nil {
			return 0
		}
		return *p
	},
	"aqiClass": func(p *int) string {
		if p == nil {
			return "is-good"
		}
		switch {
		case *p <= 50:
			return "is-good"
		case *p <= 100:
			return "is-mod"
		case *p <= 150:
			return "is-sens"
		default:
			return "is-bad"
		}
	},
}

var richHTMLAllowedTags = map[string]bool{
	"p": true, "br": true, "hr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"strong": true, "b": true, "em": true, "i": true, "u": true, "s": true,
	"del": true, "ins": true, "mark": true, "small": true, "sub": true, "sup": true,
	"code": true, "pre": true, "blockquote": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"a": true, "span": true, "div": true,
	"table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "th": true, "td": true, "caption": true,
	"figure": true, "figcaption": true, "img": true,
}

var richHTMLVoidTags = map[string]bool{
	"br": true, "hr": true, "img": true,
}

var richHTMLDropSubtreeTags = map[string]bool{
	"script": true, "style": true, "iframe": true, "object": true, "embed": true,
	"svg": true, "math": true, "form": true, "input": true, "button": true,
	"textarea": true, "select": true, "meta": true, "link": true, "base": true,
	"noscript": true, "template": true, "applet": true, "audio": true, "video": true,
}

func isSafeRichURL(raw string, allowMailTel bool) bool {
	u := strings.TrimSpace(raw)
	if u == "" {
		return false
	}
	// Reject ASCII control chars or backslashes that browsers may normalize.
	for _, r := range u {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return false
		}
	}
	if strings.HasPrefix(u, "#") || (strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//")) {
		return true
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return true
	case "mailto", "tel":
		return allowMailTel
	default:
		return false
	}
}

func writeSanitizedNode(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(html.EscapeString(n.Data))
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		if richHTMLDropSubtreeTags[tag] {
			return
		}
		if !richHTMLAllowedTags[tag] {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				writeSanitizedNode(b, c)
			}
			return
		}
		b.WriteByte('<')
		b.WriteString(tag)
		hasBlankTarget := false
		hasRel := false
		for _, attr := range n.Attr {
			if attr.Namespace != "" {
				continue
			}
			key := strings.ToLower(attr.Key)
			val := strings.TrimSpace(attr.Val)
			allowed := false
			switch key {
			case "class", "title", "aria-label", "aria-hidden", "colspan", "rowspan", "scope":
				allowed = true
			case "href":
				allowed = tag == "a" && isSafeRichURL(val, true)
			case "target":
				if tag == "a" && (val == "_blank" || val == "_self") {
					allowed = true
					if val == "_blank" {
						hasBlankTarget = true
					}
				}
			case "rel":
				if tag == "a" {
					allowed = true
					hasRel = true
				}
			case "src":
				allowed = tag == "img" && isSafeRichURL(val, false)
			case "alt", "width", "height", "loading":
				allowed = tag == "img"
			}
			if !allowed {
				continue
			}
			b.WriteByte(' ')
			b.WriteString(key)
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(val))
			b.WriteByte('"')
		}
		if hasBlankTarget && !hasRel {
			b.WriteString(` rel="noopener noreferrer"`)
		}
		b.WriteByte('>')
		if richHTMLVoidTags[tag] {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			writeSanitizedNode(b, c)
		}
		b.WriteString("</")
		b.WriteString(tag)
		b.WriteByte('>')
	case html.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			writeSanitizedNode(b, c)
		}
	}
}

// SanitizeRichHTML parses stored CMS HTML and emits only an explicit allowlist
// of formatting tags, safe attributes, and http(s)/relative URLs.
func SanitizeRichHTML(s string) string {
	ctx := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(s), ctx)
	if err != nil {
		return html.EscapeString(s)
	}
	var b strings.Builder
	for _, n := range nodes {
		writeSanitizedNode(&b, n)
	}
	return b.String()
}

type Templates struct {
	t *template.Template
}

// BasePath is the URL prefix the app is mounted under, such as "/kcd".
// Empty means the root. Handlers set it once at startup; templates reach it
// through the {{base}} function and static scripts through window.KCD_BASE,
// which head_common injects.
var BasePath string

func Load() (*Templates, error) {
	_, err := os.Stat("web/static/vendor/versions.json")
	localUI := err == nil
	funcs["localUI"] = func() bool { return localUI }
	funcs["base"] = func() string { return BasePath }
	t, err := template.New("").Funcs(funcs).ParseFS(templateFS,
		"templates/*.html",
		"templates/admin/*.html",
	)
	if err != nil {
		return nil, err
	}
	return &Templates{t: t}, nil
}

// Render executes the template into a buffer first. Writing straight to the
// response would leave a half-rendered page behind when a template fails
// mid-execution, which is far worse for a reader than a clean 500.
func (t *Templates) Render(w io.Writer, name string, data any) error {
	var buf bytes.Buffer
	if err := t.t.ExecuteTemplate(&buf, name, data); err != nil {
		return err
	}
	_, err := buf.WriteTo(w)
	return err
}


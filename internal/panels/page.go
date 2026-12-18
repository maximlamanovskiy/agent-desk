package panels

import "net/url"

type Page struct {
	Origin, Section, Code, File string
}

func (p Page) address(host, target string) string {
	q := url.Values{"section": {p.Section}, "host": {host}}
	if target != "" {
		q.Set("target", target)
	}
	return p.Origin + "/?" + q.Encode() + "#" + p.Code
}

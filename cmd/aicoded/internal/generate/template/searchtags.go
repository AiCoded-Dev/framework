package template

import "strings"

// clearance is how a value in an attribute of a search or sharing tag is escaped.
type clearance int

const (
	clearNone clearance = iota
	clearText
	clearURL
)

// metaNames and metaProperties are the <meta> names and properties whose content takes a value.
var (
	metaNames      = map[string]clearance{"description": clearText, "robots": clearText}
	metaProperties = map[string]clearance{
		"og:title": clearText, "og:description": clearText, "og:type": clearText, "og:locale": clearText,
		"og:locale:alternate": clearText, "og:site_name": clearText, "og:image:alt": clearText,
		"og:image:width": clearText, "og:image:height": clearText, "twitter:card": clearText,
		"twitter:title": clearText, "twitter:description": clearText, "twitter:image:alt": clearText,
		"og:url": clearURL, "og:image": clearURL, "twitter:image": clearURL,
	}
	linkRels = map[string]bool{"canonical": true, "alternate": true}
)

// searchTagForms names, for an E-GEN-027 message, the forms of a tag that take values.
var searchTagForms = map[string]string{
	"meta": `; only content takes one, on a <meta> with no other attribute but name="description", name="robots" or a listed og: or twitter: property`,
	"link": `; only href and hreflang take one, on a <link rel="canonical"> or <link rel="alternate"> with no other attribute`,
}

// searchTagFix is the fix of E-GEN-027 on a <meta> or <link>.
const searchTagFix = `put the value in content of <meta property="og:title"> or href of <link rel="canonical">, or write the attribute without {{ }}`

// searchTagAttrs returns the attributes of a <meta> or <link> that may take a value and how each
// is escaped, or nil when the element is not one of the search and sharing tags: a <meta> with
// only content and a listed name or property, or a <link> with only href, hreflang and rel
// canonical or alternate. Directives do not count.
func searchTagAttrs(tag string, attrs []tagAttr) map[string]clearance {
	if tag != "meta" && tag != "link" {
		return nil
	}
	byName := map[string]string{}
	for _, a := range attrs {
		if !strings.HasPrefix(a.name, "ssr:") {
			byName[a.name] = a.value
		}
	}
	switch tag {
	case "meta":
		if _, ok := byName["content"]; !ok || len(byName) != 2 {
			return nil
		}
		c := metaNames[byName["name"]]
		if p, ok := byName["property"]; ok {
			c = metaProperties[p]
		}
		if c != clearNone {
			return map[string]clearance{"content": c}
		}
	case "link":
		if !linkRels[byName["rel"]] {
			return nil
		}
		for name := range byName {
			if name != "rel" && name != "href" && name != "hreflang" {
				return nil
			}
		}
		return map[string]clearance{"href": clearURL, "hreflang": clearText}
	}
	return nil
}

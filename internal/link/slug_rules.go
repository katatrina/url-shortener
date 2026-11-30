package link

import "strings"

// reservedSlugs are kept free for current and future routes on the redirect host.
var reservedSlugs = map[string]struct{}{
	"app": {}, "api": {}, "www": {}, "admin": {}, "auth": {},
	"login": {}, "logout": {}, "signup": {}, "register": {}, "account": {},
	"settings": {}, "dashboard": {}, "links": {}, "me": {}, "help": {},
	"support": {}, "about": {}, "terms": {}, "privacy": {}, "pricing": {},
	"docs": {}, "blog": {}, "status": {}, "report": {}, "abuse": {},
	"security": {}, "static": {}, "assets": {}, "null": {}, "undefined": {},
	"apple-app-site-association": {},
}

func isReservedSlug(s string) bool {
	_, ok := reservedSlugs[strings.ToLower(s)]
	return ok
}

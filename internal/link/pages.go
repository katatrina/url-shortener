package link

import _ "embed"

// Shown instead of redirecting when a link is blocked. Self-contained: no external assets.
//
//go:embed pages/blocked.html
var blockedPage []byte

package web

import "embed"

// FS contains the HTML templates and static assets (CSS, JS, images, sounds).
//
//go:embed templates static
var FS embed.FS

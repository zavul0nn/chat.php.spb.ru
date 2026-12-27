package moderation

import (
	"html"
	"strings"
)

// Gallery describes a legacy smile gallery. The bundled galleries are the
// original set ("1") and the QIP-pidgin set ("qip").
type Gallery struct {
	Files  map[string]string // file name -> extension (gif/jpg/png)
	Access int
}

var SmileGalleries = map[string]Gallery{
	"1": {Access: 0, Files: map[string]string{
		"1": "gif", "2": "gif", "3": "gif", "4": "gif", "5": "gif",
		"6": "gif", "7": "gif", "8": "gif", "9": "gif", "10": "gif",
		"11": "gif", "12": "gif", "13": "gif", "14": "gif", "15": "gif",
	}},
	"qip": {Access: 0, Files: qipSmileFiles()},
}

var my2SymbolsRaw = []string{
	"#8364", "reg", "copy", "#0167", "#0153", "#0163", "#0164", "#0165",
	"#0171", "#0187", "#0172", "#0177", "#0176", "#0185", "#0178", "#0179",
	"#0182", "#0183", "#0188", "#0189", "#0190", "#0191", "#0215", "#0247",
	"#1645", "#8224", "#8230",
}

var CharSymbols []string

func init() {
	for _, s := range my2SymbolsRaw {
		if strings.HasPrefix(s, "#") {
			CharSymbols = append(CharSymbols, html.UnescapeString("&#"+s[1:]+";"))
		} else {
			CharSymbols = append(CharSymbols, html.UnescapeString("&"+s+";"))
		}
	}
}

func SmileFile(gallery, file string) (string, bool) {
	g, ok := SmileGalleries[gallery]
	if !ok {
		return "", false
	}
	ext, ok := g.Files[file]
	if !ok {
		return "", false
	}
	return "/static/smiles/" + gallery + "/" + file + "." + ext, true
}

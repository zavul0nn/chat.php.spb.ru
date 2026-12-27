package moderation

import "strings"

// qipSmileFiles lists the bundled QIP-pidgin smiley gallery. The GIFs and
// metadata are distributed under GPL-2.0+; see
// web/static/smiles/qip/SOURCE.md and COPYRIGHT.
func qipSmileFiles() map[string]string {
	names := strings.Fields(`
		aa ab ac ad ae af ag ah ai aj ak al am an ao ap aq ar as at au av aw ax ay az ba bb bc
		bd be bf bg bh bi bj bk bl bm bn bo bp bq br bs bt bu bv bw bx by bz ca cb cd ce cf cg
		ch ci cj ck cl cm cn co cp cq cr cs ct cu cv cw cx cy cz da db dc dd de df dg dh di dj
		dk dl dm dn do dp dr ds dt du dv
	`)
	files := make(map[string]string, len(names))
	for _, name := range names {
		files[name] = "gif"
	}
	return files
}

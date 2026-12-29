package chat

// legacyActionCommands are the safe, self-contained commands selected from
// the old «Дополнительные команды» module. The original list also contained
// sexual, insulting and self-harm jokes; those were deliberately not ported.
var legacyActionCommands = map[string]struct {
	text string
	quit bool
}{
	"/bye":        {text: "ИСЧЕЗАЕТ", quit: true},
	"/мысля":      {text: "моя мысля убежала, хлопнув дверью, аж штукатурка посыпалась..."},
	"/мороженное": {text: "каждому отмороженному по мороженному..."},
	"/уход":       {text: "..говори кратко, проси мало, уходи быстро.."},
	"/krio":       {text: "Я за свечкой — свечка в печку, я за книжкой — та бежать, больше КОНОПЛЮ такую я не буду покупать..."},
	"/крио":       {text: "Я за свечкой — свечка в печку, я за книжкой — та бежать, больше КОНОПЛЮ такую я не буду покупать..."},
}

func legacyActionCommand(cmd string) (text string, quit bool, ok bool) {
	entry, ok := legacyActionCommands[cmd]
	if !ok {
		return "", false, false
	}
	return entry.text, entry.quit, true
}

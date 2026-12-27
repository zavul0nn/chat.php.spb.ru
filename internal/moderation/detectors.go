package moderation

import (
	"strings"
	"time"
	"unicode"

	"chat.php.spb/internal/settings"
)

const detectorHistoryLimit = 50

// MsgRecord is one public message kept for the flood and repeat detectors.
type MsgRecord struct {
	At     time.Time
	Text   string
	Size   int // rune count (the legacy code counted cp1251 bytes)
	Smiles int
	Mat    int
}

// DetectorState is the per-user state of all anti-flood detectors.
type DetectorState struct {
	History    []MsgRecord
	RepStage   int
	CapsStage  int
	CharsStage int
	FloodStage [4]int // bytes, messages, smiles, mat
}

// Detection is the result of a detector check. If BanSeconds > 0 the caller
// should auto-ban and kick the user. Deliver says whether the offending message
// may still be shown (legacy "show" option 0).
type Detection struct {
	Deliver      bool
	BanSeconds   int
	BanLevel     int
	Kind         string
	BanReason    string
	UserMessage  string
	AdminMessage string
}

func (st *DetectorState) AddHistory(rec MsgRecord) {
	st.History = append(st.History, rec)
	if len(st.History) > detectorHistoryLimit {
		st.History = st.History[len(st.History)-detectorHistoryLimit:]
	}
}

func powLimit(base, pow, exp, max int) (int, bool) {
	if base <= 0 {
		return 0, false
	}
	if pow < 1 {
		pow = 1
	}
	b := base
	for i := 0; i < exp; i++ {
		if max > 0 && b > max/pow {
			return max, true
		}
		b *= pow
	}
	if max > 0 && b > max {
		return max, true
	}
	return b, false
}

func showBehaviour(show int, notice string) (deliver, ban bool, msg string) {
	switch show {
	case 0:
		return true, true, ""
	case 1:
		return false, true, ""
	case 2:
		return false, false, notice
	default:
		return true, true, ""
	}
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// CheckCaps implements the old CapsLock detector.
func (st *DetectorState) CheckCaps(text string, access int, cfg *settings.Settings) *Detection {
	c := cfg.Caps
	if !c.Enabled || access >= c.AdminLevel {
		return nil
	}
	runes := []rune(text)
	if len(runes) < 3 || len(runes) < c.MinLength {
		return nil
	}
	upper := 0
	for _, r := range runes {
		if unicode.IsUpper(r) && (unicode.Is(unicode.Latin, r) || unicode.Is(unicode.Cyrillic, r)) {
			upper++
		}
	}
	proc := upper * 100 / len(runes)
	threshold := c.LongPercent
	if len(runes) <= c.LongLength {
		threshold = c.ShortPercent
	}
	if proc <= threshold {
		return nil
	}
	deliver, ban, notice := showBehaviour(c.Show,
		"Пожалуйста, не пишите большими буквами и убедитесь, что клавиша CapsLock не залипла.")
	det := &Detection{
		Deliver:     deliver,
		Kind:        "caps",
		UserMessage: notice,
	}
	if ban {
		btime, capped := powLimit(c.BanSeconds, c.Pow, st.CapsStage, c.MaxSeconds)
		if !capped {
			st.CapsStage++
		}
		det.BanSeconds = btime
		det.BanLevel = 10
		det.BanReason = "Флуд - залипла клавиша CapsLock/Shift"
		det.AdminMessage = "CapsLock"
	}
	return det
}

// CheckChars implements the repeated-character detector.
func (st *DetectorState) CheckChars(text string, access int, cfg *settings.Settings) *Detection {
	c := cfg.Chars
	if !c.Enabled || access >= c.AdminLevel || c.Num < 4 {
		return nil
	}
	noSpaces := strings.ToLower(strings.ReplaceAll(text, " ", ""))
	runes := []rune(noSpaces)
	trigger := false
	for i := 0; i < len(runes); {
		j := i + 1
		for j < len(runes) && runes[j] == runes[i] {
			j++
		}
		if j-i >= c.Num {
			trigger = true
			break
		}
		i = j
	}
	if !trigger {
		return nil
	}
	deliver, ban, notice := showBehaviour(c.Show,
		"Пожалуйста, не составляйте украшения из символов.")
	det := &Detection{
		Deliver:     deliver,
		Kind:        "chars",
		UserMessage: notice,
	}
	if ban {
		btime, capped := powLimit(c.BanSeconds, c.Pow, st.CharsStage, c.MaxSeconds)
		if !capped {
			st.CharsStage++
		}
		det.BanSeconds = btime
		det.BanLevel = 10
		det.BanReason = "Флуд - не составляйте украшения из символов"
		det.AdminMessage = "повтор символов"
	}
	return det
}

func normalizeRepShort(s string) string {
	s = strings.ReplaceAll(s, " ", "")
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		j := i + 1
		for j < len(rs) && rs[j] == rs[i] {
			j++
		}
		n := j - i
		if n > 3 {
			n = 3
		}
		for k := 0; k < n; k++ {
			b.WriteRune(rs[i])
		}
		i = j
	}
	return b.String()
}

func normalizeRepLong(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		j := i + 1
		for j < len(rs) && rs[j] == rs[i] {
			j++
		}
		n := j - i
		if n > 3 {
			n = 3
		}
		for k := 0; k < n; k++ {
			r := rs[i]
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
		i = j
	}
	return b.String()
}

func repKey(s string) string {
	if len([]rune(s)) <= 20 {
		return normalizeRepShort(s)
	}
	return normalizeRepLong(s)
}

// CheckRep implements the repeated-phrase detector. The current message must
// already be the last element of History.
func (st *DetectorState) CheckRep(access int, cfg *settings.Settings) *Detection {
	r := cfg.Rep
	if !r.Enabled || access >= r.AdminLevel || len(st.History) < 2 {
		return nil
	}
	cur := st.History[len(st.History)-1]
	curKey := repKey(cur.Text)
	count := 0
	start := len(st.History) - 1 - (r.Hist - 1)
	if start < 0 {
		start = 0
	}
	for i := start; i < len(st.History)-1; i++ {
		old := st.History[i]
		if old.At.Add(time.Duration(r.TimeSeconds) * time.Second).Before(cur.At) {
			continue
		}
		if repKey(old.Text) == curKey {
			count++
		}
	}
	if count == 0 {
		return nil
	}
	if count+1 < r.Num && r.Alert {
		return &Detection{
			Deliver:     true,
			Kind:        "rep_warn",
			UserMessage: "Пожалуйста, не повторяйте свои сообщения.",
		}
	}
	deliver, ban, notice := showBehaviour(r.Show,
		"Пожалуйста, не повторяйте свои сообщения")
	det := &Detection{
		Deliver:     deliver,
		Kind:        "rep",
		UserMessage: notice,
	}
	if ban {
		st.RepStage++
		btime := r.Ban3
		switch st.RepStage {
		case 1:
			btime = r.Ban1
		case 2:
			btime = r.Ban2
		}
		det.BanSeconds = btime
		det.BanLevel = 10
		det.BanReason = "Флуд - не повторяйте свои сообщения"
		det.AdminMessage = "повтор фраз"
	}
	return det
}

// CheckFlood checks the three message-volume windows. The current message must
// already be the last element of History.
func (st *DetectorState) CheckFlood(access int, cfg *settings.Settings) *Detection {
	f := cfg.Flood
	if access >= f.AdminLevel || len(f.Rules) == 0 || len(st.History) == 0 {
		return nil
	}
	now := st.History[len(st.History)-1].At
	for ri, rule := range f.Rules {
		cutoff := now.Add(-time.Duration(rule.WindowSeconds) * time.Second)
		var size, count, smiles, mat int
		for _, rec := range st.History {
			if rec.At.Before(cutoff) {
				continue
			}
			size += rec.Size
			count++
			smiles += rec.Smiles
			mat += rec.Mat
		}
		type th struct {
			tb    settings.ThresholdBan
			value int
			idx   int
			name  string
			msg   string
		}
		ths := []th{
			{rule.Bytes, size, 0, "текста", "Не пишите слишком много текста за маленький интервал времени"},
			{rule.Messages, count, 1, "сообщений", "Не пишите слишком много сообщений за маленький интервал времени"},
			{rule.Smiles, smiles, 2, "смайликов", "Не злоупотребляйте смайликами"},
			{rule.Mat, mat, 3, "мата", "Не материтесь"},
		}
		for _, t := range ths {
			if t.value <= t.tb.Limit {
				continue
			}
			deliver, ban, notice := showBehaviour(f.Show, t.msg)
			det := &Detection{
				Deliver:     deliver,
				Kind:        "flood",
				UserMessage: notice,
			}
			if ban {
				btime, capped := powLimit(t.tb.BanSeconds, t.tb.Pow, st.FloodStage[t.idx]+1, t.tb.Max)
				if !capped {
					st.FloodStage[t.idx]++
				}
				det.BanSeconds = btime
				det.BanLevel = 10
				det.BanReason = "Флуд - слишком много " + t.name + " (окно " + itoa(rule.WindowSeconds) + " с)"
				det.AdminMessage = "флуд " + t.name + " в окне " + itoa(rule.WindowSeconds) + " с"
			}
			return det
		}
		_ = ri
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

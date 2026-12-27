package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

func cloneSettingsForTest(t *testing.T, cfg settings.Settings) settings.Settings {
	t.Helper()
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	var out settings.Settings
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal settings: %v", err)
	}
	return out
}

func fillAdminFormValues(t *testing.T, values url.Values, target any, specs []adminSettingsSpec) {
	t.Helper()
	rv := reflect.ValueOf(target)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	for _, spec := range specs {
		fv := rv.FieldByName(spec.Field)
		if !fv.IsValid() {
			t.Fatalf("spec %s references unknown field %s", spec.Name, spec.Field)
		}
		switch spec.Kind {
		case adminSettingKindBool:
			if fv.Bool() {
				values.Set(spec.Name, "1")
			}
		case adminSettingKindInt, adminSettingKindSelectInt:
			values.Set(spec.Name, strconv.FormatInt(fv.Int(), 10))
		case adminSettingKindText, adminSettingKindSelectStr:
			values.Set(spec.Name, fv.String())
		case adminSettingKindLines:
			list, ok := fv.Interface().([]string)
			if !ok {
				t.Fatalf("field %s is not []string", spec.Field)
			}
			values.Set(spec.Name, strings.Join(list, "\n"))
		default:
			t.Fatalf("unknown kind %q in spec %s", spec.Kind, spec.Name)
		}
	}
}

func adminSettingsFormRequest(values url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/admin/settings", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = req.ParseForm()
	return req
}

func TestAdminSettingsFormRoundTrip(t *testing.T) {
	cfg := settings.Defaults()
	cfg.Normalize()
	cfg.Rights["custom_key"] = 42
	cfg.Caps.MinLength = 26

	values := url.Values{}
	fillAdminFormValues(t, values, &cfg, adminSettingsSpecs)
	req := adminSettingsFormRequest(values)
	next := cloneSettingsForTest(t, cfg)
	if err := applyAdminSettingsForm(req, &next); err != nil {
		t.Fatalf("applyAdminSettingsForm: %v", err)
	}
	if diff := settingsChangeDetails(&cfg, &next); diff != "без изменений" {
		t.Fatalf("settings changed on round trip: %s", diff)
	}
	if next.Rights["custom_key"] != 42 {
		t.Fatalf("unknown right key lost: %v", next.Rights)
	}
	if next.Caps.MinLength != 26 {
		t.Fatalf("detector setting lost: %d", next.Caps.MinLength)
	}
}

func TestAdminSettingsFormRejectsBadNumbers(t *testing.T) {
	cfg := settings.Defaults()
	values := url.Values{}
	fillAdminFormValues(t, values, &cfg, adminSettingsSpecs)
	values.Set("history_size", "abc")
	req := adminSettingsFormRequest(values)
	next := cloneSettingsForTest(t, cfg)
	err := applyAdminSettingsForm(req, &next)
	if err == nil || !strings.Contains(err.Error(), "История сообщений при входе") {
		t.Fatalf("expected error naming the field, got %v", err)
	}

	values.Set("history_size", "")
	req = adminSettingsFormRequest(values)
	next = cloneSettingsForTest(t, cfg)
	err = applyAdminSettingsForm(req, &next)
	if err == nil || !strings.Contains(err.Error(), "не заполнено") {
		t.Fatalf("expected empty-field error, got %v", err)
	}
}

func TestAdminSettingsFormCheckboxAbsentMeansFalse(t *testing.T) {
	cfg := settings.Defaults()
	if !cfg.ParseSmiles {
		t.Fatal("default ParseSmiles should be true")
	}
	values := url.Values{}
	fillAdminFormValues(t, values, &cfg, adminSettingsSpecs)
	values.Del("parse_smiles")
	req := adminSettingsFormRequest(values)
	next := cloneSettingsForTest(t, cfg)
	if err := applyAdminSettingsForm(req, &next); err != nil {
		t.Fatalf("applyAdminSettingsForm: %v", err)
	}
	if next.ParseSmiles {
		t.Fatal("absent checkbox must produce false")
	}
}

func TestAdminDetectorsFormRoundTrip(t *testing.T) {
	cfg := settings.Defaults()
	cfg.Normalize()

	values := url.Values{}
	fillAdminFormValues(t, values, &cfg.Caps, adminCapsSpecs)
	fillAdminFormValues(t, values, &cfg.Chars, adminCharsSpecs)
	fillAdminFormValues(t, values, &cfg.Rep, adminRepSpecs)
	fillAdminFormValues(t, values, &cfg.Flood, adminFloodBaseSpecs)
	values.Set("rule_count", strconv.Itoa(len(cfg.Flood.Rules)))
	for i := range cfg.Flood.Rules {
		window, bytesSpecs, messagesSpecs, smilesSpecs, matSpecs := adminFloodRuleSpecs(i)
		fillAdminFormValues(t, values, &cfg.Flood.Rules[i], window)
		fillAdminFormValues(t, values, &cfg.Flood.Rules[i].Bytes, bytesSpecs)
		fillAdminFormValues(t, values, &cfg.Flood.Rules[i].Messages, messagesSpecs)
		fillAdminFormValues(t, values, &cfg.Flood.Rules[i].Smiles, smilesSpecs)
		fillAdminFormValues(t, values, &cfg.Flood.Rules[i].Mat, matSpecs)
	}
	req := adminSettingsFormRequest(values)
	next := cloneSettingsForTest(t, cfg)
	if err := applyAdminDetectorsForm(req, &next); err != nil {
		t.Fatalf("applyAdminDetectorsForm: %v", err)
	}
	if diff := settingsChangeDetails(&cfg, &next); diff != "без изменений" {
		t.Fatalf("detectors changed on round trip: %s", diff)
	}
}

func TestAdminEventsFormRoundTrip(t *testing.T) {
	cfg := settings.Defaults()
	values := url.Values{}
	fillAdminFormValues(t, values, &cfg.Events, adminEventGeneralSpecs)
	events := reflect.ValueOf(&cfg.Events).Elem()
	for _, def := range adminEventPrefDefs {
		pref := events.FieldByName(def.Field)
		if !pref.IsValid() {
			t.Fatalf("missing event field %s", def.Field)
		}
		fillAdminFormValues(t, values, pref.Addr().Interface(), adminEventPrefSpecs(def.Prefix, def.Title))
	}
	req := adminSettingsFormRequest(values)
	next := cloneSettingsForTest(t, cfg)
	if err := applyAdminEventsForm(req, &next); err != nil {
		t.Fatalf("applyAdminEventsForm: %v", err)
	}
	if diff := settingsChangeDetails(&cfg, &next); diff != "без изменений" {
		t.Fatalf("events changed on round trip: %s", diff)
	}
}

func TestAdminSettingsAndRoomsTemplatesRender(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatalf("loadTemplates: %v", err)
	}
	cfg := settings.Defaults()
	cfg.Normalize()
	sections := buildAdminSettingsSections(&cfg, adminSettingsSpecs, map[string][]adminSettingOption{
		"default_room":  {{Value: "main", Label: "main — Общий чат"}},
		"default_theme": {{Value: "def", Label: "def — стандартная"}},
	})
	render := func(page string, data map[string]any, want string) {
		t.Helper()
		tmpl, ok := templates[page]
		if !ok {
			t.Fatalf("template %q was not loaded", page)
		}
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
			t.Fatalf("render %s: %v", page, err)
		}
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("render %s: expected %q", page, want)
		}
	}

	ownerSettings := adminTestBase("admin_settings", "settings", cfg.Rights)
	ownerSettings["IsOwner"] = true
	ownerSettings["Sections"] = sections
	ownerSettings["Detectors"] = buildAdminDetectorView(&cfg)
	ownerSettings["Events"] = buildAdminEventView(&cfg)
	render("admin_settings", ownerSettings, "Правило #1")

	viewerSettings := adminTestBase("admin_settings", "settings", cfg.Rights)
	viewerSettings["IsOwner"] = false
	viewerSettings["Sections"] = sections
	render("admin_settings", viewerSettings, "только владельцу")

	roomsData := adminTestBase("admin_rooms", "rooms", cfg.Rights)
	roomsData["Rooms"] = []adminRoomRow{
		{Room: store.Room{Name: "main", Title: "Общий чат", Persistent: true},
			IsDefault: true, Protected: true, Online: 2, DescriptionPreview: "Главная комната"},
		{Room: store.Room{Name: "flirt", Title: "Флирт", SortOrder: 10},
			DescriptionPreview: "Комната для флирта"},
	}
	roomsData["DefaultRoom"] = "main"
	roomsData["RoomCount"] = 2
	roomsData["Edit"] = &adminRoomEditView{
		Room:        store.Room{Name: "flirt", Title: "Флирт", SortOrder: 10},
		OnlineNicks: []string{"гость1"},
		CanRename:   true,
		CanDelete:   true,
	}
	render("admin_rooms", roomsData, "Редактирование комнаты: flirt")
}

func TestRoomNameValidationAndProtection(t *testing.T) {
	if normalizeRoomName(" Main ") != "main" {
		t.Fatal("room names must be normalised to lower case")
	}
	for _, name := range []string{"main", "flirt", "a_b-1", strings.Repeat("a", 32)} {
		if !validRoomName(name) {
			t.Errorf("validRoomName(%q) = false", name)
		}
	}
	for _, name := range []string{"", "Main", "привет", "a b", "a/b", strings.Repeat("a", 33)} {
		if validRoomName(name) {
			t.Errorf("validRoomName(%q) = true", name)
		}
	}
	if !roomIsProtected("main", "other") {
		t.Error("main must be protected")
	}
	if !roomIsProtected("other", "other") {
		t.Error("default room must be protected")
	}
	if roomIsProtected("flirt", "main") {
		t.Error("ordinary room must not be protected")
	}
}

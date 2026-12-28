package chat

import (
	"time"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
)

// UserInfo is the public/online representation of a chat participant.
type UserInfo struct {
	Nick        string       `json:"nick"`
	GraphicNick string       `json:"graphic_nick,omitempty"`
	Auth        bool         `json:"auth"`
	Sex         int          `json:"sex"`
	Access      int          `json:"access"`
	StatusIndex int          `json:"status_index"`
	Status      string       `json:"status"`
	MyStatus    string       `json:"my_status,omitempty"`
	Away        string       `json:"away,omitempty"`
	LastSay     int64        `json:"last_say"`
	JoinAt      int64        `json:"join_at"`
	Lost        bool         `json:"lost,omitempty"`
	NickStyle   domain.Style `json:"nick_style"`
	TextStyle   domain.Style `json:"text_style"`
	IP          string       `json:"ip,omitempty"`
	Host        string       `json:"host,omitempty"`
	Room        string       `json:"room,omitempty"`
}

// SelfInfo is the current user's own state.
type SelfInfo struct {
	UserInfo
	TempAccess int                 `json:"temp_access,omitempty"`
	Ignore     []string            `json:"ignore"`
	Settings   domain.UserSettings `json:"settings"`
	Profile    domain.Profile      `json:"profile"`
	UserID     int64               `json:"user_id,omitempty"`
}

type RoomInfo struct {
	Name           string `json:"name"`
	Title          string `json:"title"`
	Description    string `json:"description,omitempty"`
	TopicHTML      string `json:"topic_html,omitempty"`
	TopicText      string `json:"topic_text,omitempty"`
	TopicAuthor    string `json:"topic_author,omitempty"`
	TopicUpdatedAt int64  `json:"topic_updated_at,omitempty"`
}

// ClientConfig is the subset of admin settings the browser needs.
type ClientConfig struct {
	Title              string                 `json:"title"`
	DefaultRoom        string                 `json:"default_room"`
	MsgMaxText         int                    `json:"msg_max_text"`
	MsgMaxHTML         int                    `json:"msg_max_html"`
	MsgMaxSmiles       int                    `json:"msg_max_smiles"`
	MsgMaxURLs         int                    `json:"msg_max_urls"`
	ParseURLs          bool                   `json:"parse_urls"`
	ParseSmiles        bool                   `json:"parse_smiles"`
	PutLastNick        bool                   `json:"put_last_nick"`
	AwayShow           bool                   `json:"away_show"`
	AwayTimeMinutes    int                    `json:"away_time_minutes"`
	AwaySize           int                    `json:"away_size"`
	ShowTime           int                    `json:"show_time"`
	TimeType           int                    `json:"time_type"`
	TimezoneOffsetSecs int                    `json:"timezone_offset_seconds"`
	Statuses           []string               `json:"statuses"`
	PingInterval       int                    `json:"ping_interval_seconds"`
	Rights             map[string]int         `json:"rights"`
	Events             settings.EventSettings `json:"events"`
	TranslitDefault    bool                   `json:"translit_default"`
	TranslitUser       bool                   `json:"translit_user"`
	DefaultTheme       string                 `json:"default_theme"`
	ServerVersion      string                 `json:"server_version,omitempty"`
}

func buildClientConfig(cfg *settings.Settings) ClientConfig {
	return ClientConfig{
		Title:              cfg.Title,
		DefaultRoom:        cfg.DefaultRoom,
		MsgMaxText:         cfg.MsgMaxText,
		MsgMaxHTML:         cfg.MsgMaxHTML,
		MsgMaxSmiles:       cfg.MsgMaxSmiles,
		MsgMaxURLs:         cfg.MsgMaxURLs,
		ParseURLs:          cfg.ParseURLs,
		ParseSmiles:        cfg.ParseSmiles,
		PutLastNick:        cfg.PutLastNick,
		AwayShow:           cfg.AwayShow,
		AwayTimeMinutes:    cfg.AwayTimeMinutes,
		AwaySize:           cfg.AwaySize,
		ShowTime:           cfg.ShowTime,
		TimeType:           cfg.TimeType,
		TimezoneOffsetSecs: cfg.TimezoneOffsetSecs,
		Statuses:           append([]string{}, cfg.Statuses...),
		PingInterval:       cfg.PingIntervalSeconds,
		Rights:             cfg.Rights,
		Events:             cfg.Events,
		TranslitDefault:    cfg.TranslitDefault,
		TranslitUser:       cfg.TranslitUserAllowed,
		DefaultTheme:       cfg.DefaultTheme,
	}
}

type UserBrief struct {
	Nick        string       `json:"nick"`
	GraphicNick string       `json:"graphic_nick,omitempty"`
	Sex         int          `json:"sex,omitempty"`
	Auth        bool         `json:"auth,omitempty"`
	NickStyle   domain.Style `json:"nick_style"`
	TextStyle   domain.Style `json:"text_style"`
}

// MessageView is a ready-to-render chat line sent to the browser.
type MessageView struct {
	ID     int64      `json:"id,omitempty"`
	Kind   string     `json:"kind"`
	TS     int64      `json:"ts"`
	Room   string     `json:"room,omitempty"`
	From   *UserBrief `json:"from,omitempty"`
	To     *UserBrief `json:"to,omitempty"`
	Text   string     `json:"text,omitempty"`
	HTML   string     `json:"html,omitempty"`
	Phrase string     `json:"phrase,omitempty"`
	Host   string     `json:"host,omitempty"`
	Reason string     `json:"reason,omitempty"`
	Music  *MusicView `json:"music,omitempty"`
}

type MusicView struct {
	TrackID int64  `json:"track_id"`
	Title   string `json:"title"`
	Artist  string `json:"artist,omitempty"`
	Section string `json:"section,omitempty"`
}

type InitPayload struct {
	Type      string        `json:"type"`
	Self      *SelfInfo     `json:"self"`
	Room      RoomInfo      `json:"room"`
	Rooms     []RoomInfo    `json:"rooms"`
	Users     []UserInfo    `json:"users"`
	History   []MessageView `json:"history"`
	Config    ClientConfig  `json:"config"`
	ServerNow int64         `json:"server_now"`
}

type messageMeta struct {
	HTML        string       `json:"html,omitempty"`
	GraphicNick string       `json:"graphic_nick,omitempty"`
	NickStyle   domain.Style `json:"nick_style,omitempty"`
	TextStyle   domain.Style `json:"text_style,omitempty"`
	Host        string       `json:"host,omitempty"`
	Sex         int          `json:"sex,omitempty"`
	Auth        bool         `json:"auth,omitempty"`
	Reason      string       `json:"reason,omitempty"`
	Smiles      int          `json:"smiles,omitempty"`
	Mat         int          `json:"mat,omitempty"`
	Music       *MusicView   `json:"music,omitempty"`
}

// incoming is the client -> server JSON protocol.
type incoming struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	To     string `json:"to"`
	Nick   string `json:"nick"`
	Action string `json:"action"`
	Room   string `json:"room"`
	Index  *int   `json:"index"`
	T      int64  `json:"t"`
	ID     string `json:"id"`
	MS     int64  `json:"ms"`
}

func unixNow() int64 { return time.Now().Unix() }

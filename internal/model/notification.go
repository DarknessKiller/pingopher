package model

import (
	"database/sql"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/segmentio/ksuid"
	"gorm.io/gorm"
)

var discordWebhookPath = regexp.MustCompile(`^/api(?:/v[0-9]+)?/webhooks/[0-9]+/[A-Za-z0-9_-]+$`)

// ParseDiscordWebhookURL validates the Discord delivery destination without exposing the token on error.
func ParseDiscordWebhookURL(raw string) (*url.URL, error) {
	invalid := errors.New("discordWebhookUrl must be an HTTPS Discord webhook URL")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || !discordWebhookPath.MatchString(u.EscapedPath()) {
		return nil, invalid
	}
	if port := u.Port(); port != "" && port != "443" {
		return nil, invalid
	}
	switch strings.ToLower(u.Hostname()) {
	case "discord.com", "discordapp.com", "canary.discord.com", "ptb.discord.com":
		return u, nil
	default:
		return nil, invalid
	}
}

type NotificationType string

const (
	DiscordNotification NotificationType = "discord"
)

type Notification struct {
	BaseModel
	HostID         ksuid.KSUID      `gorm:"type:char(27);index:idx_notification_host,priority:1;not null"`
	Host           Host             `gorm:"foreignKey:HostID;references:ID;-:migration;->"`
	Name           string           `gorm:"type:varchar(255);not null"`
	Type           NotificationType `gorm:"type:varchar(50);index:idx_notification_host,priority:2;not null"`
	Active         *bool            `gorm:"type:boolean;not null"`
	LastNotifiedAt sql.NullTime     `gorm:"index"`

	// === Discord-specific fields  ===
	DiscordUsername      string `gorm:"type:varchar(100)"`
	DiscordWebhookURL    string `gorm:"type:text"`
	DiscordPrefixMessage string `gorm:"type:text"`
	DiscordDisableURL    bool
	DiscordChannelType   string `gorm:"type:varchar(50)"`
	DiscordThreadID      string `gorm:"type:varchar(100)"`
	DiscordPostName      string `gorm:"type:varchar(255)"`

	Timestamps
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

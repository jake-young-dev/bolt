package bolt

import (
	"time"

	dg "github.com/bwmarrin/discordgo"
)

type Option func(b *Bolt)
type LogLevel int

const (
	LogLevelAll LogLevel = iota //log all messages, and errors
	LogLevelCmd LogLevel = iota //log only commands and responses, and errors
	LogLevelErr LogLevel = iota //log only errors
)

// WithIntents provides an option to use custom intents for the bot. Bolt comes preconfigured with the basic
// intents needed to run a bot but those are completely overwritten by any supplied here
func WithIntents(intents ...dg.Intent) Option {
	return func(b *Bolt) {
		var full dg.Intent
		for _, i := range intents {
			full |= i
		}

		b.Identify.Intents = full
	}
}

// WithIndicator sets the substring that must be present at the beginning of a message to trigger a
// command, for example "." or "!"
func WithIndicator(i string) Option {
	return func(b *Bolt) {
		b.indicator = i
	}
}

// WithLogLevel adjusts bolt logging verbosity
func WithLogLevel(lvl LogLevel) Option {
	return func(b *Bolt) {
		b.logLvl = lvl
	}
}

// WithGracePeriod gives a grace period for commands to finish prior to closing the
// websocket connection with Discord
func WithGracePeriod(t time.Duration) Option {
	return func(b *Bolt) {
		b.grace = t
	}
}

// WithDatabase initializes a sqlite database at path, database functions will error if this option
// is not specified on creation
func WithDatabase(path string, setup DatabaseSetupFunc) Option {
	return func(b *Bolt) {
		b.initDatabase = true
		b.setupDatabase = setup
		b.databaseFile = path
	}
}

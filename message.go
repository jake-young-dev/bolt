package bolt

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	dg "github.com/bwmarrin/discordgo"
	_ "github.com/ncruces/go-sqlite3/driver"
)

const (
	// the max length allowed for basic messages, if the message content exceeds this amount
	// then messages are split unto chunks of max size
	MSG_MAX_LENGTH = 2000
)

var ErrNilDatabase = errors.New("database is not setup, use 'WithDatabase' option to initialize")

// command and message payload function type
type Payload func(c *Context) error

type MessageAttachment struct {
	ID           string
	URL          string
	ProxyURL     string
	Filename     string
	ContentType  string
	Width        int
	Height       int
	Size         int
	DurationSecs float64
}

// Author contains basic information about message authors
type Author struct {
	Name  string
	ID    string
	Roles []string
}

// Message contains all needed data to handle message events
type Message struct {
	Author  Author
	ID      string   //current message ID
	Words   []string //message content split on whitespace to allow for easy argument parsing with commands
	Command string   //command string without indicator
	Content string   //entire message content unchanged
	//the channel message was sent in, name and ID
	Channel   string
	ChannelID string
	//the guild message was sent in, name and ID
	Guild   string
	GuildID string
	//message extras
	Attachments []MessageAttachment //any attachments bound to the message
	Mentions    []*dg.User          //users mention in the message with @
}

// Command represents a bolt command in its entirety
type Command struct {
	Trigger string        //the trigger phrase for the command, this field cannot include the command indicator
	Payload Payload       //handler function to run when command is detected
	Timeout time.Duration //the amount of time that must pass before a command can be run again
	lastRun time.Time     //timestamp of last command run
	Roles   []string      //roles that run this command, message authors must have at least one of these roles
}

// Context is the struct passed to message and command handlers, it contains all needed message data as well as
// some methods to make interaction with the message as easy as possible
type Context struct {
	Message *Message
	bolt    *Bolt
	db      *sql.DB
}

// React applies the reaction to the message
func (c *Context) React(emoji Reaction) error {
	return c.bolt.MessageReactionAdd(c.Message.ChannelID, c.Message.ID, fmt.Sprint(emoji))
}

// Respond sends a response to the message, handling chunking if the message exceeds max length
func (c *Context) Respond(res string) error {
	if len(res) > MSG_MAX_LENGTH {
		for len(res) > 0 {
			//send full chunk size allowed by discord
			sc := res[:MSG_MAX_LENGTH]
			rep := c.bolt.createReply(sc, c.Message.ID, c.Message.ChannelID, c.Message.GuildID)
			_, err := c.bolt.ChannelMessageSendComplex(c.Message.ChannelID, rep)
			if err != nil {
				return err
			}
			res = res[MSG_MAX_LENGTH:]

			//if we have left than a full chunk send the rest and break the loop
			if len(res) < MSG_MAX_LENGTH {
				final := c.bolt.createReply(res, c.Message.ID, c.Message.ChannelID, c.Message.GuildID)
				_, err := c.bolt.ChannelMessageSendComplex(c.Message.ChannelID, final)
				if err != nil {
					return err
				}

				break
			}
		}

		return nil
	}

	//short enough message to send in one go, so ship it
	rep := c.bolt.createReply(res, c.Message.ID, c.Message.ChannelID, c.Message.GuildID)
	_, err := c.bolt.ChannelMessageSendComplex(c.Message.ChannelID, rep)
	return err
}

func (c *Context) RespondWithFile(res, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = c.bolt.ChannelMessageSendComplex(c.Message.ChannelID, &dg.MessageSend{
		Content: res,
		Files: []*dg.File{
			{
				Name:   file,
				Reader: f,
			},
		},
	})

	return err
}

// Delete removes the message from the current channel
func (c *Context) Delete() error {
	return c.bolt.ChannelMessageDelete(c.Message.ChannelID, c.Message.ID, nil)
}

// Timeout creates a user timeout for the supplied userID that lasts until duration is exceeded or the
// timeout is cleared
func (c *Context) Timeout(userId string, duration time.Time) error {
	return c.bolt.GuildMemberTimeout(c.Message.GuildID, userId, &duration)
}

// ClearTimeout clears existing user timeouts, allowing them access again
func (c *Context) ClearTimeout(userId string) error {
	return c.bolt.GuildMemberTimeout(c.Message.GuildID, userId, nil)
}

// Mute handles muting a user from Voice Chat, this mute stays until it is Unmute()'d
func (c *Context) Mute(userId string) error {
	return c.bolt.GuildMemberMute(c.Message.GuildID, userId, true)
}

// Unmute removes a mute on the user, allowing them vc access again
func (c *Context) Unmute(userId string) error {
	return c.bolt.GuildMemberMute(c.Message.GuildID, userId, false)
}

// RoleCheck is a method for extra permission checks using role names, the Roles in the
// Command struct determine initial access this option can be used for more fine-grained
// access control inside of commands
func (c *Context) RoleCheck(guild, user string, roles ...string) bool {
	return c.bolt.users.Check(guild, user, roles...)
}

// RoleCheckAll is a method for extra permission checks using role names, but ALL roles must match for check to pass
func (c *Context) RoleCheckAll(guild, user string, roles ...string) bool {
	return c.bolt.users.CheckAll(guild, user, roles...)
}

// Query runs a query against the sqlite database, the WithDatabase option must be enabled for any database methods to function
func (c *Context) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if c.db == nil {
		return nil, ErrNilDatabase
	}

	return c.db.QueryContext(ctx, query, args...)
}

// QueryRow pulls a single row from the sqlite database, the WithDatabase option must be enabled for any database methods to function
func (c *Context) QueryRow(ctx context.Context, query string, args ...any) (*sql.Row, error) {
	if c.db == nil {
		return nil, ErrNilDatabase
	}

	return c.db.QueryRowContext(ctx, query, args...), nil
}

// Exec executes a command against the sqlite database, the WithDatabase option must be enabled for any database methods to function
func (c *Context) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if c.db == nil {
		return nil, ErrNilDatabase
	}

	return c.db.ExecContext(ctx, query, args...)
}

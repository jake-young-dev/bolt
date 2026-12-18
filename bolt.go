package bolt

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	dg "github.com/bwmarrin/discordgo"
	_ "github.com/ncruces/go-sqlite3/driver"
)

const (
	//the name of the environment variable that should contain the token for the bot, it is
	//required for bolt to run
	TOKEN_ENV_VAR = "DISCORD_TOKEN"

	//bot default command indicator, if messages begin with this substring they are processed
	//through the command handler instead of the generic message handler
	DEFAULT_INDICATOR = "."

	//minimum intents for bots to function, intents can be changed with options
	DEFAULT_INTENTS = dg.IntentGuilds |
		dg.IntentGuildMembers |
		dg.IntentGuildPresences |
		dg.IntentMessageContent |
		dg.IntentsGuildMessages |
		dg.IntentGuildMessageReactions
)

type DatabaseSetupFunc func(*sql.DB) error

type Bolt struct {
	*dg.Session                    //discordgo internals
	commands    map[string]Command //maps trigger phrase to command struct for instant lookup
	indicator   string             //if the first character of a message is the indicator, we parse as a command
	logLvl      LogLevel           //log verbosity
	msgHandlerf Payload            //custom message handler function to be set by developers
	grace       time.Duration      //grace period given to commands before cancelling on shutdown
	wg          *sync.WaitGroup
	unregister  func()
	users       UserHandler //user role cache
	//database fields
	initDatabase  bool
	setupDatabase DatabaseSetupFunc
	databaseFile  string
	db            *sql.DB
}

// New creates a new bolt instance and applies any supplied options
func New(opts ...Option) (*Bolt, error) {
	_, check := os.LookupEnv(TOKEN_ENV_VAR)
	if !check {
		return nil, fmt.Errorf("environment variable %s must be set", TOKEN_ENV_VAR)
	}

	bot, err := dg.New(fmt.Sprintf("Bot %s", os.Getenv(TOKEN_ENV_VAR)))
	if err != nil {
		return nil, fmt.Errorf("failed to create Discord session: %e", err)
	}

	//ensures events are handled in a goroutine
	bot.SyncEvents = false
	u := NewUser()

	b := &Bolt{
		Session:   bot,
		commands:  make(map[string]Command, 0),
		logLvl:    LogLevelAll,
		indicator: DEFAULT_INDICATOR,
		grace:     time.Second * 5,
		users:     u,
		db:        nil,
		wg:        &sync.WaitGroup{},
	}
	b.AddHandler(u.Handler)

	b.Identify.Intents = DEFAULT_INTENTS
	for _, opt := range opts {
		opt(b)
	}

	if b.initDatabase {
		db, err := sql.Open("sqlite3", fmt.Sprintf("file:%s", b.databaseFile))
		if err != nil {
			return nil, wrap(err, "unable to make database connection")
		}
		b.db = db

		if b.setupDatabase == nil {
			log.Println("no database setup function was provided, queries may fail")
		} else {
			if err := b.setupDatabase(db); err != nil {
				db.Close()
				return nil, wrap(err, "database setup failed")
			}
		}
	}

	return b, nil
}

// Start applies the message event handler function to the bot and opens the initial websocket connection
// with Discord
func (b *Bolt) Start() error {
	b.unregister = b.AddHandler(b.msgEventHandler)
	err := b.Open()
	if err != nil {
		return wrap(err, "failed to open websocket connection")
	}
	//build initial role cache now that connection is live
	b.users.Build(b.Session)

	return nil
}

// AddCommands registers command handlers. Any messages that begin with the command indicator will be forwarded
// to the handler
func (b *Bolt) AddCommands(cmd ...Command) {
	for _, c := range cmd {
		//we can use a normal map here since writing only takes place once
		b.commands[c.Trigger] = c
	}
}

// AddMessageHandler registers the generic message handler, any messages that are not commands will be forwarded
// to the handler
func (b *Bolt) AddMessageHandler(p Payload) {
	b.msgHandlerf = p
}

// Stop waits for the alloted grace period timeout before handling safe shutdown of the Discord connection
func (b *Bolt) Stop() error {
	b.unregister() //stop handlers from accepting messages, this will allow in-flight ones to finish
	ctx, cancel := context.WithTimeout(context.Background(), b.grace)
	defer cancel()

	closeChan := make(chan struct{})
	go func() {
		b.wg.Wait()
		close(closeChan)
	}()

	select {
	case <-ctx.Done():
		log.Println("shutdown timed out waiting for handlers to finish, some may have been incomplete")
	case <-closeChan:
	}

	//close db and websocket
	return errors.Join(b.db.Close(), b.Close())
}

// msgEventHandler handles the routing of messages to either the command or message handlers. If LogLvl is set, logging is handled here before
// the event is mapped to the Message struct and forwarded to the handlers. Each message is handled in its own goroutine, the max allowed goroutines
// is set as a default and can be altered using options for better performance.
func (b *Bolt) msgEventHandler(s *dg.Session, msg *dg.MessageCreate) {
	//get server information
	server, err := s.Guild(msg.GuildID)
	if err != nil {
		log.Printf("failed to get guild: %e\n", err)
		return
	}
	channel, err := s.Channel(msg.ChannelID)
	if err != nil {
		log.Printf("failed to get channel from guild: %e\n", err)
		return
	}

	//the bot will ignore it's own messages to prevent command loops
	if msg.Author.ID == s.State.User.ID {
		if b.logLvl != LogLevelErr {
			log.Printf("< %s | %s | %s > %s\n", server.Name, channel.Name, msg.Author.Username, msg.Content)
		}
		return
	}

	if b.logLvl == LogLevelAll {
		log.Printf("< %s | %s | %s > %s\n", server.Name, channel.Name, msg.Author.Username, msg.Content)
	}

	lg := len(b.indicator)
	if len(msg.Content) <= lg {
		return
	}

	m := b.mapEventToMsg(msg, channel, server)
	maybeCmd := msg.Content[:lg]
	if maybeCmd == b.indicator {
		m.Command = maybeCmd
		if b.logLvl == LogLevelCmd {
			log.Printf("< %s | %s | %s > %s\n", m.Guild, m.Channel, m.Author.Name, m.Content)
		}

		err := b.handleCommand(&m, lg)
		if err != nil {
			log.Println(err)
		}
	} else {
		err := b.handleMessage(&m)
		if err != nil {
			log.Println(err)
		}
	}
}

// mapEventToMsg maps the Discord event message struct into bolt's Message struct
func (b *Bolt) mapEventToMsg(msg *dg.MessageCreate, channel *dg.Channel, server *dg.Guild) Message {
	m := Message{
		Author: Author{
			Name:  msg.Author.Username,
			ID:    msg.Author.ID,
			Roles: msg.Member.Roles,
		},
		ID:        msg.ID,
		Content:   msg.Content,
		Channel:   channel.Name,
		ChannelID: channel.ID,
		Guild:     server.Name,
		GuildID:   server.ID,
	}

	w := strings.Fields(msg.Content)
	if len(w) > 0 {
		m.Words = w
	}

	if len(msg.Mentions) > 0 {
		m.Mentions = msg.Mentions
	}

	if len(msg.Attachments) > 0 {
		var att []MessageAttachment
		for _, a := range msg.Attachments {
			att = append(att, MessageAttachment{
				ID:           a.ID,
				URL:          a.URL,
				ProxyURL:     a.ProxyURL,
				Filename:     a.Filename,
				ContentType:  a.ContentType,
				Width:        a.Width,
				Height:       a.Height,
				Size:         a.Size,
				DurationSecs: a.DurationSecs,
			})
		}

		m.Attachments = att
	}

	return m
}

// handleMessage forwards the message data to the handler function, if one is set
func (b *Bolt) handleMessage(event *Message) error {
	if b.msgHandlerf != nil {
		ctx := &Context{
			Message: event,
			bolt:    b,
		}

		if b.initDatabase {
			ctx.db = b.db
		}

		b.wg.Add(1)
		defer b.wg.Done()
		return b.msgHandlerf(ctx)
	}

	return nil
}

// handleCommand maps the first word of the message to the command payload, if it exists. It then forwards the message
// data to the handler after checking the timeout and role restrictions. If restrictions have not been met a generic
// response is sent to the message
func (b *Bolt) handleCommand(msg *Message, lg int) error {
	run, ok := b.commands[msg.Words[0][lg:]]
	if !ok {
		return nil //command doesn't exist
	}

	//has command met its timeout requirements, if timeout has not expired a response is sent to the message
	//from the timeoutCheck method
	tc, err := b.timeoutCheck(msg.ID, msg.ChannelID, msg.GuildID, b.Session, run)
	if err != nil {
		return fmt.Errorf("failed to calculate timeout for %s\n%e", run.Trigger, err)
	}
	//method handles sending a response, so we do not need to send another here, simply return
	if !tc {
		return nil
	}

	//does user have correct permissions to run this command
	if run.Roles != nil {
		check := b.betterRoleCheck(msg.GuildID, msg.Author.ID, run.Roles...)
		if !check {
			//this alert should probably be moved into the roleCheck function to match the pattern of the timeoutCheck method
			reply := b.createReply("you do not have permissions to run that command", msg.ID, msg.ChannelID, msg.GuildID)
			_, err := b.Session.ChannelMessageSendComplex(msg.ChannelID, reply)
			if err != nil {
				return wrap(err, "denial reply failed to send")
			}
			return nil
		}
	}

	ctx := &Context{
		Message: msg,
		bolt:    b,
	}

	if b.initDatabase {
		ctx.db = b.db
	}

	//execute handler func with message context
	b.wg.Add(1)
	defer b.wg.Done()
	err = run.Payload(ctx)
	if err != nil {
		return fmt.Errorf("encountered an error while handling command (%s): %w", msg.Words[0], err)
	}

	//update run time
	run.lastRun = time.Now()
	b.commands[run.Trigger] = run
	return nil
}

// createReploy is a basic wrapper function to map message data to the actual MessageSend struct
func (b *Bolt) createReply(content, message, channel, guild string) *dg.MessageSend {
	details := &dg.MessageReference{
		MessageID: message,
		ChannelID: channel,
		GuildID:   guild,
	}

	return &dg.MessageSend{
		Content:   content,
		Reference: details,
	}
}

// remainingTimeout calculates the amount of time left before a command can be run again. Returning a string
// representing a readable version of the time left, example: 1h (1 hour)
func (b *Bolt) remainingTimeout(timeout time.Time) string {
	r := time.Until(timeout)
	var (
		timeLeft int
		metric   string
	)
	timeLeft = int(r.Hours())
	metric = "h"
	if timeLeft < 1 {
		timeLeft = int(r.Minutes())
		metric = "m"
		if timeLeft < 1 {
			timeLeft = int(r.Seconds())
			metric = "s"
		}
	}

	//provide a user-friendly time string to send back to the user
	return fmt.Sprintf("%d%s", timeLeft, metric)
}

// betterRoleCheck compares the guild users roles to roles, returning true if a match is found. Only one match is required
func (b *Bolt) betterRoleCheck(guild, user string, roles ...string) bool {
	return b.users.Check(guild, user, roles...)
}

// timeoutCheck determines if a Command timeout has expired, if it hasn't expired a response is sent back to the message alerting the user
// of the remaining time
func (b *Bolt) timeoutCheck(msgID, channelID, guildID string, s *dg.Session, run Command) (bool, error) {
	wait := run.lastRun.Add(run.Timeout)
	now := time.Now()
	if !now.After(wait) && !now.Equal(wait) {
		reply := b.createReply(fmt.Sprintf("that command cannot be run for another %s", b.remainingTimeout(wait)), msgID, channelID, guildID)
		_, err := s.ChannelMessageSendComplex(channelID, reply)
		if err != nil {
			return false, fmt.Errorf("failed to send timeout response: %e", err)
		}
		return false, nil
	}

	return true, nil
}

// helper function to give context to errors
func wrap(err error, w string) error {
	if err == nil {
		return err
	}

	return fmt.Errorf("%s: %w", w, err)
}

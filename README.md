# bolt

A fast [discordgo](https://github.com/bwmarrin/discordgo) wrapper for bootstrapping Discord bots.

## Usage
### Prerequisites
Bolt requires a Discord bot token to run, the token must be set as an environment variable named "DISCORD_TOKEN"

### Role-based permssions
Commands can have access restricted to a slice of roles, bolt supports role names for convinience. A user event handler is
registered on startup, this handler builds and maintains a user cache for quick name-based role access. For now, this cache
is limited to the max number of users the `GuildMembers` method supports <b>1000.</b> If your server has more than 1k users
the cache <b>WILL NOT function.</b> An update is needed to parse larger lists.

### Database
An optional sqlite database is baked into bolt. To enable the database add the `WithDatabase` option to bolt. `WithDatabase` creates
a sqlite database at the provided path, path must include the filename. It also requires a setup function to bootstrap the database
for use, creating tables, etc.

### Basic Example

```go
package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/jake-young-dev/bolt"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	//create our bolt instance, creating and connecting to the sqlite database called "bot.db"
	b, err := bolt.New(bolt.WithDatabase("bot.db", func(d *sql.DB) error {
		//the setup function is called on connection to bootstrap the database, here we are ensuring our
		//users table has been created for use
		ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
		defer cancel()
		_, err := d.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS users(
				name text,
				id text
			);
		`)
		return err
	}))
	if err != nil {
		log.Fatal(err, "unable to create bolt instance")
	}

	b.AddCommands(
		//basic ping/pong command no timing or role restrictions
		bolt.Command{
			Trigger: "ping",
			Payload: func(c *bolt.Context) error {
				return c.Respond("pong")
			},
		},
		//a command that waits for 25 seconds then responsds "okay" this command can only be ran once every
		//30 seconds and can only be ran by users with the role "user"
		bolt.Command{
			Trigger: "wait",
			Payload: func(c *bolt.Context) error {
				time.Sleep(time.Second * 25)
				return c.Respond("okay")
			},
			Timeout: time.Second * 30,
			Roles:   []string{"user"},
		},
		//a command that queries the sqlite database for some data, then returning it. A role and timeout check
		//are similarly placed on this command
		bolt.Command{
			Trigger: "query",
			Payload: func(c *bolt.Context) error {
				row, _ := c.QueryRow(context.Background(), "SELECT ...... FROM ..... WHERE .....")
				var s string
				row.Scan(&s)
				return c.Respond(s)
			},
			Timeout: time.Second * 25,
			Roles:   []string{"user"},
		},
		//a more complicated command that loops over the mentioned users in a message and times them out
		//for 5 minutes. This command has no timeout but can only be run by users with the "admin" role
		bolt.Command{
			Trigger: "timeout",
			Payload: func(c *bolt.Context) error {
				if len(c.Message.Mentions) > 0 {
					count := 0
					for _, m := range c.Message.Mentions {
						err := c.Timeout(m.ID, time.Now().Add(time.Minute*5))
						if err != nil {
							return err
						}
						count++
					}

					return c.Respond(fmt.Sprintf("timed out %d users\n", count))
				}
				return nil
			},
			Roles: []string{"admin"},
		},
	)

	//a general message handler for non-command messages, this is a basic check if the message contains the phrase
	//"swear word" and, if it does, the author is timed-out for an hour. Similarly, if a user sends "im going to yell in VoiceChat"
	//they are muted in vc
	b.AddMessageHandler(func(c *bolt.Context) error {
		if strings.Contains(c.Message.Content, "swear word") {
			return c.Timeout(c.Message.Author.ID, time.Now().Add(time.Hour*1))
		}

		if c.Message.Content == "im going to yell in VoiceChat" {
			return c.Mute(c.Message.Author.ID)
		}
		return nil
	})

	err = b.Start()
	if err != nil {
		panic(err)
	}

	qc := make(chan os.Signal, 1)
	signal.Notify(qc, os.Interrupt)
	<-qc

	err = b.Stop()
	if err != nil {
		panic(err)
	}
}
```

## Development
bolt is in development and may encounter breaking changes
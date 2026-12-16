// this is an experimental cache, if the WithUserCache option is not specified these will most likely panic
package bolt

import (
	"log"
	"sync"

	dg "github.com/bwmarrin/discordgo"
)

type RoleCache map[string]struct{}

type UserCache struct {
	Roles RoleCache
}

type GuildCache struct {
	User map[string]UserCache
}

type Cache struct {
	Guild map[string]GuildCache
}

type userHandler struct {
	roleCache *Cache
	safeCache *sync.Map
	lock      *sync.Mutex
}

type UserHandler interface {
	Handler(s *dg.Session, ev *dg.GuildMemberUpdate)
	Build(s *dg.Session)
	Check(guild string, user string, roles ...string) bool
	CheckAll(guild string, user string, roles ...string) bool
}

func NewUser() UserHandler {
	cache := Cache{
		Guild: make(map[string]GuildCache),
	}
	return &userHandler{
		roleCache: &cache,
		safeCache: &sync.Map{},
		lock:      &sync.Mutex{},
	}
}

func (u *userHandler) Handler(s *dg.Session, ev *dg.GuildMemberUpdate) {
	//an event is sent for every change no matter what, so if roles are changed these can never be the same length. We can use this fact
	//to determine whether this is a role update and not nickname change, etc.
	if len(ev.BeforeUpdate.Roles) == len(ev.Roles) {
		return
	}

	u.lock.Lock()
	defer u.lock.Unlock()

	_, ok := u.roleCache.Guild[ev.GuildID]
	if !ok {
		u.roleCache.Guild[ev.GuildID] = GuildCache{
			User: make(map[string]UserCache),
		}
	}

	_, ok = u.roleCache.Guild[ev.GuildID].User[ev.User.ID]
	if !ok {
		u.roleCache.Guild[ev.GuildID].User[ev.User.ID] = UserCache{
			Roles: make(map[string]struct{}),
		}
	}

	bf := len(ev.BeforeUpdate.Roles)
	af := len(ev.Roles)
	action := ""
	actionRole := ""
	if bf != af {
		checkMap := make(map[string]struct{})
		if bf < af {
			action = "added"
			for _, r := range ev.BeforeUpdate.Roles {
				checkMap[r] = struct{}{}
			}

			for _, r := range ev.Roles {
				if _, ok := checkMap[r]; !ok {
					actionRole = r
					break
				}
			}
		} else {
			action = "removed"
			for _, r := range ev.Roles {
				checkMap[r] = struct{}{}
			}

			for _, r := range ev.BeforeUpdate.Roles {
				if _, ok := checkMap[r]; !ok {
					actionRole = r
					break
				}
			}
		}
	}

	roleData, err := s.State.Role(ev.GuildID, actionRole)
	if err != nil {
		log.Println(err)
		return
	}

	switch action {
	case "added":
		u.roleCache.Guild[ev.GuildID].User[ev.User.ID].Roles[roleData.Name] = struct{}{}
	case "removed":
		delete(u.roleCache.Guild[ev.GuildID].User[ev.User.ID].Roles, roleData.Name)
	}
}

// builds the user cache, cache is a complex but fast cache of users and their roles. Roles are cached as names not ID strings
func (u *userHandler) Build(s *dg.Session) {
	u.lock.Lock()
	defer u.lock.Unlock()

	log.Println("Building cache")

	for _, g := range s.State.Guilds {
		if g.Name == "" {
			gg, err := s.Guild(g.ID)
			if err != nil {
				//shouldn't hit
				panic(err)
			}

			log.Println(gg.Name)
		}
		_, ok := u.roleCache.Guild[g.ID]
		if !ok {
			u.roleCache.Guild[g.ID] = GuildCache{
				User: make(map[string]UserCache),
			}
		}

		gld, err := s.GuildMembers(g.ID, "", 50)
		if err != nil {
			log.Println(err)
			return
		}
		for _, usr := range gld {
			log.Println(usr.User.Username)
			if usr.User.Username == "" {
				log.Println("blank user")
				log.Println(usr.User.DisplayName())
				continue
			}
			_, ok = u.roleCache.Guild[g.ID].User[usr.User.ID]
			if !ok {
				u.roleCache.Guild[g.ID].User[usr.User.ID] = UserCache{
					Roles: make(map[string]struct{}),
				}
			}

			for _, cr := range usr.Roles {
				rd, err := s.State.Role(g.ID, cr)
				if err != nil {
					log.Println(err)
					return
				}

				log.Println(" - " + rd.Name)

				u.roleCache.Guild[g.ID].User[usr.User.ID].Roles[rd.Name] = struct{}{}
			}
		}
	}
}

func (u *userHandler) Check(guild string, user string, roles ...string) bool {
	u.lock.Lock()
	defer u.lock.Unlock()

	log.Println("in check")

	if gc, ok := u.roleCache.Guild[guild]; ok {
		log.Println(1)
		if uc, ok := gc.User[user]; ok {
			log.Println(2)
			for _, r := range roles {
				log.Println(r)
				log.Println(uc.Roles)
				if _, ok := uc.Roles[r]; ok {
					log.Println("good")
					return true
				}
			}
		}
	}

	return false
}

func (u *userHandler) CheckAll(guild string, user string, roles ...string) bool {
	u.lock.Lock()
	defer u.lock.Unlock()

	if gc, ok := u.roleCache.Guild[guild]; ok {
		if uc, ok := gc.User[user]; ok {
			for _, r := range roles {
				if _, ok := uc.Roles[r]; !ok {
					return false
				}
			}
		}
	}

	return true
}

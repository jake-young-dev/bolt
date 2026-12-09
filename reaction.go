package bolt

type Reaction string

// a few easy-to-use emojis, Discordgo/Discord API requires them to be saved like this. Some appear "broken" but do not play friendly
// when saved in-file
const (
	ReactionThumbsUp          Reaction = "👍"
	ReactionThumbsDown        Reaction = "👎"
	ReactionHundred           Reaction = "💯"
	ReactionHeart             Reaction = "❤️"
	ReactionPinkHeart         Reaction = "🩷"
	ReactionOrangeHeart       Reaction = "🧡"
	ReactionYellowHeart       Reaction = "💛"
	ReactionGreenHeart        Reaction = "💚"
	ReactionBlueHeart         Reaction = "💙"
	ReactionBlackHeart        Reaction = "🖤"
	ReactionPointUp           Reaction = "☝️"
	ReactionPointDown         Reaction = "👇"
	ReactionHotdog            Reaction = "🌭"
	ReactionDog               Reaction = "🐶"
	ReactionCat               Reaction = "🐱"
	ReactionMonkey            Reaction = "🐒"
	ReactionGiraffe           Reaction = "🦒"
	ReactionDuck              Reaction = "🦆"
	ReactionGoose             Reaction = "🪿"
	ReactionWatermelon        Reaction = "🍉"
	ReactionHoney             Reaction = "🍯"
	ReactionSandwich          Reaction = "🥪"
	ReactionPepper            Reaction = "🌶️"
	ReactionNoPedestrians     Reaction = "🚷"
	ReactionExclamation       Reaction = "❗"
	ReactionDoubleExclamation Reaction = "‼️"
	ReactionSkull             Reaction = "💀"
	ReactionSpeakingHead      Reaction = "🗣️"
	ReactionGreenCheck        Reaction = "✅"
	ReactionDragon            Reaction = "🐉"
)

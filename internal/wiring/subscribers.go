package wiring

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio"
)

// 購読者（投影・ポリシー）の id と名前の一覧。全サービスの購読者を 1 か所で見渡せるよう、ここに置く。
// id は自動で振らない（DB ごと・起動の順番で変わりうるため）。1000 から順に、サービスをまたいで重ならないように振る。
// 種類（投影かポリシーか）は、サービスが Hub に登録するときに決まる
var studioSubscribers = studio.Subscribers{
	Operators:   eventdriven.NewSubscriber(1000, "operators"),
	GameRule:    eventdriven.NewSubscriber(1001, "game_rules"),
	StudioRule:  eventdriven.NewSubscriber(1002, "studio_rules"),
	Cards:       eventdriven.NewSubscriber(1003, "cards"),
	PresetDecks: eventdriven.NewSubscriber(1004, "preset_decks"),
	NPCDecks:    eventdriven.NewSubscriber(1005, "npc_decks"),
	Boards:      eventdriven.NewSubscriber(1006, "boards"),
	NPCMindsets: eventdriven.NewSubscriber(1007, "npc_mindsets"),
	NPCAvatars:  eventdriven.NewSubscriber(1008, "npc_avatars"),
	StarterSets: eventdriven.NewSubscriber(1009, "starter_sets"),
}

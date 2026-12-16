package npcmindset

// コマンドごとの State は、判断に要る値だけを持つ（版・位置は境界が読んだイベントから作る）

type NPCMindsetRegisterState struct {
	Registered bool
	NameUsed   bool
}

type NPCMindsetSetActionWeightsState struct {
	ActionWeights ActionWeights
}

type NPCMindsetSetCriterionWeightsState struct {
	CriterionWeights CriterionWeights
}

type NPCMindsetPublishState struct {
	Status Status
}

type NPCMindsetRetireState struct {
	Status Status
}

type NPCMindsetDeleteState struct {
	Status Status
	Name   Name
}

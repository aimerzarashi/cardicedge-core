package domain

// イベントの種別名と、保存した payload からの作り方。名前と作り方を 1 か所で宣言し、名前を 2 か所に書かないようにする
type EventTypeDef struct {
	Name   EventName
	Decode EventDecoder
}

// モジュールが宣言する種別。起動時に DB（domain_entity_types・domain_tag_types・domain_event_types）と照合し、
// マイグレーション・一覧の足し忘れや名前の食い違いを、使うときではなく起動時に検出する
type ModuleTypes struct {
	EntityTypes []EntityType
	TagTypes    []TagType
	EventTypes  []EventTypeDef
}

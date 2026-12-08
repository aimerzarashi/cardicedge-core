package domaindef

// 種別の名前と id の一覧（全サービスで共通。core_studio・core_game のどちらの DB にも、同じ行を入れる）。
// id は自動で振らない（DB ごと・起動の順番で変わりうるため）。一度決めた名前と id は変えない・消さない（過去のイベントが id で
// 参照しているため）。ただし main に入る前（リリース前）は除く。
// 名前は各モジュールの宣言（Types()）にも書くが、ドメインのコードには id を持たせない（保存の都合のため）。
// この一覧と DB は Sync が合わせ、DB と各モジュールの宣言は Registry.Verify が照合する（core#33）
//
// モジュールでまとめるのは、一覧を読みやすくし、id の範囲を割り当てるため。DB はモジュールを持たない。
// 振り方: モジュールは 1000 から 100 刻みの範囲を持ち、entity・タグの種別はその範囲の先頭から、イベントは先頭 ＋ 1 から順に。
// 表が別なので、entity・タグ・イベントで番号が重なってよい。テスト用の範囲は持たない（偽の種別を足すテストは複製した DB を使う）
var Types = Catalog{
	Modules: []ModuleDef{
		{
			Name:        "operator",
			EntityTypes: []NamedTypeDef{{ID: 1000, Name: "Operator"}},
			TagTypes: []NamedTypeDef{
				{ID: 1000, Name: "OperatorTag"},
				{ID: 1001, Name: "OperatorEmailTag"},
				{ID: 1002, Name: "OperatorAccountTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1001, Name: "OperatorRegisteredEvent"},
				{ID: 1002, Name: "OperatorEmailRegisteredEvent"},
				{ID: 1003, Name: "OperatorAccountLinkedEvent"},
			},
		},
		{
			Name:        "gamerules",
			EntityTypes: []NamedTypeDef{{ID: 1100, Name: "GameRules"}},
			TagTypes: []NamedTypeDef{
				{ID: 1100, Name: "GameRulesTag"},
				{ID: 1101, Name: "GameRulesNameTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1101, Name: "GameRulesRegisteredEvent"},
				{ID: 1102, Name: "GameRulesNameRegisteredEvent"},
			},
		},
		{
			Name:        "studiorules",
			EntityTypes: []NamedTypeDef{{ID: 1200, Name: "StudioRules"}},
			TagTypes: []NamedTypeDef{
				{ID: 1200, Name: "StudioRulesTag"},
				{ID: 1201, Name: "StudioRulesNameTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1201, Name: "StudioRulesRegisteredEvent"},
				{ID: 1202, Name: "StudioRulesNameRegisteredEvent"},
			},
		},
	},
}

type Catalog struct {
	Modules []ModuleDef
}

type ModuleDef struct {
	Name        string
	EntityTypes []NamedTypeDef
	TagTypes    []NamedTypeDef
	EventTypes  []NamedTypeDef
}

type NamedTypeDef struct {
	ID   int16
	Name string
}

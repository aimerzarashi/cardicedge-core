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
				{ID: 1000, Name: "OperatorLifecycleTag"},
				{ID: 1001, Name: "OperatorEmailTag"},
				{ID: 1002, Name: "OperatorAccountTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1001, Name: "OperatorRegisteredEvent"},
				// 1002 は空き。メールアドレスの登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1003, Name: "OperatorAccountLinkedEvent"},
			},
		},
		{
			Name:        "gamerule",
			EntityTypes: []NamedTypeDef{{ID: 1100, Name: "GameRule"}},
			TagTypes: []NamedTypeDef{
				{ID: 1100, Name: "GameRuleLifecycleTag"},
				{ID: 1101, Name: "GameRuleNameTag"},
				{ID: 1102, Name: "GameRulePlayerSpecTag"},
				{ID: 1103, Name: "GameRuleMatchSpecTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1101, Name: "GameRuleRegisteredEvent"},
				// 1102 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1103, Name: "GameRulePlayerSpecChangedEvent"},
				{ID: 1104, Name: "GameRuleMatchSpecChangedEvent"},
			},
		},
		{
			Name:        "studiorule",
			EntityTypes: []NamedTypeDef{{ID: 1200, Name: "StudioRule"}},
			TagTypes: []NamedTypeDef{
				{ID: 1200, Name: "StudioRuleLifecycleTag"},
				{ID: 1201, Name: "StudioRuleNameTag"},
				{ID: 1202, Name: "StudioRuleBoardSpecTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1201, Name: "StudioRuleRegisteredEvent"},
				// 1202 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1203, Name: "StudioRuleBoardSpecChangedEvent"},
			},
		},
		{
			Name:        "card",
			EntityTypes: []NamedTypeDef{{ID: 1300, Name: "Card"}},
			TagTypes: []NamedTypeDef{
				{ID: 1300, Name: "CardSpecTag"},
				{ID: 1301, Name: "CardNameTag"},
				{ID: 1302, Name: "CardNameOwnerTag"},
				{ID: 1303, Name: "CardLifecycleTag"},
				{ID: 1304, Name: "CardAvailabilityTag"},
				{ID: 1305, Name: "CardPublicationTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1301, Name: "CardCreatureRegisteredEvent"},
				{ID: 1302, Name: "CardItemRegisteredEvent"},
				{ID: 1303, Name: "CardSpellRegisteredEvent"},
				{ID: 1304, Name: "CardCreaturePublishedEvent"},
				{ID: 1305, Name: "CardAvailabilityChangedEvent"},
				{ID: 1306, Name: "CardCostChangedEvent"},
				{ID: 1307, Name: "CardRarityChangedEvent"},
				{ID: 1308, Name: "CardCreatureElementsChangedEvent"},
				{ID: 1309, Name: "CardCreatureStatsChangedEvent"},
				// 1311 は空き。アイテム制限と配置制限の変更を 1 つのイベントにまとめた（リリース前。core#229）
				{ID: 1310, Name: "CardCreatureRestrictionsChangedEvent"},
				{ID: 1312, Name: "CardCreatureEffectsChangedEvent"},
				{ID: 1313, Name: "CardItemCategoryChangedEvent"},
				{ID: 1314, Name: "CardItemEffectsChangedEvent"},
				{ID: 1315, Name: "CardSpellEffectChangedEvent"},
				// 1316 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1317, Name: "CardNameChangedEvent"},
				{ID: 1318, Name: "CardItemPublishedEvent"},
				{ID: 1319, Name: "CardSpellPublishedEvent"},
			},
		},
		{
			Name:        "presetdeck",
			EntityTypes: []NamedTypeDef{{ID: 1400, Name: "PresetDeck"}},
			TagTypes: []NamedTypeDef{
				{ID: 1400, Name: "PresetDeckSpecTag"},
				{ID: 1401, Name: "PresetDeckNameTag"},
				{ID: 1402, Name: "PresetDeckNameOwnerTag"},
				{ID: 1403, Name: "PresetDeckLifecycleTag"},
				{ID: 1404, Name: "PresetDeckAvailabilityTag"},
				{ID: 1405, Name: "PresetDeckPublicationTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1401, Name: "PresetDeckRegisteredEvent"},
				{ID: 1402, Name: "PresetDeckCardCountsChangedEvent"},
				{ID: 1403, Name: "PresetDeckPublishedEvent"},
				{ID: 1404, Name: "PresetDeckAvailabilityChangedEvent"},
				{ID: 1405, Name: "PresetDeckDeletedEvent"},
				// 1406 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1407, Name: "PresetDeckNameChangedEvent"},
			},
		},
		{
			Name:        "npcdeck",
			EntityTypes: []NamedTypeDef{{ID: 1500, Name: "NPCDeck"}},
			TagTypes: []NamedTypeDef{
				{ID: 1500, Name: "NPCDeckSpecTag"},
				{ID: 1501, Name: "NPCDeckNameTag"},
				{ID: 1502, Name: "NPCDeckNameOwnerTag"},
				{ID: 1503, Name: "NPCDeckLifecycleTag"},
				{ID: 1504, Name: "NPCDeckAvailabilityTag"},
				{ID: 1505, Name: "NPCDeckPublicationTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1501, Name: "NPCDeckRegisteredEvent"},
				{ID: 1502, Name: "NPCDeckCardCountsChangedEvent"},
				{ID: 1503, Name: "NPCDeckPublishedEvent"},
				{ID: 1504, Name: "NPCDeckAvailabilityChangedEvent"},
				{ID: 1505, Name: "NPCDeckDeletedEvent"},
				// 1506 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1507, Name: "NPCDeckNameChangedEvent"},
			},
		},
		{
			Name:        "board",
			EntityTypes: []NamedTypeDef{{ID: 1600, Name: "Board"}},
			TagTypes: []NamedTypeDef{
				{ID: 1600, Name: "BoardLayoutSpecTag"},
				{ID: 1601, Name: "BoardDefaultRulesSpecTag"},
				{ID: 1602, Name: "BoardLifecycleTag"},
				{ID: 1603, Name: "BoardNameTag"},
				{ID: 1604, Name: "BoardNameOwnerTag"},
				{ID: 1605, Name: "BoardAvailabilityTag"},
				{ID: 1606, Name: "BoardPublicationTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1601, Name: "BoardRegisteredEvent"},
				{ID: 1602, Name: "BoardLayoutChangedEvent"},
				{ID: 1603, Name: "BoardDefaultRulesChangedEvent"},
				{ID: 1604, Name: "BoardPublishedEvent"},
				{ID: 1605, Name: "BoardAvailabilityChangedEvent"},
				{ID: 1606, Name: "BoardDeletedEvent"},
				// 1607 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1608, Name: "BoardNameChangedEvent"},
			},
		},
		{
			Name:        "npcmindset",
			EntityTypes: []NamedTypeDef{{ID: 1700, Name: "NPCMindset"}},
			TagTypes: []NamedTypeDef{
				{ID: 1700, Name: "NPCMindsetActionWeightsSpecTag"},
				{ID: 1701, Name: "NPCMindsetCriterionWeightsSpecTag"},
				{ID: 1702, Name: "NPCMindsetLifecycleTag"},
				{ID: 1703, Name: "NPCMindsetNameTag"},
				{ID: 1704, Name: "NPCMindsetNameOwnerTag"},
				{ID: 1705, Name: "NPCMindsetAvailabilityTag"},
				{ID: 1706, Name: "NPCMindsetPublicationTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1701, Name: "NPCMindsetRegisteredEvent"},
				{ID: 1702, Name: "NPCMindsetActionWeightsChangedEvent"},
				{ID: 1703, Name: "NPCMindsetCriterionWeightsChangedEvent"},
				{ID: 1704, Name: "NPCMindsetPublishedEvent"},
				{ID: 1705, Name: "NPCMindsetAvailabilityChangedEvent"},
				{ID: 1706, Name: "NPCMindsetDeletedEvent"},
				// 1707 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1708, Name: "NPCMindsetNameChangedEvent"},
			},
		},
		{
			Name:        "npcavatar",
			EntityTypes: []NamedTypeDef{{ID: 1800, Name: "NPCAvatar"}},
			TagTypes: []NamedTypeDef{
				{ID: 1800, Name: "NPCAvatarDecksSpecTag"},
				{ID: 1801, Name: "NPCAvatarMindsetsSpecTag"},
				{ID: 1802, Name: "NPCAvatarLifecycleTag"},
				{ID: 1803, Name: "NPCAvatarNameTag"},
				{ID: 1804, Name: "NPCAvatarNameOwnerTag"},
				{ID: 1805, Name: "NPCAvatarAvailabilityTag"},
				{ID: 1806, Name: "NPCAvatarPublicationTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1801, Name: "NPCAvatarRegisteredEvent"},
				{ID: 1802, Name: "NPCAvatarDecksUnassignedEvent"},
				{ID: 1803, Name: "NPCAvatarDecksAssignedEvent"},
				{ID: 1804, Name: "NPCAvatarMindsetsUnassignedEvent"},
				{ID: 1805, Name: "NPCAvatarMindsetsAssignedEvent"},
				{ID: 1806, Name: "NPCAvatarPublishedEvent"},
				{ID: 1807, Name: "NPCAvatarAvailabilityChangedEvent"},
				{ID: 1808, Name: "NPCAvatarDeletedEvent"},
				// 1809 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1810, Name: "NPCAvatarNameChangedEvent"},
			},
		},
		{
			Name:        "starterset",
			EntityTypes: []NamedTypeDef{{ID: 1900, Name: "StarterSet"}},
			TagTypes: []NamedTypeDef{
				{ID: 1900, Name: "StarterSetUnlockPresetDecksSpecTag"},
				{ID: 1901, Name: "StarterSetUnlockBoardsSpecTag"},
				{ID: 1902, Name: "StarterSetUnlockNPCAvatarsSpecTag"},
				{ID: 1903, Name: "StarterSetLifecycleTag"},
				{ID: 1904, Name: "StarterSetPublicationTag"},
				{ID: 1905, Name: "StarterSetNameTag"},
				{ID: 1906, Name: "StarterSetNameOwnerTag"},
				{ID: 1907, Name: "StarterSetAvailabilityTag"},
			},
			EventTypes: []NamedTypeDef{
				{ID: 1901, Name: "StarterSetRegisteredEvent"},
				{ID: 1902, Name: "StarterSetUnlockPresetDecksUnassignedEvent"},
				{ID: 1903, Name: "StarterSetUnlockPresetDecksAssignedEvent"},
				{ID: 1904, Name: "StarterSetUnlockBoardsUnassignedEvent"},
				{ID: 1905, Name: "StarterSetUnlockBoardsAssignedEvent"},
				{ID: 1906, Name: "StarterSetUnlockNPCAvatarsUnassignedEvent"},
				{ID: 1907, Name: "StarterSetUnlockNPCAvatarsAssignedEvent"},
				{ID: 1908, Name: "StarterSetPublishedEvent"},
				{ID: 1909, Name: "StarterSetAvailabilityChangedEvent"},
				{ID: 1910, Name: "StarterSetDeletedEvent"},
				// 1911 は空き。名前の登録を登録のイベントにまとめた（リリース前。core#230）
				{ID: 1912, Name: "StarterSetNameChangedEvent"},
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

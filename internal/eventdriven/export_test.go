package eventdriven

// ロックの番号は単位の鍵のハッシュで決まり、外から計算できないため、テストに出す
func UnitLockID(subscriberID int16, unit Unit) int64 {
	return unitLockID(workKey{subscriberID: subscriberID, unit: unit})
}

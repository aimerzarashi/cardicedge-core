package domaindef

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// Sync は、一覧の種別のうち DB に無いものを足し、足した後の DB の行が一覧とちょうど一致するかを確かめる。食い違えば
// （同じ id で名前が違う・同じ名前で id が違う・一覧に無い行がある）エラーを返す。行は消さない（過去のイベントが参照しているため）。
// アプリケーションの起動時に、合わせるトランザクションの中で呼ぶ（core#33）
func Sync(ctx context.Context, catalog Catalog) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	tables := catalogTables(catalog)
	// 一意制約にかかる行（同じ名前で別の id）も足さずに通し、後の比べ合わせで食い違いとして返す
	// （ON CONFLICT の対象を書かないと、主キー・名前のどちらの重なりでも足さない）
	for _, table := range tables {
		for _, row := range table.rows {
			insert := `INSERT INTO ` + table.name + ` (id, name) VALUES ($1, $2) ON CONFLICT DO NOTHING`
			if _, err := exec.ExecContext(ctx, insert, row.ID, row.Name); err != nil {
				return fmt.Errorf("failed to add %s: %w", table.name, err)
			}
		}
	}
	return verifyCatalog(ctx, exec, tables)
}

type catalogTable struct {
	name string
	rows []NamedTypeDef
}

func catalogTables(catalog Catalog) []catalogTable {
	tables := []catalogTable{{name: "domain_entity_types"}, {name: "domain_tag_types"}, {name: "domain_event_types"}}
	for _, module := range catalog.Modules {
		tables[0].rows = append(tables[0].rows, module.EntityTypes...)
		tables[1].rows = append(tables[1].rows, module.TagTypes...)
		tables[2].rows = append(tables[2].rows, module.EventTypes...)
	}
	return tables
}

func rowText(def NamedTypeDef) string {
	return fmt.Sprintf("%d: %s", def.ID, def.Name)
}

// 行を 1 つの文字列にして、両方向に比べる（どの列が食い違っても、行ごと出す）
func verifyCatalog(ctx context.Context, exec rdb.Executor, tables []catalogTable) error {
	var errs []error
	for _, table := range tables {
		declared := make([]string, 0, len(table.rows))
		for _, row := range table.rows {
			declared = append(declared, rowText(row))
		}
		inDB, err := queryStrings(ctx, exec, `SELECT id || ': ' || name FROM `+table.name)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", table.name, err)
		}
		for _, row := range sortedDiff(declared, inDB) {
			errs = append(errs, fmt.Errorf("catalog has a row not in %s: %s", table.name, row))
		}
		for _, row := range sortedDiff(inDB, declared) {
			errs = append(errs, fmt.Errorf("%s has a row not in catalog: %s", table.name, row))
		}
	}
	return errors.Join(errs...)
}

func queryStrings(ctx context.Context, exec rdb.Executor, query string) ([]string, error) {
	rows, err := exec.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

// a にあって b に無いものを、並べて返す（誤りの並びを毎回同じにするため）
func sortedDiff(a, b []string) []string {
	var diff []string
	for _, value := range a {
		if !slices.Contains(b, value) {
			diff = append(diff, value)
		}
	}
	slices.Sort(diff)
	return diff
}

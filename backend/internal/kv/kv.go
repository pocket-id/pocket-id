// Package kv keeps single values in the rows of the kv table, as plain text or as JSON
package kv

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Row is a row of the kv table, for the queries that this package has no function for
type Row struct {
	Key   string `gorm:"primaryKey;not null"`
	Value *string
}

func (Row) TableName() string {
	return "kv"
}

// Get returns the value of the key, which is empty while there is no row
func Get(ctx context.Context, db *gorm.DB, key string) (string, error) {
	var row Row
	err := db.WithContext(ctx).Where("key = ?", key).Limit(1).Find(&row).Error
	if err != nil || row.Value == nil {
		return "", err
	}
	return *row.Value, nil
}

// Set writes the value of the key, and replaces what was there
func Set(ctx context.Context, db *gorm.DB, key, value string) error {
	return db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&Row{Key: key, Value: &value}).Error
}

// Create writes the value of the key unless the key has a row already, and reports whether it did, so the first of several writers wins
func Create(ctx context.Context, db *gorm.DB, key, value string) (bool, error) {
	result := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&Row{Key: key, Value: &value})
	return result.RowsAffected == 1, result.Error
}

// Swap replaces the value of the key only if it still is previous, and reports whether it did
func Swap(ctx context.Context, db *gorm.DB, key, previous, value string) (bool, error) {
	result := db.WithContext(ctx).Model(&Row{}).Where("key = ? AND value = ?", key, previous).Update("value", value)
	return result.RowsAffected == 1, result.Error
}

// Lock locks the row of the key until the transaction of tx ends and returns its value, so that those who change it take turns
// It creates the row with an empty value first, because a missing row can't be locked
func Lock(ctx context.Context, tx *gorm.DB, key string) (string, error) {
	_, err := Create(ctx, tx, key, "")
	if err != nil {
		return "", err
	}
	return Get(ctx, tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}), key)
}

// Load reads the state that is stored as JSON in the row of the key, and returns the zero value while there is none or the row is empty
func Load[T any](ctx context.Context, db *gorm.DB, key string) (T, error) {
	var state T
	value, err := Get(ctx, db, key)
	if err == nil && value != "" {
		err = json.Unmarshal([]byte(value), &state)
	}
	return state, err
}

// Store writes the state as JSON to the row of the key, and replaces what was there
func Store(ctx context.Context, db *gorm.DB, key string, state any) error {
	value, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return Set(ctx, db, key, string(value))
}

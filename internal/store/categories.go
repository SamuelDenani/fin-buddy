package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/SamuelDenani/fin-buddy/internal/model"
)

func (s *Store) CreateCategory(c model.Category) (int64, error) {
	if c.Kind == "" {
		c.Kind = "expense"
	}
	res, err := s.q().Exec(
		`INSERT INTO categories(name, kind, created_at) VALUES(?, ?, ?)`,
		c.Name, c.Kind, time.Now().Unix())
	if err != nil {
		return 0, fmt.Errorf("creating category: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) ListCategories() ([]model.Category, error) {
	rows, err := s.q().Query(`SELECT id, name, kind, created_at FROM categories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("listing categories: %w", err)
	}
	defer rows.Close()
	var out []model.Category
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetCategoryByName(name string) (model.Category, error) {
	var c model.Category
	err := s.q().QueryRow(
		`SELECT id, name, kind, created_at FROM categories WHERE name = ?`, name).
		Scan(&c.ID, &c.Name, &c.Kind, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, fmt.Errorf("category %q: %w", name, ErrNotFound)
	}
	return c, err
}

func (s *Store) DeleteCategory(name string) error {
	res, err := s.q().Exec(`DELETE FROM categories WHERE name = ?`, name)
	if err != nil {
		return fmt.Errorf("deleting category: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("category %q: %w", name, ErrNotFound)
	}
	return nil
}

package repository

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"gaze/internal/types"
)

func TestTenantSkillCatalogCRUD(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:tenant_skill_catalog?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&types.TenantSkillCatalogEntity{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	repo := NewTenantSkillRepository(db)
	now := time.Now()
	row := &types.TenantSkillCatalogEntity{
		ID: "cat-1", TenantID: 7, Name: "writer", Description: "d",
		Instructions: "body", Enabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateCatalog(ctx, row); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := repo.GetCatalog(ctx, 7, "cat-1")
	if err != nil || got == nil || got.Name != "writer" {
		t.Fatalf("get catalog = %+v, %v", got, err)
	}
	byName, err := repo.GetCatalogByName(ctx, 7, "writer")
	if err != nil || byName == nil || byName.ID != "cat-1" {
		t.Fatalf("get by name = %+v, %v", byName, err)
	}
	row.Description = "updated"
	if err := repo.UpdateCatalog(ctx, row); err != nil {
		t.Fatalf("update: %v", err)
	}
	list, err := repo.ListCatalogsByTenant(ctx, 7)
	if err != nil || len(list) != 1 || list[0].Description != "updated" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := repo.DeleteCatalog(ctx, 7, "cat-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	after, err := repo.GetCatalog(ctx, 7, "cat-1")
	if err != nil || after != nil {
		t.Fatalf("get after delete = %+v, %v", after, err)
	}
}

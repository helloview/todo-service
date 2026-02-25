package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"todo-service/internal/todo/model"
	"todo-service/internal/todo/store"
)

type Service struct {
	store *store.PostgresStore
}

type CreateItemInput struct {
	Title    string     `json:"title"`
	Note     string     `json:"note"`
	Priority int        `json:"priority"`
	StartAt  *time.Time `json:"startAt"`
	DueAt    *time.Time `json:"dueAt"`
}

type UpdateItemInput struct {
	Title    *string     `json:"title"`
	Note     *string     `json:"note"`
	Priority *int        `json:"priority"`
	StartAt  **time.Time `json:"startAt"`
	DueAt    **time.Time `json:"dueAt"`
}

type ListItemsInput struct {
	Status string
	Days   int
	Limit  int
	Offset int
}

func NewService(store *store.PostgresStore) *Service {
	return &Service{store: store}
}

func (s *Service) CreateItem(ctx context.Context, userID string, input CreateItemInput) (*model.Item, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("title is required")
	}
	if input.Priority < 0 || input.Priority > 3 {
		return nil, fmt.Errorf("priority must be between 0 and 3")
	}
	if input.StartAt != nil && input.DueAt != nil && input.StartAt.After(*input.DueAt) {
		return nil, fmt.Errorf("startAt must be before or equal to dueAt")
	}

	item := &model.Item{
		UserID:      userID,
		Title:       title,
		Note:        strings.TrimSpace(input.Note),
		Status:      model.ItemStatusOpen,
		Priority:    input.Priority,
		StartAt:     input.StartAt,
		DueAt:       input.DueAt,
		CompletedAt: nil,
	}
	return s.store.CreateItem(ctx, item)
}

func (s *Service) UpdateItem(ctx context.Context, userID, itemID string, input UpdateItemInput) (*model.Item, error) {
	item, err := s.store.GetItem(ctx, userID, itemID)
	if err != nil {
		return nil, err
	}

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return nil, fmt.Errorf("title cannot be empty")
		}
		item.Title = title
	}
	if input.Note != nil {
		item.Note = strings.TrimSpace(*input.Note)
	}
	if input.Priority != nil {
		if *input.Priority < 0 || *input.Priority > 3 {
			return nil, fmt.Errorf("priority must be between 0 and 3")
		}
		item.Priority = *input.Priority
	}
	if input.StartAt != nil {
		item.StartAt = *input.StartAt
	}
	if input.DueAt != nil {
		item.DueAt = *input.DueAt
	}
	if item.StartAt != nil && item.DueAt != nil && item.StartAt.After(*item.DueAt) {
		return nil, fmt.Errorf("startAt must be before or equal to dueAt")
	}

	return s.store.UpdateItem(ctx, item)
}

func (s *Service) CompleteItem(ctx context.Context, userID, itemID string) (*model.Item, error) {
	return s.store.MarkComplete(ctx, userID, itemID, time.Now().UTC())
}

func (s *Service) ReopenItem(ctx context.Context, userID, itemID string) (*model.Item, error) {
	return s.store.Reopen(ctx, userID, itemID)
}

func (s *Service) DeleteItem(ctx context.Context, userID, itemID string) error {
	return s.store.SoftDelete(ctx, userID, itemID, time.Now().UTC())
}

func (s *Service) ListItems(ctx context.Context, userID string, input ListItemsInput) ([]*model.Item, error) {
	status := strings.TrimSpace(strings.ToLower(input.Status))
	if status == "" {
		status = string(model.ItemStatusOpen)
	}
	if status != string(model.ItemStatusOpen) && status != string(model.ItemStatusDone) {
		return nil, fmt.Errorf("status must be open or done")
	}
	return s.store.ListItems(ctx, userID, store.ItemFilters{
		Status: status,
		Days:   input.Days,
		Limit:  input.Limit,
		Offset: input.Offset,
	})
}

func (s *Service) Heatmap(ctx context.Context, userID, month string) (*model.Heatmap, error) {
	target := strings.TrimSpace(month)
	if target == "" {
		now := time.Now().UTC()
		target = now.Format("2006-01")
	}
	monthStart, err := time.Parse("2006-01", target)
	if err != nil {
		return nil, fmt.Errorf("month must be YYYY-MM")
	}
	return s.store.Heatmap(ctx, userID, monthStart)
}

func (s *Service) Summary(ctx context.Context, userID string) (*model.Summary, error) {
	return s.store.Summary(ctx, userID)
}

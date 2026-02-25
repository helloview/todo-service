package model

import "time"

type ItemStatus string

const (
	ItemStatusOpen ItemStatus = "open"
	ItemStatusDone ItemStatus = "done"
)

type Item struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id,omitempty"`
	Title       string     `json:"title"`
	Note        string     `json:"note"`
	Status      ItemStatus `json:"status"`
	Priority    int        `json:"priority"`
	StartAt     *time.Time `json:"startAt,omitempty"`
	DueAt       *time.Time `json:"dueAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type Summary struct {
	Active         int    `json:"active"`
	CompletedToday int    `json:"completedToday"`
	CurrentStreak  int    `json:"currentStreak"`
	Timezone       string `json:"timezone"`
}

type HeatmapDay struct {
	Date           string `json:"date"`
	Count          int    `json:"count"`
	IsCurrentMonth bool   `json:"isCurrentMonth"`
}

type HeatmapRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Heatmap struct {
	Month string       `json:"month"`
	TZ    string       `json:"tz"`
	Range HeatmapRange `json:"range"`
	Days  []HeatmapDay `json:"days"`
}

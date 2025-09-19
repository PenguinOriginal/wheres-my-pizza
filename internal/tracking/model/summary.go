package model

import "time"

type OrderSummary struct {
	Number              string
	Status              string
	UpdatedAt           time.Time
	ProcessedBy         *string
	EstimatedCompletion *time.Time
}

package models

// DedicatedMap is an admin-managed thematic view over existing map data.
type DedicatedMap struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	Description  string `json:"description"`
	Icon         string `json:"icon"`
	Color        string `json:"color"`
	Region       string `json:"region"`
	CategoryID   int64  `json:"category_id"`
	FacilityType string `json:"facility_type"`
	EventWindow  string `json:"event_window"`
	IsActive     bool   `json:"is_active"`
	SortOrder    int    `json:"sort_order"`
}

package dto

// Thread is the public catalog projection. It contains no messages or previews.
type Thread struct {
	ID        string  `json:"id"`
	Name      *string `json:"name" extensions:"x-nullable"`
	UpdatedAt int64   `json:"updated_at"` // Unix seconds
}

type ThreadPage struct {
	Threads    []Thread `json:"threads"`
	NextCursor *string  `json:"next_cursor" extensions:"x-nullable"`
}

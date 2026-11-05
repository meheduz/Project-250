package auth

type Claims struct {
	UserID string `json:"sub"`
	Role   string `json:"role"`
}

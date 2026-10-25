package auth

type Claims struct {
	UserID string `json:"sub"`
	Role   string `json:"role"`
}

func CanManageSchedules(role string) bool {
	return role == "super_admin" || role == "department_admin" || role == "hod"
}

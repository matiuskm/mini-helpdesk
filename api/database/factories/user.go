package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// PasswordHash adalah bcrypt (cost 4, hanya untuk uji) dari TestPassword.
const TestPassword = "Kopi-Hitam_Tanpa-Gula-7"

var testPasswordHash = mustHash(TestPassword)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		Name:     fake.Name(),
		Email:    fake.Unique().Email(),
		Password: testPasswordHash,
		Role:     models.RoleEmployee,
		Locale:   "id",
		Theme:    "system",
		Timezone: "Asia/Jakarta",
		IsActive: true,
	}
})

func Admin(u *models.User) { u.Role = models.RoleAdmin }
func Agent(u *models.User) { u.Role = models.RoleAgent }
func TeamLead(u *models.User) { u.Role = models.RoleTeamLead }
